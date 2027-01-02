package invite_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/invite"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

const frontendURL = "https://imf.test"

type user struct {
	ID   uuid.UUID
	Code string
}

type pointRow struct {
	UserID uuid.UUID
	Amount int32
	Source string
	RefID  uuid.UUID
}

func TestApply_EngInviterGivesEngRates(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	inviter := insertUser(t, pool, 1, true)
	invitee := insertUser(t, pool, 2, false)

	res, err := apply(svc, pool, invitee.ID, " "+strings.ToLower(inviter.Code)+" ")
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if res.InviterID != inviter.ID || res.InviterPoints != 2 || res.InviteePoints != 2 {
		t.Errorf("result = %+v, want inviter %s with 2/2", res, inviter.ID)
	}
	if res.InviterNickname == nil || *res.InviterNickname != "nick1" {
		t.Errorf("inviter nickname = %v, want nick1", res.InviterNickname)
	}
	if got := invitedBy(t, pool, invitee.ID); got == nil || *got != inviter.ID {
		t.Errorf("invited_by = %v, want %s", got, inviter.ID)
	}
	wantPoints(t, pool, []pointRow{
		{UserID: inviter.ID, Amount: 2, Source: "inviter", RefID: invitee.ID},
		{UserID: invitee.ID, Amount: 2, Source: "invitee", RefID: inviter.ID},
	})
}

func TestApply_LeavesEngGrantedUnchanged(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		engInviter   bool
		startGranted bool
	}{
		{"eng inviter, not granted", true, false},
		{"eng inviter, already granted", true, true},
		{"other inviter, not granted", false, false},
		{"other inviter, already granted", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			svc, pool := newService(t)
			inviter := insertUser(t, pool, 1, c.engInviter)
			me := insertUser(t, pool, 2, false)
			if c.startGranted {
				if _, err := pool.Exec(context.Background(), `UPDATE users SET eng_granted = true WHERE id = $1`, me.ID); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := apply(svc, pool, me.ID, inviter.Code); err != nil {
				t.Fatalf("apply: %v", err)
			}
			if got := engGranted(t, pool, me.ID); got != c.startGranted {
				t.Errorf("eng_granted = %v, want %v", got, c.startGranted)
			}
		})
	}
}

func TestApply_OtherInviterGivesOtherRates(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	inviter := insertUser(t, pool, 1, false)
	invitee := insertUser(t, pool, 2, true)

	res, err := apply(svc, pool, invitee.ID, inviter.Code)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if res.InviterPoints != 1 || res.InviteePoints != 1 {
		t.Errorf("points = %d/%d, want 1/1", res.InviterPoints, res.InviteePoints)
	}
	wantPoints(t, pool, []pointRow{
		{UserID: inviter.ID, Amount: 1, Source: "inviter", RefID: invitee.ID},
		{UserID: invitee.ID, Amount: 1, Source: "invitee", RefID: inviter.ID},
	})
}

func TestApply_ReadsRatesAtApplyTime(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	inviter := insertUser(t, pool, 1, false)
	invitee := insertUser(t, pool, 2, false)
	setRates(t, pool, "other_inviter_points = 7, other_invitee_points = 4")

	res, err := apply(svc, pool, invitee.ID, inviter.Code)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if res.InviterPoints != 7 || res.InviteePoints != 4 {
		t.Errorf("points = %d/%d, want 7/4", res.InviterPoints, res.InviteePoints)
	}
}

func TestApply_ZeroRateWritesNoRow(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	inviter := insertUser(t, pool, 1, true)
	invitee := insertUser(t, pool, 2, false)
	setRates(t, pool, "eng_inviter_points = 0")

	if _, err := apply(svc, pool, invitee.ID, inviter.Code); err != nil {
		t.Fatalf("apply: %v", err)
	}
	wantPoints(t, pool, []pointRow{
		{UserID: invitee.ID, Amount: 2, Source: "invitee", RefID: inviter.ID},
	})
}

func TestApply_Errors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		code    func(me, other user) string
		unknown bool
		want    apierr.Code
	}{
		{name: "bad format", code: func(user, user) string { return "AB-12" }, want: apierr.CodeValidationFailed},
		{name: "unknown code", code: func(user, user) string { return "ZZZZZZ" }, want: apierr.CodeInviteNotFound},
		{name: "own code", code: func(me, _ user) string { return me.Code }, want: apierr.CodeSelfInvite},
		{name: "not signed up", code: func(_, other user) string { return other.Code }, unknown: true, want: apierr.CodeNotRegistered},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			svc, pool := newService(t)
			other := insertUser(t, pool, 1, false)
			me := insertUser(t, pool, 2, false)
			caller := me.ID
			if c.unknown {
				caller = uuid.New()
			}

			_, err := apply(svc, pool, caller, c.code(me, other))
			wantCode(t, err, c.want)
			wantPoints(t, pool, nil)
			if invitedBy(t, pool, me.ID) != nil {
				t.Error("invited_by must stay NULL")
			}
		})
	}
}

func TestApply_SecondTimeIsRejected(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	first := insertUser(t, pool, 1, false)
	second := insertUser(t, pool, 2, false)
	me := insertUser(t, pool, 3, false)

	if _, err := apply(svc, pool, me.ID, first.Code); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	_, err := apply(svc, pool, me.ID, second.Code)
	wantCode(t, err, apierr.CodeAlreadyInvited)

	if got := invitedBy(t, pool, me.ID); got == nil || *got != first.ID {
		t.Errorf("invited_by = %v, want the first inviter %s", got, first.ID)
	}
	if n := countPoints(t, pool); n != 2 {
		t.Errorf("point rows = %d, want 2", n)
	}
}

func TestApply_ConcurrentForSameUserOnlyOneWins(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	const n = 10
	inviters := make([]user, n)
	for i := range n {
		inviters[i] = insertUser(t, pool, i+1, false)
	}
	me := insertUser(t, pool, n+1, false)

	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			_, errs[i] = apply(svc, pool, me.ID, inviters[i].Code)
		})
	}
	wg.Wait()

	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
			continue
		}
		wantCode(t, err, apierr.CodeAlreadyInvited)
	}
	if wins != 1 {
		t.Errorf("wins = %d, want 1", wins)
	}
	if got := countPoints(t, pool); got != 2 {
		t.Errorf("point rows = %d, want 2", got)
	}
}

func TestApply_ConcurrentOnLastSlotsNeverPassesTheLimit(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	const free, n = 2, 8
	inviter := insertUser(t, pool, 1, false)
	seedInvitees(t, pool, inviter.ID, invite.MaxInvitees-free)
	invitees := make([]user, n)
	for i := range n {
		invitees[i] = insertUser(t, pool, i+2, false)
	}

	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			_, errs[i] = apply(svc, pool, invitees[i].ID, inviter.Code)
		})
	}
	wg.Wait()

	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
			continue
		}
		wantCode(t, err, apierr.CodeInviteLimitReached)
	}
	if wins != free {
		t.Errorf("wins = %d, want %d", wins, free)
	}
	var invited int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE invited_by = $1`, inviter.ID).Scan(&invited); err != nil {
		t.Fatal(err)
	}
	if invited != invite.MaxInvitees {
		t.Errorf("invitees = %d, want %d", invited, invite.MaxInvitees)
	}
	if got := countPoints(t, pool); got != free*2 {
		t.Errorf("point rows = %d, want %d", got, free*2)
	}
}

func TestApply_MutualInvitesDoNotBlockEachOther(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	a := insertUser(t, pool, 1, false)
	b := insertUser(t, pool, 2, false)
	ctx := context.Background()

	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txA.Rollback(ctx) }()
	if _, err := svc.Apply(ctx, db.New(txA), a.ID, b.Code); err != nil {
		t.Fatalf("apply a: %v", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	txB, err := pool.Begin(waitCtx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txB.Rollback(ctx) }()
	if _, err := svc.Apply(waitCtx, db.New(txB), b.ID, a.Code); err != nil {
		t.Fatalf("apply b while a is still open: %v", err)
	}

	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := txB.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countPoints(t, pool); n != 4 {
		t.Errorf("point rows = %d, want 4", n)
	}
}

func TestApply_JoinsCallerTransaction(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	inviter := insertUser(t, pool, 1, false)
	me := insertUser(t, pool, 2, false)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Apply(ctx, db.New(tx), me.ID, inviter.Code); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	if invitedBy(t, pool, me.ID) != nil {
		t.Error("invited_by must roll back with the caller")
	}
	wantPoints(t, pool, nil)
}

func TestNewInviteCode_ReturnsUnusedValidCode(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	insertUser(t, pool, 1, false)

	code, err := svc.NewInviteCode(context.Background(), db.New(pool))
	if err != nil {
		t.Fatalf("new invite code: %v", err)
	}
	if norm, ok := invite.NormalizeCode(code); !ok || norm != code {
		t.Errorf("code %q is not a normalized invite code", code)
	}
	var taken bool
	if err := pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM users WHERE invite_code = $1)`, code).Scan(&taken); err != nil {
		t.Fatal(err)
	}
	if taken {
		t.Errorf("code %q is already used", code)
	}
}

func TestSummary_NotInvited(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	me := insertUser(t, pool, 1, false)

	got, err := svc.Summary(context.Background(), me.ID)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if got.InviteCode != me.Code || got.InviteLink != frontendURL+"/web/register?ref="+me.Code {
		t.Errorf("code/link = %q %q", got.InviteCode, got.InviteLink)
	}
	if got.Invited || got.InviterNickname != nil || got.InvitedCount != 0 || got.InvitePoints != 0 {
		t.Errorf("summary = %+v, want not invited, 0 friends and 0 invite points", got)
	}
}

func TestSummary_InvitedWithFriends(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t)
	inviter := insertUser(t, pool, 1, false)
	me := insertUser(t, pool, 2, true)
	friendA := insertUser(t, pool, 3, false)
	friendB := insertUser(t, pool, 4, false)
	ctx := context.Background()
	mustApply(t, svc, pool, me.ID, inviter.Code)
	mustApply(t, svc, pool, friendA.ID, me.Code)
	mustApply(t, svc, pool, friendB.ID, me.Code)

	got, err := svc.Summary(ctx, me.ID)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if !got.Invited || got.InviterNickname == nil || *got.InviterNickname != "nick1" {
		t.Errorf("invited by = %v %v, want nick1", got.Invited, got.InviterNickname)
	}
	if got.InvitedCount != 2 {
		t.Errorf("invited count = %d, want 2", got.InvitedCount)
	}
	if got.InvitePoints != 4 {
		t.Errorf("invite points = %d, want 4 (2 friends at the eng rate, without my own invitee bonus)", got.InvitePoints)
	}
}

func TestSummary_AccountGone(t *testing.T) {
	t.Parallel()
	svc, _ := newService(t)
	_, err := svc.Summary(context.Background(), uuid.New())
	wantCode(t, err, apierr.CodeUnauthorized)
}

func newService(t *testing.T) (*invite.Service, *pgxpool.Pool) {
	t.Helper()
	pool, err := pgx.NewPool(context.Background(), apptest.DB(t))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return invite.NewService(pool, frontendURL), pool
}

func insertUser(t *testing.T, pool *pgxpool.Pool, seq int, eng bool) user {
	t.Helper()
	code := fmt.Sprintf("T%05d", seq)
	email := fmt.Sprintf("inv%d@example.com", seq)
	nick := fmt.Sprintf("nick%d", seq)
	phone := fmt.Sprintf("08%08d", seq)
	var id uuid.UUID
	var err error
	if eng {
		err = pool.QueryRow(context.Background(), `
INSERT INTO users (email, student_id, faculty, user_type, first_name, last_name, nickname, phone, gender, eng_group, invite_code, round)
VALUES ($1, $2, '21', 'eng_student', 'Test', 'User', $3, $4, 'unspecified', 'A', $5, 'eng')
RETURNING id`, email, fmt.Sprintf("65%06d21", seq), nick, phone, code).Scan(&id)
	} else {
		err = pool.QueryRow(context.Background(), `
INSERT INTO users (email, user_type, user_type_other, first_name, last_name, nickname, phone, gender, invite_code, round)
VALUES ($1, 'other', 'Friend', 'Test', 'User', $2, $3, 'unspecified', $4, 'external')
RETURNING id`, email, nick, phone, code).Scan(&id)
	}
	if err != nil {
		t.Fatalf("insert user %d: %v", seq, err)
	}
	return user{ID: id, Code: code}
}

func apply(svc *invite.Service, pool *pgxpool.Pool, userID uuid.UUID, code string) (invite.Result, error) {
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return invite.Result{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := svc.Apply(ctx, db.New(tx), userID, code)
	if err != nil {
		return invite.Result{}, err
	}
	return res, tx.Commit(ctx)
}

func invitedBy(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) *uuid.UUID {
	t.Helper()
	var got *uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT invited_by FROM users WHERE id = $1`, id).Scan(&got); err != nil {
		t.Fatalf("read invited_by: %v", err)
	}
	return got
}

func wantPoints(t *testing.T, pool *pgxpool.Pool, want []pointRow) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
SELECT user_id, amount, source::text, ref_id
FROM point_transactions
WHERE created_by IS NULL AND reason IS NULL
ORDER BY point_transactions.source`)
	if err != nil {
		t.Fatalf("read points: %v", err)
	}
	defer rows.Close()
	var got []pointRow
	for rows.Next() {
		var r pointRow
		if err := rows.Scan(&r.UserID, &r.Amount, &r.Source, &r.RefID); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n := countPoints(t, pool); n != len(got) {
		t.Fatalf("found %d point rows with created_by or reason set", n-len(got))
	}
	if len(got) != len(want) {
		t.Fatalf("point rows = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("point row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func engGranted(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) bool {
	t.Helper()
	var got bool
	if err := pool.QueryRow(context.Background(), `SELECT eng_granted FROM users WHERE id = $1`, id).Scan(&got); err != nil {
		t.Fatalf("read eng_granted: %v", err)
	}
	return got
}

func setRates(t *testing.T, pool *pgxpool.Pool, set string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE site_settings SET "+set+" WHERE id = 1"); err != nil {
		t.Fatalf("set rates: %v", err)
	}
}

func wantCode(t *testing.T, err error, want apierr.Code) {
	t.Helper()
	var p *apierr.Problem
	if !errors.As(err, &p) {
		t.Fatalf("error = %v, want apierr %s", err, want)
	}
	if p.Code != want {
		t.Errorf("code = %s, want %s", p.Code, want)
	}
}

func countPoints(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM point_transactions`).Scan(&n); err != nil {
		t.Fatalf("count points: %v", err)
	}
	return n
}

func seedInvitees(t *testing.T, pool *pgxpool.Pool, inviterID uuid.UUID, n int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
INSERT INTO users (email, user_type, user_type_other, first_name, last_name, phone, gender, invite_code, round, invited_by, role)
SELECT 'full' || i || '@example.com', 'other', 'Friend', 'Test', 'User', '0812345678', 'unspecified',
       'Z' || lpad(i::text, 5, '0'), 'external', $1, (ARRAY['user', 'staff', 'admin'])[1 + i % 3]::role
FROM generate_series(1, $2::int) AS i`, inviterID, n); err != nil {
		t.Fatalf("seed invitees: %v", err)
	}
}

func mustApply(t *testing.T, svc *invite.Service, pool *pgxpool.Pool, userID uuid.UUID, code string) {
	t.Helper()
	if _, err := apply(svc, pool, userID, code); err != nil {
		t.Fatalf("apply %s: %v", code, err)
	}
}

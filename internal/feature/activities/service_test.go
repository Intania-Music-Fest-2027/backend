package activities_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/activities"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

type user struct {
	ID        uuid.UUID
	StudentID string
}

type fakeQR map[string]any

func (f fakeQR) ResolveUser(_ context.Context, payload string) (uuid.UUID, error) {
	switch v := f[payload].(type) {
	case uuid.UUID:
		return v, nil
	case error:
		return uuid.Nil, v
	default:
		return uuid.Nil, activities.ErrQRInvalid
	}
}

type scanRow struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	UserID     uuid.UUID
	CreatedBy  uuid.UUID
}

type pointRow struct {
	UserID    uuid.UUID
	Amount    int32
	Source    string
	RefID     uuid.UUID
	CreatedBy uuid.UUID
	Reason    string
}

func TestAward_ByStudentID(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Photo booth", 3, false, true, 0)
	key := uuid.New()

	res, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), key)
	if err != nil {
		t.Fatalf("award: %v", err)
	}
	if res.Replayed {
		t.Error("first award must not be replayed")
	}
	if res.User.ID != me.ID || res.User.FirstName != "First2" || res.User.LastName != "Last2" ||
		res.User.Nickname == nil || *res.User.Nickname != "nick2" ||
		res.User.StudentID == nil || *res.User.StudentID != me.StudentID {
		t.Errorf("user = %+v, want user 2", res.User)
	}
	if res.Activity.ID != act || res.Activity.Name != "Photo booth" || res.PointsAwarded != 3 {
		t.Errorf("result = %+v, want Photo booth with 3 points", res)
	}
	if res.ScannedAt.IsZero() {
		t.Error("scannedAt is zero")
	}
	wantScans(t, pool, []scanRow{{ID: res.ScanID, ActivityID: act, UserID: me.ID, CreatedBy: staff.ID}})
	wantPoints(t, pool, []pointRow{{UserID: me.ID, Amount: 3, Source: "scan", RefID: res.ScanID, CreatedBy: staff.ID, Reason: "Photo booth"}})
}

func TestAward_ByQR(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	svc := activities.NewService(pool, fakeQR{"IMF27:me": me.ID})
	openScans(t, pool)
	act := insertActivity(t, pool, "Quiz", 5, false, true, 0)

	res, err := svc.Award(context.Background(), staff.ID, act, activities.Target{QR: "IMF27:me"}, uuid.New())
	if err != nil {
		t.Fatalf("award: %v", err)
	}
	if res.User.ID != me.ID || res.PointsAwarded != 5 {
		t.Errorf("result = %+v, want user 2 with 5 points", res)
	}
	wantPoints(t, pool, []pointRow{{UserID: me.ID, Amount: 5, Source: "scan", RefID: res.ScanID, CreatedBy: staff.ID, Reason: "Quiz"}})
}

func TestAward_AdminCanScan(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	admin := insertUser(t, pool, 1, "admin")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Quiz", 1, false, true, 0)

	if _, err := svc.Award(context.Background(), admin.ID, act, studentTarget(me), uuid.New()); err != nil {
		t.Fatalf("award: %v", err)
	}
	if n := count(t, pool, "scans"); n != 1 {
		t.Errorf("scans = %d, want 1", n)
	}
}

func TestAward_Errors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		closed bool
		role   string
		noUser bool
		active bool
		noAct  bool
		target func(me user) activities.Target
		want   apierr.Code
	}{
		{name: "feature closed", closed: true, role: "staff", active: true, want: apierr.CodeFeatureClosed},
		{name: "caller is a user", role: "user", active: true, want: apierr.CodeForbidden},
		{name: "caller does not exist", role: "staff", noUser: true, active: true, want: apierr.CodeForbidden},
		{name: "activity not found", role: "staff", noAct: true, want: apierr.CodeActivityNotFound},
		{name: "activity inactive", role: "staff", active: false, want: apierr.CodeActivityInactive},
		{name: "unknown student id", role: "staff", active: true, target: func(user) activities.Target {
			return activities.Target{StudentID: "6599999921"}
		}, want: apierr.CodeUserNotFound},
		{name: "qr invalid", role: "staff", active: true, target: func(user) activities.Target {
			return activities.Target{QR: "IMF27:junk"}
		}, want: apierr.CodeQRInvalid},
		{name: "qr expired", role: "staff", active: true, target: func(user) activities.Target {
			return activities.Target{QR: "IMF27:old"}
		}, want: apierr.CodeQRExpired},
		{name: "qr of a deleted user", role: "staff", active: true, target: func(user) activities.Target {
			return activities.Target{QR: "IMF27:gone"}
		}, want: apierr.CodeUserNotFound},
		{name: "no target", role: "staff", active: true, target: func(user) activities.Target {
			return activities.Target{}
		}, want: apierr.CodeValidationFailed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pool := newPool(t)
			svc := activities.NewService(pool, fakeQR{
				"IMF27:old":  activities.ErrQRExpired,
				"IMF27:gone": uuid.New(),
			})
			if !c.closed {
				openScans(t, pool)
			}
			caller := insertUser(t, pool, 1, c.role)
			me := insertUser(t, pool, 2, "user")
			act := insertActivity(t, pool, "Quiz", 2, false, c.active, 0)
			if c.noUser {
				caller.ID = uuid.New()
			}
			if c.noAct {
				act = uuid.New()
			}
			target := studentTarget(me)
			if c.target != nil {
				target = c.target(me)
			}

			_, err := svc.Award(context.Background(), caller.ID, act, target, uuid.New())
			wantCode(t, err, c.want)
			if n := count(t, pool, "scans"); n != 0 {
				t.Errorf("scans = %d, want 0", n)
			}
			if n := count(t, pool, "point_transactions"); n != 0 {
				t.Errorf("point rows = %d, want 0", n)
			}
		})
	}
}

func TestAward_SameKeyTwiceReplaysOriginal(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Quiz", 4, false, true, 0)
	key := uuid.New()

	first, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), key)
	if err != nil {
		t.Fatalf("first award: %v", err)
	}
	second, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), key)
	if err != nil {
		t.Fatalf("second award: %v", err)
	}
	if !second.Replayed {
		t.Error("second award must be replayed")
	}
	wantSameResult(t, second, first)
	if n := count(t, pool, "scans"); n != 1 {
		t.Errorf("scans = %d, want 1", n)
	}
	if n := count(t, pool, "point_transactions"); n != 1 {
		t.Errorf("point rows = %d, want 1", n)
	}
}

func TestAward_SameKeyForOtherActivityConflicts(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	quiz := insertActivity(t, pool, "Quiz", 4, false, true, 0)
	dance := insertActivity(t, pool, "Dance", 2, false, true, 1)
	key := uuid.New()

	if _, err := svc.Award(context.Background(), staff.ID, quiz, studentTarget(me), key); err != nil {
		t.Fatalf("first award: %v", err)
	}
	_, err := svc.Award(context.Background(), staff.ID, dance, studentTarget(me), key)
	wantCode(t, err, apierr.CodeConflict)
	if n := count(t, pool, "scans"); n != 1 {
		t.Errorf("scans = %d, want 1", n)
	}
	if n := count(t, pool, "point_transactions"); n != 1 {
		t.Errorf("point rows = %d, want 1", n)
	}
}

func TestAward_ReplayWorksWithoutPointRow(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Quiz", 4, false, true, 0)
	key := uuid.New()

	first, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), key)
	if err != nil {
		t.Fatalf("first award: %v", err)
	}
	exec(t, pool, `DELETE FROM point_transactions`)
	again, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), key)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if !again.Replayed || again.ScanID != first.ScanID || again.PointsAwarded != 0 {
		t.Errorf("replay = %+v, want scan %s replayed with 0 points", again, first.ScanID)
	}
	if n := count(t, pool, "point_transactions"); n != 0 {
		t.Errorf("point rows = %d, want 0", n)
	}
}

func TestAward_SameKeyConcurrentWritesOnce(t *testing.T) {
	t.Parallel()
	for _, repeat := range []bool{false, true} {
		t.Run(fmt.Sprintf("allow_repeat=%v", repeat), func(t *testing.T) {
			t.Parallel()
			svc, pool := newService(t, nil)
			openScans(t, pool)
			staff := insertUser(t, pool, 1, "staff")
			me := insertUser(t, pool, 2, "user")
			act := insertActivity(t, pool, "Quiz", 2, repeat, true, 0)
			key := uuid.New()

			const n = 10
			results := make([]activities.Result, n)
			errs := make([]error, n)
			var wg sync.WaitGroup
			for i := range n {
				wg.Go(func() {
					results[i], errs[i] = svc.Award(context.Background(), staff.ID, act, studentTarget(me), key)
				})
			}
			wg.Wait()

			fresh := 0
			for i := range n {
				if errs[i] != nil {
					t.Fatalf("award %d: %v", i, errs[i])
				}
				if !results[i].Replayed {
					fresh++
				}
				wantSameResult(t, results[i], results[0])
			}
			if fresh != 1 {
				t.Errorf("fresh results = %d, want 1", fresh)
			}
			if got := count(t, pool, "scans"); got != 1 {
				t.Errorf("scans = %d, want 1", got)
			}
			if got := count(t, pool, "point_transactions"); got != 1 {
				t.Errorf("point rows = %d, want 1", got)
			}
		})
	}
}

func TestAward_NoRepeatRejectsSecondScan(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Quiz", 2, false, true, 0)

	if _, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New()); err != nil {
		t.Fatalf("first award: %v", err)
	}
	_, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New())
	wantCode(t, err, apierr.CodeAlreadyScanned)
	if n := count(t, pool, "point_transactions"); n != 1 {
		t.Errorf("point rows = %d, want 1", n)
	}
}

func TestAward_NoRepeatConcurrentDifferentKeysOnlyOneWins(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Quiz", 2, false, true, 0)

	const n = 10
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			_, errs[i] = svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New())
		})
	}
	wg.Wait()

	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
			continue
		}
		wantCode(t, err, apierr.CodeAlreadyScanned)
	}
	if wins != 1 {
		t.Errorf("wins = %d, want 1", wins)
	}
	if got := count(t, pool, "scans"); got != 1 {
		t.Errorf("scans = %d, want 1", got)
	}
	if got := count(t, pool, "point_transactions"); got != 1 {
		t.Errorf("point rows = %d, want 1", got)
	}
}

func TestAward_AllowRepeatGivesPointsEachTime(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Dance", 2, true, true, 0)

	for i := range 3 {
		if _, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New()); err != nil {
			t.Fatalf("award %d: %v", i, err)
		}
	}
	mine, err := svc.Mine(context.Background(), me.ID)
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if len(mine.Scans) != 3 || mine.TotalPoints != 6 {
		t.Errorf("mine = %d scans, %d points, want 3 scans, 6 points", len(mine.Scans), mine.TotalPoints)
	}
}

func TestAward_PointsAreFixedAtAwardTime(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Dance", 2, true, true, 0)
	oldKey := uuid.New()

	if _, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), oldKey); err != nil {
		t.Fatalf("first award: %v", err)
	}
	exec(t, pool, `UPDATE activities SET points = 7 WHERE id = $1`, act)
	res, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New())
	if err != nil {
		t.Fatalf("second award: %v", err)
	}
	if res.PointsAwarded != 7 {
		t.Errorf("new award = %d points, want 7", res.PointsAwarded)
	}
	replay, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), oldKey)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if replay.PointsAwarded != 2 {
		t.Errorf("replayed award = %d points, want 2", replay.PointsAwarded)
	}
	mine, err := svc.Mine(context.Background(), me.ID)
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if mine.TotalPoints != 9 || len(mine.Scans) != 2 || mine.Scans[0].Points != 7 || mine.Scans[1].Points != 2 {
		t.Errorf("mine = %+v, want newest 7 then 2, total 9", mine)
	}
}

func TestAward_ReasonKeepsNameAtAwardTime(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Dance", 2, true, true, 0)

	first, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New())
	if err != nil {
		t.Fatalf("first award: %v", err)
	}
	exec(t, pool, `UPDATE activities SET name = 'Dance battle' WHERE id = $1`, act)
	second, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New())
	if err != nil {
		t.Fatalf("second award: %v", err)
	}
	wantPoints(t, pool, []pointRow{
		{UserID: me.ID, Amount: 2, Source: "scan", RefID: first.ScanID, CreatedBy: staff.ID, Reason: "Dance"},
		{UserID: me.ID, Amount: 2, Source: "scan", RefID: second.ScanID, CreatedBy: staff.ID, Reason: "Dance battle"},
	})
}

func TestPreview_ShowsPersonAndWritesNothing(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	openScans(t, pool)
	staff := insertUser(t, pool, 1, "staff")
	me := insertUser(t, pool, 2, "user")
	act := insertActivity(t, pool, "Quiz", 3, false, true, 0)

	before, err := svc.Preview(context.Background(), staff.ID, act, studentTarget(me))
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if before.User.ID != me.ID || before.User.FirstName != "First2" || before.Activity.ID != act ||
		before.Activity.Points != 3 || before.AlreadyScanned {
		t.Errorf("preview = %+v, want user 2, quiz, not scanned", before)
	}
	if n := count(t, pool, "scans"); n != 0 {
		t.Errorf("scans = %d, want 0", n)
	}

	if _, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New()); err != nil {
		t.Fatalf("award: %v", err)
	}
	after, err := svc.Preview(context.Background(), staff.ID, act, studentTarget(me))
	if err != nil {
		t.Fatalf("preview after award: %v", err)
	}
	if !after.AlreadyScanned {
		t.Error("alreadyScanned = false after an award")
	}
}

func TestPreview_Errors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		closed bool
		role   string
		active bool
		want   apierr.Code
	}{
		{name: "feature closed", closed: true, role: "staff", active: true, want: apierr.CodeFeatureClosed},
		{name: "caller is a user", role: "user", active: true, want: apierr.CodeForbidden},
		{name: "activity inactive", role: "staff", active: false, want: apierr.CodeActivityInactive},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			svc, pool := newService(t, nil)
			if !c.closed {
				openScans(t, pool)
			}
			caller := insertUser(t, pool, 1, c.role)
			me := insertUser(t, pool, 2, "user")
			act := insertActivity(t, pool, "Quiz", 2, false, c.active, 0)

			_, err := svc.Preview(context.Background(), caller.ID, act, studentTarget(me))
			wantCode(t, err, c.want)
		})
	}
}

func TestListActive_OnlyActiveInSortOrder(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	insertActivity(t, pool, "Second", 1, false, true, 2)
	insertActivity(t, pool, "Hidden", 1, false, false, 0)
	insertActivity(t, pool, "First", 1, true, true, 1)

	got, err := svc.ListActive(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 2 || got[0].Name != "First" || got[1].Name != "Second" || !got[0].AllowRepeat {
		t.Errorf("activities = %+v, want First then Second", got)
	}
}

func TestMine_Empty(t *testing.T) {
	t.Parallel()
	svc, pool := newService(t, nil)
	me := insertUser(t, pool, 1, "user")

	mine, err := svc.Mine(context.Background(), me.ID)
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if mine.Scans == nil || len(mine.Scans) != 0 || mine.TotalPoints != 0 {
		t.Errorf("mine = %+v, want empty list and 0 points", mine)
	}
}

func newService(t *testing.T, qr activities.QRResolver) (*activities.Service, *pgxpool.Pool) {
	t.Helper()
	pool := newPool(t)
	if qr == nil {
		qr = activities.RejectAllQR{}
	}
	return activities.NewService(pool, qr), pool
}

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgx.NewPool(context.Background(), apptest.DB(t))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func openScans(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	exec(t, pool, `UPDATE site_settings SET scan_open = true WHERE id = 1`)
}

func insertUser(t *testing.T, pool *pgxpool.Pool, seq int, role string) user {
	t.Helper()
	sid := fmt.Sprintf("65%06d21", seq)
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
INSERT INTO users (email, student_id, faculty, user_type, first_name, last_name, nickname, phone, gender, eng_group, invite_code, round, role)
VALUES ($1, $2, '21', 'eng_student', $3, $4, $5, $6, 'unspecified', 'A', $7, 'eng', $8)
RETURNING id`,
		fmt.Sprintf("act%d@example.com", seq), sid,
		fmt.Sprintf("First%d", seq), fmt.Sprintf("Last%d", seq), fmt.Sprintf("nick%d", seq),
		fmt.Sprintf("08%08d", seq), fmt.Sprintf("A%05d", seq), role,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user %d: %v", seq, err)
	}
	return user{ID: id, StudentID: sid}
}

func insertActivity(t *testing.T, pool *pgxpool.Pool, name string, points int32, allowRepeat, active bool, sortOrder int32) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
INSERT INTO activities (name, points, allow_repeat, is_active, sort_order)
VALUES ($1, $2, $3, $4, $5)
RETURNING id`, name, points, allowRepeat, active, sortOrder).Scan(&id)
	if err != nil {
		t.Fatalf("insert activity %s: %v", name, err)
	}
	return id
}

func studentTarget(u user) activities.Target {
	return activities.Target{StudentID: u.StudentID}
}

func wantScans(t *testing.T, pool *pgxpool.Pool, want []scanRow) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT id, activity_id, user_id, created_by FROM scans ORDER BY id`)
	if err != nil {
		t.Fatalf("read scans: %v", err)
	}
	defer rows.Close()
	var got []scanRow
	for rows.Next() {
		var r scanRow
		if err := rows.Scan(&r.ID, &r.ActivityID, &r.UserID, &r.CreatedBy); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("scans = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("scan %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func wantPoints(t *testing.T, pool *pgxpool.Pool, want []pointRow) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
SELECT user_id, amount, source::text, ref_id, created_by, COALESCE(reason, '')
FROM point_transactions
ORDER BY id`)
	if err != nil {
		t.Fatalf("read points: %v", err)
	}
	defer rows.Close()
	var got []pointRow
	for rows.Next() {
		var r pointRow
		if err := rows.Scan(&r.UserID, &r.Amount, &r.Source, &r.RefID, &r.CreatedBy, &r.Reason); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, "point_transactions"); n != len(got) {
		t.Fatalf("found %d point rows with a reason", n-len(got))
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

func count(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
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

func wantSameResult(t *testing.T, got, want activities.Result) {
	t.Helper()
	if got.ScanID != want.ScanID || got.User.ID != want.User.ID || got.Activity != want.Activity ||
		got.PointsAwarded != want.PointsAwarded || !got.ScannedAt.Equal(want.ScannedAt) {
		t.Errorf("result = %+v, want same as %+v", got, want)
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

package activities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/points"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	infrapgx "github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

const (
	idempotencyKeyConstraint = "scans_idempotency_key_key"

	notStaffDetail         = "Only staff can scan for activity points."
	scansClosedDetail      = "Activity scans are closed."
	activityNotFoundDetail = "The activity does not exist."
	activityInactiveDetail = "The activity is switched off."
	alreadyScannedDetail   = "This person already got points for this activity."
	userNotFoundDetail     = "No user matches this QR code or student ID."
	qrInvalidDetail        = "The QR code is not valid."
	qrExpiredDetail        = "The QR code has expired. Ask the person to refresh it."
	keyReusedDetail        = "This idempotency key was already used for a different scan."
)

var (
	ErrQRInvalid = errors.New("qr invalid")
	ErrQRExpired = errors.New("qr expired")
)

type QRResolver interface {
	ResolveUser(ctx context.Context, payload string) (uuid.UUID, error)
}

// TODO: replace RejectAllQR with the QR module's resolver when it exists
type RejectAllQR struct{}

func (RejectAllQR) ResolveUser(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, ErrQRInvalid
}

type Service struct {
	pool *pgxpool.Pool
	qr   QRResolver
}

func NewService(pool *pgxpool.Pool, qr QRResolver) *Service {
	return &Service{pool: pool, qr: qr}
}

type Person struct {
	ID        uuid.UUID
	Nickname  *string
	FirstName string
	LastName  string
	StudentID *string
}

type Activity struct {
	ID          uuid.UUID
	Name        string
	Description *string
	Points      int32
	AllowRepeat bool
}

type ActivityRef struct {
	ID   uuid.UUID
	Name string
}

type Result struct {
	ScanID        uuid.UUID
	Replayed      bool
	User          Person
	Activity      ActivityRef
	PointsAwarded int32
	ScannedAt     time.Time
}

type Preview struct {
	User           Person
	Activity       Activity
	AlreadyScanned bool
}

type MyScan struct {
	ScanID       uuid.UUID
	ActivityID   uuid.UUID
	ActivityName string
	Points       int32
	ScannedAt    time.Time
}

type MyActivities struct {
	Scans       []MyScan
	TotalPoints int64
}

func (s *Service) Award(ctx context.Context, staffID, activityID uuid.UUID, target Target, key uuid.UUID) (Result, error) {
	res, err := s.award(ctx, staffID, activityID, target, key)
	if constraint, ok := infrapgx.UniqueViolation(err); !ok || constraint != idempotencyKeyConstraint {
		return res, err
	}
	res, found, err := replay(ctx, db.New(s.pool), key, activityID, target)
	if err != nil {
		return Result{}, err
	}
	if !found {
		return Result{}, errors.New("scan for idempotency key not found after unique violation")
	}
	return res, nil
}

func (s *Service) award(ctx context.Context, staffID, activityID uuid.UUID, target Target, key uuid.UUID) (Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)

	if err := checkStaff(ctx, q, staffID); err != nil {
		return Result{}, err
	}
	if res, found, err := replay(ctx, q, key, activityID, target); err != nil || found {
		return res, err
	}
	if err := checkOpen(ctx, q); err != nil {
		return Result{}, err
	}
	act, err := getActivity(ctx, q, activityID)
	if err != nil {
		return Result{}, err
	}
	user, err := s.resolveUser(ctx, q, target)
	if err != nil {
		return Result{}, err
	}

	if !act.AllowRepeat {
		if err := q.LockUserForScan(ctx, user.ID); err != nil {
			return Result{}, fmt.Errorf("lock user for scan: %w", err)
		}
		if res, found, err := replay(ctx, q, key, activityID, target); err != nil || found {
			return res, err
		}
		scanned, err := q.HasScan(ctx, db.HasScanParams{ActivityID: act.ID, UserID: user.ID})
		if err != nil {
			return Result{}, fmt.Errorf("has scan: %w", err)
		}
		if scanned {
			return Result{}, apierr.New(apierr.CodeAlreadyScanned, alreadyScannedDetail)
		}
	}

	scan, err := q.InsertScan(ctx, db.InsertScanParams{
		ActivityID:     act.ID,
		UserID:         user.ID,
		CreatedBy:      &staffID,
		IdempotencyKey: key,
	})
	if err != nil {
		return Result{}, fmt.Errorf("insert scan: %w", err)
	}
	if _, err := points.Add(ctx, q, points.Entry{
		UserID:    user.ID,
		Amount:    act.Points,
		Source:    db.PointSourceScan,
		RefID:     &scan.ID,
		Reason:    &act.Name,
		CreatedBy: &staffID,
	}); err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit: %w", err)
	}

	return Result{
		ScanID:        scan.ID,
		User:          user,
		Activity:      ActivityRef{ID: act.ID, Name: act.Name},
		PointsAwarded: act.Points,
		ScannedAt:     scan.CreatedAt.Time,
	}, nil
}

func (s *Service) Preview(ctx context.Context, staffID, activityID uuid.UUID, target Target) (Preview, error) {
	q := db.New(s.pool)
	if err := checkStaff(ctx, q, staffID); err != nil {
		return Preview{}, err
	}
	if err := checkOpen(ctx, q); err != nil {
		return Preview{}, err
	}
	act, err := getActivity(ctx, q, activityID)
	if err != nil {
		return Preview{}, err
	}
	user, err := s.resolveUser(ctx, q, target)
	if err != nil {
		return Preview{}, err
	}
	scanned, err := q.HasScan(ctx, db.HasScanParams{ActivityID: act.ID, UserID: user.ID})
	if err != nil {
		return Preview{}, fmt.Errorf("has scan: %w", err)
	}
	return Preview{User: user, Activity: act, AlreadyScanned: scanned}, nil
}

func (s *Service) ListActive(ctx context.Context) ([]Activity, error) {
	rows, err := db.New(s.pool).ListActiveActivities(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active activities: %w", err)
	}
	out := make([]Activity, 0, len(rows))
	for _, r := range rows {
		out = append(out, Activity{
			ID:          r.ID,
			Name:        r.Name,
			Description: r.Description,
			Points:      r.Points,
			AllowRepeat: r.AllowRepeat,
		})
	}
	return out, nil
}

func (s *Service) Mine(ctx context.Context, userID uuid.UUID) (MyActivities, error) {
	rows, err := db.New(s.pool).ListMyScans(ctx, userID)
	if err != nil {
		return MyActivities{}, fmt.Errorf("list my scans: %w", err)
	}
	out := MyActivities{Scans: make([]MyScan, 0, len(rows))}
	for _, r := range rows {
		out.Scans = append(out.Scans, MyScan{
			ScanID:       r.ID,
			ActivityID:   r.ActivityID,
			ActivityName: r.ActivityName,
			Points:       r.Amount,
			ScannedAt:    r.CreatedAt.Time,
		})
		out.TotalPoints += int64(r.Amount)
	}
	return out, nil
}

func (s *Service) resolveUser(ctx context.Context, q *db.Queries, t Target) (Person, error) {
	var row db.GetScanUserByIDRow
	var err error
	switch {
	case t.QR != "":
		id, qrErr := s.qr.ResolveUser(ctx, t.QR)
		switch {
		case errors.Is(qrErr, ErrQRExpired):
			return Person{}, apierr.New(apierr.CodeQRExpired, qrExpiredDetail)
		case errors.Is(qrErr, ErrQRInvalid):
			return Person{}, apierr.New(apierr.CodeQRInvalid, qrInvalidDetail)
		case qrErr != nil:
			return Person{}, fmt.Errorf("resolve qr: %w", qrErr)
		}
		row, err = q.GetScanUserByID(ctx, id)
	case t.StudentID != "":
		var sRow db.GetScanUserByStudentIDRow
		sRow, err = q.GetScanUserByStudentID(ctx, &t.StudentID)
		row = db.GetScanUserByIDRow(sRow)
	default:
		return Person{}, apierr.New(apierr.CodeValidationFailed, oneTargetDetail)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Person{}, apierr.New(apierr.CodeUserNotFound, userNotFoundDetail)
	}
	if err != nil {
		return Person{}, fmt.Errorf("get scan user: %w", err)
	}
	return Person{
		ID:        row.ID,
		Nickname:  row.Nickname,
		FirstName: row.FirstName,
		LastName:  row.LastName,
		StudentID: row.StudentID,
	}, nil
}

func checkStaff(ctx context.Context, q *db.Queries, staffID uuid.UUID) error {
	role, err := q.GetUserRole(ctx, staffID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotStaff()
	}
	if err != nil {
		return fmt.Errorf("get user role: %w", err)
	}
	if role != db.RoleStaff && role != db.RoleAdmin {
		return errNotStaff()
	}
	return nil
}

func checkOpen(ctx context.Context, q *db.Queries) error {
	site, err := q.GetSiteSettings(ctx)
	if err != nil {
		return fmt.Errorf("get site settings: %w", err)
	}
	if !site.ScanOpen {
		return apierr.New(apierr.CodeFeatureClosed, scansClosedDetail)
	}
	return nil
}

func getActivity(ctx context.Context, q *db.Queries, id uuid.UUID) (Activity, error) {
	row, err := q.GetActivity(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Activity{}, apierr.New(apierr.CodeActivityNotFound, activityNotFoundDetail)
	}
	if err != nil {
		return Activity{}, fmt.Errorf("get activity: %w", err)
	}
	if !row.IsActive {
		return Activity{}, apierr.New(apierr.CodeActivityInactive, activityInactiveDetail)
	}
	return Activity{
		ID:          row.ID,
		Name:        row.Name,
		Description: row.Description,
		Points:      row.Points,
		AllowRepeat: row.AllowRepeat,
	}, nil
}

func replay(ctx context.Context, q *db.Queries, key, activityID uuid.UUID, target Target) (Result, bool, error) {
	res, found, err := findByKey(ctx, q, key)
	if err != nil || !found {
		return Result{}, false, err
	}
	if !SameScan(res.Activity.ID, res.User.StudentID, activityID, target) {
		return Result{}, false, apierr.New(apierr.CodeConflict, keyReusedDetail)
	}
	return res, true, nil
}

func findByKey(ctx context.Context, q *db.Queries, key uuid.UUID) (Result, bool, error) {
	row, err := q.GetScanByIdempotencyKey(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, fmt.Errorf("get scan by idempotency key: %w", err)
	}
	return Result{
		ScanID:   row.ID,
		Replayed: true,
		User: Person{
			ID:        row.UserID,
			Nickname:  row.Nickname,
			FirstName: row.FirstName,
			LastName:  row.LastName,
			StudentID: row.StudentID,
		},
		Activity:      ActivityRef{ID: row.ActivityID, Name: row.ActivityName},
		PointsAwarded: row.Amount,
		ScannedAt:     row.CreatedAt.Time,
	}, true, nil
}

func errNotStaff() error {
	return apierr.New(apierr.CodeForbidden, notStaffDetail)
}

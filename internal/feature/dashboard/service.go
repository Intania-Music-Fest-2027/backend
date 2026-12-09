package dashboard

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/clock"
)

type Summary struct {
	Total     int
	Invited   int
	Target    int
	ByGender  []Bucket
	ByYear    []Bucket
	ByFaculty []Bucket
	Daily     []DayCount
}

type Service struct {
	pool  *pgxpool.Pool
	clock clock.Clock
}

func NewService(pool *pgxpool.Pool, c clock.Clock) *Service {
	return &Service{pool: pool, clock: c}
}

func (s *Service) Summary(ctx context.Context) (Summary, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Summary{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := db.New(tx)

	target, err := q.GetRegistrationTarget(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("get registration target: %w", err)
	}
	totals, err := q.CountDashboardTotals(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("count totals: %w", err)
	}
	genderRows, err := q.CountDashboardByGender(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("count by gender: %w", err)
	}
	yearRows, err := q.CountDashboardByYear(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("count by year: %w", err)
	}
	facultyRows, err := q.CountDashboardByFaculty(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("count by faculty: %w", err)
	}
	dayRows, err := q.CountDashboardByDay(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("count by day: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Summary{}, fmt.Errorf("commit: %w", err)
	}

	genders := make(map[string]int, len(genderRows))
	for _, r := range genderRows {
		genders[r.Gender] = int(r.Members)
	}
	years := make(map[int]int, len(yearRows))
	noYear := 0
	for _, r := range yearRows {
		if r.Year == nil {
			noYear = int(r.Members)
			continue
		}
		years[int(*r.Year)] = int(r.Members)
	}
	faculties := make(map[string]int, len(facultyRows))
	noFaculty := 0
	for _, r := range facultyRows {
		if r.Faculty == nil {
			noFaculty = int(r.Members)
			continue
		}
		faculties[*r.Faculty] = int(r.Members)
	}
	days := make([]DayCount, 0, len(dayRows))
	for _, r := range dayRows {
		days = append(days, DayCount{Day: r.Day.Time, Count: int(r.Members)})
	}

	return Summary{
		Total:     int(totals.Total),
		Invited:   int(totals.Invited),
		Target:    int(target),
		ByGender:  ByGender(genders),
		ByYear:    ByYear(years, noYear),
		ByFaculty: ByFaculty(faculties, noFaculty),
		Daily:     FillDays(days, s.clock.Now()),
	}, nil
}

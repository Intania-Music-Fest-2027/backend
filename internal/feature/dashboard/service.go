package dashboard

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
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
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) Summary(ctx context.Context) (Summary, error) {
	q := db.New(s.pool)

	target, err := q.GetRegistrationTarget(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("get registration target: %w", err)
	}
	rows, err := q.CountDashboard(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("count dashboard: %w", err)
	}

	var total, invited, noYear, noFaculty int
	genders := map[string]int{}
	years := map[int]int{}
	faculties := map[string]int{}
	days := []DayCount{}
	for _, r := range rows {
		members := int(r.Members)
		switch r.Kind {
		case "total":
			total = members
			invited = int(r.Invited)
		case "gender":
			genders[r.Gender] = members
		case "year":
			if r.Year == nil {
				noYear = members
				continue
			}
			years[int(*r.Year)] = members
		case "faculty":
			if r.Faculty == nil {
				noFaculty = members
				continue
			}
			faculties[*r.Faculty] = members
		case "day":
			days = append(days, DayCount{Day: r.Day.Time, Count: members})
		}
	}

	return Summary{
		Total:     total,
		Invited:   invited,
		Target:    int(target),
		ByGender:  ByGender(genders),
		ByYear:    ByYear(years, noYear),
		ByFaculty: ByFaculty(faculties, noFaculty),
		Daily:     days,
	}, nil
}

package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

type dashboardOutput struct {
	Body struct {
		Total     int           `json:"total" doc:"Users who signed up. Staff and admins are not counted"`
		Invited   int           `json:"invited" doc:"Counted users who entered an invite code"`
		Target    int           `json:"target" doc:"Sign-up target from site settings"`
		ByGender  []bucketRow   `json:"by_gender" doc:"Always male, female, lgbtq, unspecified, in this order"`
		ByYear    []bucketRow   `json:"by_year" doc:"Class year ascending, then none (year not set) last"`
		ByFaculty []bucketRow   `json:"by_faculty" doc:"2-digit faculty code ascending, then none (faculty not set) last"`
		Daily     []dayCountRow `json:"daily" doc:"Sign-ups per Asia/Bangkok day, ascending. Days with no sign-ups are left out. Empty when there are no users"`
	}
}

type bucketRow struct {
	Key   string `json:"key" doc:"Bucket name"`
	Count int    `json:"count" doc:"Users in this bucket"`
}

type dayCountRow struct {
	Date  string `json:"date" format:"date" doc:"Day in Asia/Bangkok, YYYY-MM-DD"`
	Count int    `json:"count" doc:"Users who signed up on this day"`
}

func Register(admin huma.API, svc *Service, authSvc *auth.Service) {
	huma.Register(admin, huma.Operation{
		OperationID: "admin-dashboard",
		Method:      http.MethodGet,
		Path:        "/dashboard",
		Summary:     "Show sign-up statistics",
		Description: "Admin only. Returns 401 UNAUTHORIZED when not signed in, and 403 FORBIDDEN when the signed-in user is not an admin (staff are denied too).",
		Tags:        []string{"dashboard"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*dashboardOutput, error) {
		if err := authSvc.RequireAdmin(ctx); err != nil {
			return nil, err
		}
		sum, err := svc.Summary(ctx)
		if err != nil {
			return nil, err
		}
		out := &dashboardOutput{}
		out.Body.Total = sum.Total
		out.Body.Invited = sum.Invited
		out.Body.Target = sum.Target
		out.Body.ByGender = toBucketRows(sum.ByGender)
		out.Body.ByYear = toBucketRows(sum.ByYear)
		out.Body.ByFaculty = toBucketRows(sum.ByFaculty)
		out.Body.Daily = make([]dayCountRow, 0, len(sum.Daily))
		for _, d := range sum.Daily {
			out.Body.Daily = append(out.Body.Daily, dayCountRow{Date: d.Day.Format(time.DateOnly), Count: d.Count})
		}
		return out, nil
	})
}

func toBucketRows(buckets []Bucket) []bucketRow {
	rows := make([]bucketRow, 0, len(buckets))
	for _, b := range buckets {
		rows = append(rows, bucketRow{Key: b.Key, Count: b.Count})
	}
	return rows
}

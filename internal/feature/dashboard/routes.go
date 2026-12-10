package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type dashboardOutput struct {
	Body struct {
		Total     int           `json:"total" doc:"Users who signed up. Staff and admins are not counted"`
		Invited   int           `json:"invited" doc:"Counted users who entered an invite code"`
		Target    int           `json:"target" doc:"Sign-up target from site settings"`
		ByGender  []bucketRow   `json:"by_gender" doc:"Always male, female, lgbtq, unspecified, in this order. 0 when empty"`
		ByYear    []bucketRow   `json:"by_year" doc:"Class year ascending. Years with no users are left out. Then none (year not set), always last, can be 0"`
		ByFaculty []bucketRow   `json:"by_faculty" doc:"2-digit faculty code ascending. Codes with no users are left out. Then none (faculty not set), always last, can be 0"`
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

type settingsOutput struct {
	Body settingsBody
}

type settingsBody struct {
	RegistrationPhase settings.Phase `json:"registrationPhase" enum:"closed,eng,chula,all" doc:"Who can sign up: closed (nobody), eng (Engineering students), chula (adds all Chula students), all (adds staff, alumni and outside accounts). Each phase includes the ones before it"`
	GroupRankPageOpen bool           `json:"groupRankPageOpen" doc:"Group rank page switch. The page is open only when this is true and registrationPhase is eng"`
	RewardPageOpen    bool           `json:"rewardPageOpen" doc:"Reward page is open"`
}

type updateSettingsInput struct {
	Body struct {
		RegistrationPhase *settings.Phase `json:"registrationPhase,omitempty" enum:"closed,eng,chula,all" doc:"Leave out or send null to keep the current phase"`
		GroupRankPageOpen *bool           `json:"groupRankPageOpen,omitempty" doc:"Leave out or send null to keep the current value"`
		RewardPageOpen    *bool           `json:"rewardPageOpen,omitempty" doc:"Leave out or send null to keep the current value"`
	}
}

func Register(admin huma.API, svc *Service, settingsSvc *settings.Service) {
	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-dashboard",
		Method:      http.MethodGet,
		Path:        "/dashboard",
		Summary:     "Show sign-up statistics",
		Description: "Admin only. Returns 401 UNAUTHORIZED when not signed in, and 403 FORBIDDEN when the signed-in user is not an admin (staff are denied too).",
		Tags:        []string{"dashboard"},
		Responses: map[string]*huma.Response{
			"200": {Content: map[string]*huma.MediaType{
				"application/json": {Examples: dashboardExamples()},
			}},
		},
	}), func(ctx context.Context, _ *struct{}) (*dashboardOutput, error) {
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

	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-get-settings",
		Method:      http.MethodGet,
		Path:        "/settings",
		Summary:     "Show the admin settings",
		Description: "Admin only. Returns 401 UNAUTHORIZED when not signed in, and 403 FORBIDDEN when the signed-in user is not an admin (staff are denied too).",
		Tags:        []string{"settings"},
	}), func(ctx context.Context, _ *struct{}) (*settingsOutput, error) {
		row, err := settingsSvc.Get(ctx)
		if err != nil {
			return nil, err
		}
		return toSettingsOutput(row), nil
	})

	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-update-settings",
		Method:      http.MethodPatch,
		Path:        "/settings",
		Summary:     "Change the admin settings",
		Description: "Admin only. Returns 401 UNAUTHORIZED when not signed in, and 403 FORBIDDEN when the signed-in user is not an admin (staff are denied too). Send only the fields to change. Returns all settings after the change.",
		Tags:        []string{"settings"},
	}, apierr.BodyDocs(huma.ErrorDetail{Message: "expected value to be one of \"closed, eng, chula, all\"", Location: "body.registrationPhase", Value: "everyone"})...), func(ctx context.Context, in *updateSettingsInput) (*settingsOutput, error) {
		row, err := settingsSvc.Update(ctx, settings.Patch{
			Phase:             in.Body.RegistrationPhase,
			GroupRankPageOpen: in.Body.GroupRankPageOpen,
			RewardPageOpen:    in.Body.RewardPageOpen,
		})
		if err != nil {
			return nil, err
		}
		return toSettingsOutput(row), nil
	})
}

func toSettingsOutput(row db.SiteSetting) *settingsOutput {
	return &settingsOutput{Body: settingsBody{
		RegistrationPhase: settings.PhaseOfRow(row),
		GroupRankPageOpen: row.GroupRankPageOpen,
		RewardPageOpen:    row.RewardPageOpen,
	}}
}

func toBucketRows(buckets []Bucket) []bucketRow {
	rows := make([]bucketRow, 0, len(buckets))
	for _, b := range buckets {
		rows = append(rows, bucketRow{Key: b.Key, Count: b.Count})
	}
	return rows
}

func dashboardExamples() map[string]*huma.Example {
	return map[string]*huma.Example{
		"typical": {
			Summary: "Typical",
			Value: map[string]any{
				"total":   1250,
				"invited": 310,
				"target":  12000,
				"by_gender": []bucketRow{
					{Key: "male", Count: 610},
					{Key: "female", Count: 540},
					{Key: "lgbtq", Count: 45},
					{Key: "unspecified", Count: 55},
				},
				"by_year": []bucketRow{
					{Key: "1", Count: 420},
					{Key: "2", Count: 380},
					{Key: "3", Count: 230},
					{Key: "4", Count: 140},
					{Key: "none", Count: 80},
				},
				"by_faculty": []bucketRow{
					{Key: "21", Count: 900},
					{Key: "22", Count: 60},
					{Key: "23", Count: 120},
					{Key: "26", Count: 90},
					{Key: "none", Count: 80},
				},
				"daily": []dayCountRow{
					{Date: "2026-12-01", Count: 400},
					{Date: "2026-12-02", Count: 350},
					{Date: "2026-12-04", Count: 300},
					{Date: "2026-12-05", Count: 200},
				},
			},
		},
		"empty": {
			Summary: "No sign-ups yet",
			Value: map[string]any{
				"total":   0,
				"invited": 0,
				"target":  12000,
				"by_gender": []bucketRow{
					{Key: "male", Count: 0},
					{Key: "female", Count: 0},
					{Key: "lgbtq", Count: 0},
					{Key: "unspecified", Count: 0},
				},
				"by_year":    []bucketRow{{Key: "none", Count: 0}},
				"by_faculty": []bucketRow{{Key: "none", Count: 0}},
				"daily":      []dayCountRow{},
			},
		},
	}
}

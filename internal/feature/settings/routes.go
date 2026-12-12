package settings

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	cacheControl = "public, max-age=5"
	adminOnly    = "Admin only. Returns 401 UNAUTHORIZED when not signed in, and 403 FORBIDDEN when the signed-in user is not an admin (staff are denied too)."
)

type settingsBody struct {
	RegistrationPhase Phase `json:"registrationPhase" enum:"closed,eng,chula,all" doc:"Who can sign up: closed (nobody), eng (Engineering students), chula (adds all Chula students), all (adds staff, alumni and outside accounts). Each phase includes the ones before it"`
	GroupRankPageOpen bool  `json:"groupRankPageOpen" doc:"Group rank page switch. The page is open only when this is true and registrationPhase is not closed"`
	RewardPageOpen    bool  `json:"rewardPageOpen" doc:"Reward page is open"`
}

type publicSettingsOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         settingsBody
}

type settingsOutput struct {
	Body settingsBody
}

type updateSettingsInput struct {
	Body struct {
		RegistrationPhase *Phase `json:"registrationPhase,omitempty" enum:"closed,eng,chula,all" doc:"Leave out or send null to keep the current phase"`
		GroupRankPageOpen *bool  `json:"groupRankPageOpen,omitempty" doc:"Leave out or send null to keep the current value"`
		RewardPageOpen    *bool  `json:"rewardPageOpen,omitempty" doc:"Leave out or send null to keep the current value"`
	}
}

func Register(public, admin huma.API, svc *Service, userID func(context.Context) (uuid.UUID, error)) {
	huma.Register(public, apierr.WithErrors(huma.Operation{
		OperationID: "settings-get",
		Method:      http.MethodGet,
		Path:        "/settings",
		Summary:     "Show who can sign up and which pages are open",
		Description: "Anyone can call it. Clients may cache the response for 5 seconds.",
		Tags:        []string{"settings"},
	}), func(ctx context.Context, _ *struct{}) (*publicSettingsOutput, error) {
		row, err := svc.Get(ctx)
		if err != nil {
			return nil, err
		}
		return &publicSettingsOutput{CacheControl: cacheControl, Body: toSettingsBody(row)}, nil
	})

	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-get-settings",
		Method:      http.MethodGet,
		Path:        "/settings",
		Summary:     "Show the admin settings",
		Description: adminOnly,
		Tags:        []string{"settings"},
	}), func(ctx context.Context, _ *struct{}) (*settingsOutput, error) {
		row, err := svc.Get(ctx)
		if err != nil {
			return nil, err
		}
		return &settingsOutput{Body: toSettingsBody(row)}, nil
	})

	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-update-settings",
		Method:      http.MethodPatch,
		Path:        "/settings",
		Summary:     "Change the admin settings",
		Description: adminOnly + " Send only the fields to change. Returns all settings after the change.",
		Tags:        []string{"settings"},
	}, apierr.BodyDocs(huma.ErrorDetail{Message: "expected value to be one of \"closed, eng, chula, all\"", Location: "body.registrationPhase", Value: "everyone"})...), func(ctx context.Context, in *updateSettingsInput) (*settingsOutput, error) {
		adminID, err := userID(ctx)
		if err != nil {
			return nil, err
		}
		row, err := svc.Update(ctx, adminID, Patch{
			Phase:             in.Body.RegistrationPhase,
			GroupRankPageOpen: in.Body.GroupRankPageOpen,
			RewardPageOpen:    in.Body.RewardPageOpen,
		})
		if err != nil {
			return nil, err
		}
		return &settingsOutput{Body: toSettingsBody(row)}, nil
	})
}

func toSettingsBody(row db.SiteSetting) settingsBody {
	return settingsBody{
		RegistrationPhase: PhaseOfRow(row),
		GroupRankPageOpen: row.GroupRankPageOpen,
		RewardPageOpen:    row.RewardPageOpen,
	}
}

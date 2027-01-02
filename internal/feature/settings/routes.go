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
	RegistrationPhase Phase        `json:"registrationPhase" enum:"closed,eng,chula,all" doc:"Who can sign up: closed (nobody), eng (Engineering students), chula (adds all Chula students), all (adds staff, alumni and outside accounts). Each phase includes the ones before it"`
	GroupRankPageOpen bool         `json:"groupRankPageOpen" doc:"Group rank page switch. The page is open only when this is true and registrationPhase is not closed"`
	RewardPageOpen    bool         `json:"rewardPageOpen" doc:"Reward page is open"`
	InvitePoints      invitePoints `json:"invitePoints" doc:"Points each side gets when a user enters an invite code, at sign-up or later. A change applies only to invites made after it"`
}

type invitePoints struct {
	EngInviter   int32 `json:"engInviter" doc:"Points to the inviter when the inviter is an Engineering student"`
	EngInvitee   int32 `json:"engInvitee" doc:"Points to the user who enters the code when the inviter is an Engineering student"`
	OtherInviter int32 `json:"otherInviter" doc:"Points to the inviter when the inviter is anyone else"`
	OtherInvitee int32 `json:"otherInvitee" doc:"Points to the user who enters the code when the inviter is anyone else"`
}

type invitePointsPatch struct {
	EngInviter   *int32 `json:"engInviter,omitempty" minimum:"0" maximum:"2147483647" doc:"Leave out or send null to keep the current value"`
	EngInvitee   *int32 `json:"engInvitee,omitempty" minimum:"0" maximum:"2147483647" doc:"Leave out or send null to keep the current value"`
	OtherInviter *int32 `json:"otherInviter,omitempty" minimum:"0" maximum:"2147483647" doc:"Leave out or send null to keep the current value"`
	OtherInvitee *int32 `json:"otherInvitee,omitempty" minimum:"0" maximum:"2147483647" doc:"Leave out or send null to keep the current value"`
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
		RegistrationPhase *Phase             `json:"registrationPhase,omitempty" enum:"closed,eng,chula,all" doc:"Leave out or send null to keep the current phase"`
		GroupRankPageOpen *bool              `json:"groupRankPageOpen,omitempty" doc:"Leave out or send null to keep the current value"`
		RewardPageOpen    *bool              `json:"rewardPageOpen,omitempty" doc:"Leave out or send null to keep the current value"`
		InvitePoints      *invitePointsPatch `json:"invitePoints,omitempty" doc:"Leave out or send null to keep all invite points. Inside it, send only the values to change"`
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
		p := Patch{
			Phase:             in.Body.RegistrationPhase,
			GroupRankPageOpen: in.Body.GroupRankPageOpen,
			RewardPageOpen:    in.Body.RewardPageOpen,
		}
		if ip := in.Body.InvitePoints; ip != nil {
			p.EngInviterPoints, p.EngInviteePoints = ip.EngInviter, ip.EngInvitee
			p.OtherInviterPoints, p.OtherInviteePoints = ip.OtherInviter, ip.OtherInvitee
		}
		row, err := svc.Update(ctx, adminID, p)
		if err != nil {
			return nil, err
		}
		return &settingsOutput{Body: toSettingsBody(row)}, nil
	})
}

func toSettingsBody(row db.GetSiteSettingsRow) settingsBody {
	return settingsBody{
		RegistrationPhase: PhaseOfRow(row),
		GroupRankPageOpen: row.GroupRankPageOpen,
		RewardPageOpen:    row.RewardPageOpen,
		InvitePoints: invitePoints{
			EngInviter:   row.EngInviterPoints,
			EngInvitee:   row.EngInviteePoints,
			OtherInviter: row.OtherInviterPoints,
			OtherInvitee: row.OtherInviteePoints,
		},
	}
}

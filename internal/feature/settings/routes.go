package settings

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	cacheControl = "public, max-age=5"
	emptyDetail  = "Send at least one setting to change."
)

type publicView struct {
	RoundEngOpen      bool `json:"roundEngOpen" doc:"Early-bird sign-up for Engineering students is open"`
	RoundChulaOpen    bool `json:"roundChulaOpen" doc:"Sign-up for Chula students is open"`
	RoundExternalOpen bool `json:"roundExternalOpen" doc:"Sign-up for staff, alumni and others is on. It works only while roundChulaOpen is also on"`
	GroupRankPageOpen bool `json:"groupRankPageOpen" doc:"Group Rank page is open"`
	RewardPageOpen    bool `json:"rewardPageOpen" doc:"Reward page is open"`
}

type publicOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         publicView
}

type adminView struct {
	RoundEngOpen          bool      `json:"roundEngOpen" doc:"Early-bird sign-up for Engineering students is open. Editable"`
	RoundChulaOpen        bool      `json:"roundChulaOpen" doc:"Sign-up for Chula students is open. Editable"`
	RoundExternalOpen     bool      `json:"roundExternalOpen" doc:"Sign-up for staff, alumni and others is on. Works only while roundChulaOpen is on. Editable"`
	GroupRankPageOpen     bool      `json:"groupRankPageOpen" doc:"Group Rank page is open. Editable"`
	RewardPageOpen        bool      `json:"rewardPageOpen" doc:"Reward page is open. Editable"`
	MapPageOpen           bool      `json:"mapPageOpen" doc:"Map page is open. Read-only for now"`
	EngInviterPoints      int32     `json:"engInviterPoints" doc:"Points to the inviter when the inviter is an Engineering student. Read-only for now"`
	EngInviteePoints      int32     `json:"engInviteePoints" doc:"Points to the invitee when the inviter is an Engineering student. Read-only for now"`
	OtherInviterPoints    int32     `json:"otherInviterPoints" doc:"Points to the inviter otherwise. Read-only for now"`
	OtherInviteePoints    int32     `json:"otherInviteePoints" doc:"Points to the invitee otherwise. Read-only for now"`
	RedeemOpen            bool      `json:"redeemOpen" doc:"Users can type admin codes after sign-up. Read-only for now"`
	RewardEngVisible      bool      `json:"rewardEngVisible" doc:"Engineering-only rewards are visible. Read-only for now"`
	RewardGeneralVisible  bool      `json:"rewardGeneralVisible" doc:"General rewards are visible. Read-only for now"`
	RedemptionEngOpen     bool      `json:"redemptionEngOpen" doc:"Engineering-only rewards can be redeemed. Read-only for now"`
	RedemptionGeneralOpen bool      `json:"redemptionGeneralOpen" doc:"General rewards can be redeemed. Read-only for now"`
	FoodTicketOpen        bool      `json:"foodTicketOpen" doc:"Staff can scan food-ticket pickup. Read-only for now"`
	EventEntryOpen        bool      `json:"eventEntryOpen" doc:"Staff can scan event entry. Read-only for now"`
	ScanOpen              bool      `json:"scanOpen" doc:"Staff can scan at activities. Read-only for now"`
	RegistrationTarget    int32     `json:"registrationTarget" doc:"Sign-up target shown on the admin dashboard. Read-only for now"`
	UpdatedAt             time.Time `json:"updatedAt" doc:"Last change to any setting"`
}

type adminOutput struct {
	Body adminView
}

type patchInput struct {
	Body struct {
		RoundEngOpen      *bool `json:"roundEngOpen,omitempty" doc:"Open or close early-bird sign-up for Engineering students"`
		RoundChulaOpen    *bool `json:"roundChulaOpen,omitempty" doc:"Open or close sign-up for Chula students"`
		RoundExternalOpen *bool `json:"roundExternalOpen,omitempty" doc:"Open or close sign-up for staff, alumni and others"`
		GroupRankPageOpen *bool `json:"groupRankPageOpen,omitempty" doc:"Open or close the Group Rank page"`
		RewardPageOpen    *bool `json:"rewardPageOpen,omitempty" doc:"Open or close the Reward page"`
	}
}

type patchOutput struct {
	Body struct {
		RoundEngOpen      bool      `json:"roundEngOpen"`
		RoundChulaOpen    bool      `json:"roundChulaOpen"`
		RoundExternalOpen bool      `json:"roundExternalOpen"`
		GroupRankPageOpen bool      `json:"groupRankPageOpen"`
		RewardPageOpen    bool      `json:"rewardPageOpen"`
		UpdatedAt         time.Time `json:"updatedAt"`
	}
}

func Register(public, admin huma.API, svc *Service, userID func(context.Context) (uuid.UUID, error)) {
	huma.Register(public, apierr.WithErrors(huma.Operation{
		OperationID: "settings-get",
		Method:      http.MethodGet,
		Path:        "/settings",
		Summary:     "Read which sign-up rounds and pages are open",
		Description: "The server caches the values for 5 seconds and clients may cache the response for 5 more, so a change can take up to about 10 seconds to show.",
		Tags:        []string{"settings"},
	}), func(ctx context.Context, _ *struct{}) (*publicOutput, error) {
		row, err := svc.Get(ctx)
		if err != nil {
			return nil, err
		}
		return &publicOutput{CacheControl: cacheControl, Body: toPublicView(row)}, nil
	})

	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-settings-get",
		Method:      http.MethodGet,
		Path:        "/settings",
		Summary:     "Read all site settings",
		Description: "Always reads the database, never the cache, so it shows changes made on any server.",
		Tags:        []string{"settings"},
	}), func(ctx context.Context, _ *struct{}) (*adminOutput, error) {
		row, err := svc.Fresh(ctx)
		if err != nil {
			return nil, err
		}
		return &adminOutput{Body: toAdminView(row)}, nil
	})

	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-settings-update",
		Method:      http.MethodPatch,
		Path:        "/settings",
		Summary:     "Open or close sign-up rounds and pages",
		Description: "Changes only the fields that are sent. GET /settings on other servers may show the old values for up to about 10 seconds.",
		Tags:        []string{"settings"},
	}, apierr.BodyDocs(huma.ErrorDetail{Message: "unexpected property", Location: "body.scanOpen", Value: true})...), func(ctx context.Context, in *patchInput) (*patchOutput, error) {
		adminID, err := userID(ctx)
		if err != nil {
			return nil, err
		}
		t := Toggles{
			RoundEngOpen:      in.Body.RoundEngOpen,
			RoundChulaOpen:    in.Body.RoundChulaOpen,
			RoundExternalOpen: in.Body.RoundExternalOpen,
			GroupRankPageOpen: in.Body.GroupRankPageOpen,
			RewardPageOpen:    in.Body.RewardPageOpen,
		}
		if t.Empty() {
			return nil, apierr.New(apierr.CodeValidationFailed, emptyDetail)
		}
		row, err := svc.UpdateToggles(ctx, adminID, t)
		if err != nil {
			return nil, err
		}
		out := &patchOutput{}
		out.Body.RoundEngOpen = row.RoundEngOpen
		out.Body.RoundChulaOpen = row.RoundChulaOpen
		out.Body.RoundExternalOpen = row.RoundExternalOpen
		out.Body.GroupRankPageOpen = row.GroupRankPageOpen
		out.Body.RewardPageOpen = row.RewardPageOpen
		out.Body.UpdatedAt = row.UpdatedAt.Time
		return out, nil
	})
}

func toPublicView(r db.SiteSetting) publicView {
	return publicView{
		RoundEngOpen:      r.RoundEngOpen,
		RoundChulaOpen:    r.RoundChulaOpen,
		RoundExternalOpen: r.RoundExternalOpen,
		GroupRankPageOpen: r.GroupRankPageOpen,
		RewardPageOpen:    r.RewardPageOpen,
	}
}

func toAdminView(r db.SiteSetting) adminView {
	return adminView{
		RoundEngOpen:          r.RoundEngOpen,
		RoundChulaOpen:        r.RoundChulaOpen,
		RoundExternalOpen:     r.RoundExternalOpen,
		GroupRankPageOpen:     r.GroupRankPageOpen,
		RewardPageOpen:        r.RewardPageOpen,
		MapPageOpen:           r.MapPageOpen,
		EngInviterPoints:      r.EngInviterPoints,
		EngInviteePoints:      r.EngInviteePoints,
		OtherInviterPoints:    r.OtherInviterPoints,
		OtherInviteePoints:    r.OtherInviteePoints,
		RedeemOpen:            r.RedeemOpen,
		RewardEngVisible:      r.RewardEngVisible,
		RewardGeneralVisible:  r.RewardGeneralVisible,
		RedemptionEngOpen:     r.RedemptionEngOpen,
		RedemptionGeneralOpen: r.RedemptionGeneralOpen,
		FoodTicketOpen:        r.FoodTicketOpen,
		EventEntryOpen:        r.EventEntryOpen,
		ScanOpen:              r.ScanOpen,
		RegistrationTarget:    r.RegistrationTarget,
		UpdatedAt:             r.UpdatedAt.Time,
	}
}

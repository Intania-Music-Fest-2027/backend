package activities

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type ScanTarget struct {
	ActivityID uuid.UUID `json:"activityId" format:"uuid" doc:"Activity to award"`
	QR         *string   `json:"qr,omitempty" nullable:"true" maxLength:"512" doc:"Payload of the person's entry QR. Send exactly one of qr or studentId"`
	StudentID  *string   `json:"studentId,omitempty" nullable:"true" pattern:"^[0-9]{10}$" example:"6530000021" doc:"Student ID typed by staff when the QR cannot be scanned. Send exactly one of qr or studentId"`
}

type previewInput struct {
	Body ScanTarget
}

type awardInput struct {
	Body struct {
		ScanTarget
		IdempotencyKey uuid.UUID `json:"idempotencyKey" format:"uuid" doc:"New UUID per confirm press. Sending the same key again returns the first result and writes nothing"`
	}
}

type personOut struct {
	Nickname  *string `json:"nickname" doc:"Nickname, if set"`
	FirstName string  `json:"firstName"`
	LastName  string  `json:"lastName"`
	StudentID *string `json:"studentId" doc:"Student ID, if the person has one"`
}

type activityRefOut struct {
	ID   uuid.UUID `json:"id" format:"uuid"`
	Name string    `json:"name"`
}

type activityOut struct {
	ID          uuid.UUID `json:"id" format:"uuid"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Points      int32     `json:"points" doc:"Points per scan right now"`
	AllowRepeat bool      `json:"allowRepeat" doc:"The same person can get points again"`
}

type scanBody struct {
	ScanID        uuid.UUID      `json:"scanId" format:"uuid"`
	Replayed      bool           `json:"replayed" doc:"True when this idempotency key was used before. Nothing new was written"`
	User          personOut      `json:"user"`
	Activity      activityRefOut `json:"activity"`
	PointsAwarded int32          `json:"pointsAwarded" doc:"Points given by this scan, fixed at award time"`
	ScannedAt     time.Time      `json:"scannedAt"`
}

type scanOutput struct {
	Body scanBody
}

type previewOutput struct {
	Body struct {
		User           personOut   `json:"user"`
		Activity       activityOut `json:"activity"`
		AlreadyScanned bool        `json:"alreadyScanned" doc:"The person already got points for this activity"`
	}
}

type listOutput struct {
	Body []activityOut
}

type myScanOut struct {
	ScanID       uuid.UUID `json:"scanId" format:"uuid"`
	ActivityID   uuid.UUID `json:"activityId" format:"uuid"`
	ActivityName string    `json:"activityName"`
	Points       int32     `json:"points" doc:"Points this scan gave"`
	ScannedAt    time.Time `json:"scannedAt"`
}

type mineOutput struct {
	Body struct {
		Activities          []myScanOut `json:"activities" doc:"My activity scans, newest first"`
		TotalActivityPoints int64       `json:"totalActivityPoints"`
	}
}

func Register(user huma.API, svc *Service) {
	scanDocs := []apierr.Doc{
		apierr.NewDoc(apierr.CodeForbidden, notStaffDetail),
		apierr.NewDoc(apierr.CodeFeatureClosed, scansClosedDetail),
		apierr.NewDoc(apierr.CodeActivityNotFound, activityNotFoundDetail),
		apierr.NewDoc(apierr.CodeActivityInactive, activityInactiveDetail),
		apierr.NewDoc(apierr.CodeUserNotFound, userNotFoundDetail),
		apierr.NewDoc(apierr.CodeQRInvalid, qrInvalidDetail),
		apierr.NewDoc(apierr.CodeQRExpired, qrExpiredDetail),
	}
	bodyDocs := apierr.BodyDocs(huma.ErrorDetail{Message: oneTargetDetail, Location: "body"})

	huma.Register(user, apierr.WithErrors(huma.Operation{
		OperationID: "activity-scan-preview",
		Method:      http.MethodPost,
		Path:        "/staff/activity-scans/preview",
		Summary:     "Show who will get activity points, without giving them",
		Tags:        []string{"activities"},
	}, slices.Concat(scanDocs, bodyDocs)...), func(ctx context.Context, in *previewInput) (*previewOutput, error) {
		staffID, err := auth.UserID(ctx)
		if err != nil {
			return nil, err
		}
		target, err := ParseTarget(in.Body.QR, in.Body.StudentID)
		if err != nil {
			return nil, err
		}
		p, err := svc.Preview(ctx, staffID, in.Body.ActivityID, target)
		if err != nil {
			return nil, err
		}
		out := &previewOutput{}
		out.Body.User = toPersonOut(p.User)
		out.Body.Activity = toActivityOut(p.Activity)
		out.Body.AlreadyScanned = p.AlreadyScanned
		return out, nil
	})

	huma.Register(user, apierr.WithErrors(huma.Operation{
		OperationID: "activity-scan-award",
		Method:      http.MethodPost,
		Path:        "/staff/activity-scans",
		Summary:     "Give activity points to a person",
		Tags:        []string{"activities"},
	}, slices.Concat(scanDocs, []apierr.Doc{
		apierr.NewDoc(apierr.CodeAlreadyScanned, alreadyScannedDetail),
		apierr.NewDoc(apierr.CodeConflict, keyReusedDetail),
	}, bodyDocs)...), func(ctx context.Context, in *awardInput) (*scanOutput, error) {
		staffID, err := auth.UserID(ctx)
		if err != nil {
			return nil, err
		}
		target, err := ParseTarget(in.Body.QR, in.Body.StudentID)
		if err != nil {
			return nil, err
		}
		if err := CheckKey(in.Body.IdempotencyKey); err != nil {
			return nil, err
		}
		res, err := svc.Award(ctx, staffID, in.Body.ActivityID, target, in.Body.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		return &scanOutput{Body: toScanBody(res)}, nil
	})

	huma.Register(user, apierr.WithErrors(huma.Operation{
		OperationID: "activities-list",
		Method:      http.MethodGet,
		Path:        "/activities",
		Summary:     "List active activities",
		Tags:        []string{"activities"},
	}), func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		rows, err := svc.ListActive(ctx)
		if err != nil {
			return nil, err
		}
		out := &listOutput{Body: make([]activityOut, 0, len(rows))}
		for _, a := range rows {
			out.Body = append(out.Body, toActivityOut(a))
		}
		return out, nil
	})

	huma.Register(user, apierr.WithErrors(huma.Operation{
		OperationID: "me-activities",
		Method:      http.MethodGet,
		Path:        "/me/activities",
		Summary:     "List my activity scans and activity points",
		Tags:        []string{"activities"},
	}), func(ctx context.Context, _ *struct{}) (*mineOutput, error) {
		userID, err := auth.UserID(ctx)
		if err != nil {
			return nil, err
		}
		mine, err := svc.Mine(ctx, userID)
		if err != nil {
			return nil, err
		}
		out := &mineOutput{}
		out.Body.Activities = make([]myScanOut, 0, len(mine.Scans))
		for _, s := range mine.Scans {
			out.Body.Activities = append(out.Body.Activities, myScanOut{
				ScanID:       s.ScanID,
				ActivityID:   s.ActivityID,
				ActivityName: s.ActivityName,
				Points:       s.Points,
				ScannedAt:    s.ScannedAt,
			})
		}
		out.Body.TotalActivityPoints = mine.TotalPoints
		return out, nil
	})
}

func toScanBody(r Result) scanBody {
	return scanBody{
		ScanID:        r.ScanID,
		Replayed:      r.Replayed,
		User:          toPersonOut(r.User),
		Activity:      activityRefOut{ID: r.Activity.ID, Name: r.Activity.Name},
		PointsAwarded: r.PointsAwarded,
		ScannedAt:     r.ScannedAt,
	}
}

func toPersonOut(p Person) personOut {
	return personOut{Nickname: p.Nickname, FirstName: p.FirstName, LastName: p.LastName, StudentID: p.StudentID}
}

func toActivityOut(a Activity) activityOut {
	return activityOut{
		ID:          a.ID,
		Name:        a.Name,
		Description: a.Description,
		Points:      a.Points,
		AllowRepeat: a.AllowRepeat,
	}
}

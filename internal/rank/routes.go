package rank

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type groupsOutput struct {
	Body struct {
		Groups []groupRow `json:"groups" doc:"Engineering groups, best first. Always 21 entries"`
	}
}

type groupRow struct {
	Rank    int    `json:"rank" doc:"Position. Groups with the same members share a rank (1, 2, 2, 4)"`
	Group   string `json:"group" doc:"Engineering group name"`
	Members int    `json:"members" doc:"Users who signed up in this group"`
}

func Register(v1 huma.API, svc *Service) {
	huma.Register(v1, huma.Operation{
		OperationID: "rank-groups",
		Method:      http.MethodGet,
		Path:        "/rank/groups",
		Summary:     "List engineering groups ranked by sign-ups",
		Tags:        []string{"rank"},
		Errors:      []int{http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*groupsOutput, error) {
		rows, err := svc.Groups(ctx)
		if err != nil {
			return nil, err
		}
		out := &groupsOutput{}
		out.Body.Groups = make([]groupRow, 0, len(rows))
		for _, r := range rows {
			out.Body.Groups = append(out.Body.Groups, groupRow{Rank: r.Rank, Group: r.Group, Members: r.Members})
		}
		return out, nil
	})
}

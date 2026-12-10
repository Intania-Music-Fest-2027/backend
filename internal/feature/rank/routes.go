package rank

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

type groupsOutput struct {
	Body struct {
		Groups []groupRow `json:"groups" doc:"Engineering groups, best first. Always 18 entries"`
	}
}

type groupRow struct {
	Rank    int    `json:"rank" doc:"Position. Groups with the same members share a rank (1, 2, 2, 2, 5)"`
	Group   string `json:"group" doc:"Engineering group name"`
	Members int    `json:"members" doc:"Users who signed up in this group"`
}

func Register(v1 huma.API, svc *Service) {
	huma.Register(v1, huma.Operation{
		OperationID: "rank-groups",
		Method:      http.MethodGet,
		Path:        "/rank/groups",
		Summary:     "List engineering groups ranked by sign-ups",
		Description: "Lists all 18 engineering groups ranked by how many users signed up in each. Groups with the same count share a rank (1, 2, 2, 2, 5). Requires a signed-in user, else 401 UNAUTHORIZED. Returns 403 RANK_CLOSED while the group rank is closed.",
		Tags:        []string{"rank"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*groupsOutput, error) {
		if _, err := auth.UserID(ctx); err != nil {
			return nil, err
		}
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

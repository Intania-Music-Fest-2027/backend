package settings

import (
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
)

func TestChanges_OnlyChangedFields(t *testing.T) {
	old := db.SiteSetting{RoundEngOpen: true, RewardPageOpen: true}
	cur := db.SiteSetting{RoundEngOpen: false, RewardPageOpen: true, GroupRankPageOpen: true}
	if got := changes(old, cur); len(got) != 2 {
		t.Errorf("changes %v, want registration_phase and group_rank_page_open", got)
	}
	if got := changes(old, old); len(got) != 0 {
		t.Errorf("changes %v, want none", got)
	}
}

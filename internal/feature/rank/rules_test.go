package rank_test

import (
	"slices"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/rank"
)

func row(pos int, group string, members int) rank.Row {
	return rank.Row{Rank: pos, Group: group, Members: members}
}

func TestRanked(t *testing.T) {
	t.Parallel()
	canonical := []string{"A", "B", "C", "D", "E"}
	tests := []struct {
		name   string
		groups []string
		counts map[string]int
		want   []rank.Row
	}{
		{
			name:   "all zero keeps canonical order and shares rank 1",
			groups: canonical,
			counts: nil,
			want: []rank.Row{
				row(1, "A", 0), row(1, "B", 0), row(1, "C", 0), row(1, "D", 0), row(1, "E", 0),
			},
		},
		{
			name:   "tie at the top, zeros tie at the bottom",
			groups: canonical,
			counts: map[string]int{"A": 3, "C": 3, "B": 1},
			want: []rank.Row{
				row(1, "A", 3), row(1, "C", 3), row(3, "B", 1), row(4, "D", 0), row(4, "E", 0),
			},
		},
		{
			name:   "tie in the middle",
			groups: canonical,
			counts: map[string]int{"B": 5, "D": 2, "E": 2, "A": 1},
			want: []rank.Row{
				row(1, "B", 5), row(2, "D", 2), row(2, "E", 2), row(4, "A", 1), row(5, "C", 0),
			},
		},
		{
			name:   "RANK gap after a three-way tie",
			groups: canonical,
			counts: map[string]int{"A": 4, "B": 4, "C": 4, "D": 2, "E": 1},
			want: []rank.Row{
				row(1, "A", 4), row(1, "B", 4), row(1, "C", 4), row(4, "D", 2), row(5, "E", 1),
			},
		},
		{
			name:   "unknown group is ignored",
			groups: canonical,
			counts: map[string]int{"A": 2, "Z": 10},
			want: []rank.Row{
				row(1, "A", 2), row(2, "B", 0), row(2, "C", 0), row(2, "D", 0), row(2, "E", 0),
			},
		},
		{
			name:   "stable order inside a tie follows the list",
			groups: canonical,
			counts: map[string]int{"E": 2, "C": 2, "A": 2},
			want: []rank.Row{
				row(1, "A", 2), row(1, "C", 2), row(1, "E", 2), row(4, "B", 0), row(4, "D", 0),
			},
		},
		{
			name:   "empty group list gives no rows",
			groups: nil,
			counts: map[string]int{"A": 2},
			want:   []rank.Row{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := rank.Ranked(tt.groups, tt.counts)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Ranked() = %v, want %v", got, tt.want)
			}
		})
	}
}

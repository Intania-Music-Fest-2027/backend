package rank

import (
	"cmp"
	"slices"
)

type Row struct {
	Rank    int
	Group   string
	Members int
}

func Ranked(groups []string, counts map[string]int) []Row {
	rows := make([]Row, len(groups))
	for i, g := range groups {
		rows[i] = Row{Group: g, Members: counts[g]}
	}
	slices.SortStableFunc(rows, func(a, b Row) int {
		return cmp.Compare(b.Members, a.Members)
	})
	for i := range rows {
		if i > 0 && rows[i].Members == rows[i-1].Members {
			rows[i].Rank = rows[i-1].Rank
			continue
		}
		rows[i].Rank = i + 1
	}
	return rows
}

package dashboard

import (
	"slices"
	"strconv"
	"time"
)

const noneKey = "none"

var genders = []string{"male", "female", "lgbtq", "unspecified"}

type Bucket struct {
	Key   string
	Count int
}

type DayCount struct {
	Day   time.Time
	Count int
}

func ByGender(counts map[string]int) []Bucket {
	out := make([]Bucket, 0, len(genders))
	for _, g := range genders {
		out = append(out, Bucket{Key: g, Count: counts[g]})
	}
	return out
}

func ByYear(counts map[int]int, none int) []Bucket {
	years := make([]int, 0, len(counts))
	for y := range counts {
		years = append(years, y)
	}
	slices.Sort(years)
	out := make([]Bucket, 0, len(years)+1)
	for _, y := range years {
		out = append(out, Bucket{Key: strconv.Itoa(y), Count: counts[y]})
	}
	return append(out, Bucket{Key: noneKey, Count: none})
}

func ByFaculty(counts map[string]int, none int) []Bucket {
	codes := make([]string, 0, len(counts))
	for c := range counts {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	out := make([]Bucket, 0, len(codes)+1)
	for _, c := range codes {
		out = append(out, Bucket{Key: c, Count: counts[c]})
	}
	return append(out, Bucket{Key: noneKey, Count: none})
}

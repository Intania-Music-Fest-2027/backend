package dashboard

import (
	"slices"
	"strconv"
	"time"
)

const noneKey = "none"

var genders = []string{"male", "female", "lgbtq", "unspecified"}

var bangkok = time.FixedZone("Asia/Bangkok", 7*60*60)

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

func BangkokDate(now time.Time) time.Time {
	y, m, d := now.In(bangkok).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func FillDays(days []DayCount, now time.Time) []DayCount {
	if len(days) == 0 {
		return []DayCount{}
	}
	counts := make(map[string]int, len(days))
	for _, d := range days {
		counts[d.Day.Format(time.DateOnly)] = d.Count
	}
	first := days[0].Day
	last := days[len(days)-1].Day
	if today := BangkokDate(now); today.After(last) {
		last = today
	}
	out := make([]DayCount, 0, int(last.Sub(first).Hours()/24)+1)
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		out = append(out, DayCount{Day: day, Count: counts[day.Format(time.DateOnly)]})
	}
	return out
}

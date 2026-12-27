package lab

import "time"

// closures are unscheduled full-day NYSE closures beyond the rule calendar.
var closures = map[string]bool{
	"2018-12-05": true,
	"2025-01-09": true,
}

// IsTradingDay is a NYSE rule calendar: weekdays minus US market holidays
// (weekend-observed) and the unscheduled closures above. No data feed.
func IsTradingDay(d time.Time) bool {
	date := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	if wd := date.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	if closures[date.Format("2006-01-02")] {
		return false
	}
	y := date.Year()
	for _, yy := range []int{y - 1, y, y + 1} {
		for _, h := range marketHolidays(yy) {
			if h.Format("2006-01-02") == date.Format("2006-01-02") {
				return false
			}
		}
	}
	return true
}

// TradingDays counts inclusive exchange trading days between two ISO dates.
func TradingDays(from, to string) int {
	t0, err := time.Parse("2006-01-02", from)
	if err != nil {
		return 0
	}
	t1, err := time.Parse("2006-01-02", to)
	if err != nil || t1.Before(t0) {
		return 0
	}
	n := 0
	for d := t0; !d.After(t1); d = d.AddDate(0, 0, 1) {
		if IsTradingDay(d) {
			n++
		}
	}
	return n
}

// marketHolidays lists one year's observed NYSE holidays (dates may spill
// into adjacent years when a fixed holiday falls on a weekend).
func marketHolidays(y int) []time.Time {
	out := []time.Time{
		observed(time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)),
		nthWeekday(y, time.January, time.Monday, 3),  // MLK
		nthWeekday(y, time.February, time.Monday, 3), // Presidents
		easter(y).AddDate(0, 0, -2),                  // Good Friday
		lastWeekday(y, time.May, time.Monday),        // Memorial
		observed(time.Date(y, time.July, 4, 0, 0, 0, 0, time.UTC)),
		nthWeekday(y, time.September, time.Monday, 1),  // Labor
		nthWeekday(y, time.November, time.Thursday, 4), // Thanksgiving
		observed(time.Date(y, time.December, 25, 0, 0, 0, 0, time.UTC)),
	}
	if y >= 2022 {
		out = append(out, observed(time.Date(y, time.June, 19, 0, 0, 0, 0, time.UTC)))
	}
	return out
}

func observed(t time.Time) time.Time {
	switch t.Weekday() {
	case time.Saturday:
		return t.AddDate(0, 0, -1)
	case time.Sunday:
		return t.AddDate(0, 0, 1)
	}
	return t
}

func nthWeekday(y int, m time.Month, wd time.Weekday, n int) time.Time {
	first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	delta := (int(wd) - int(first.Weekday()) + 7) % 7
	return first.AddDate(0, 0, delta+7*(n-1))
}

func lastWeekday(y int, m time.Month, wd time.Weekday) time.Time {
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
	delta := (int(last.Weekday()) - int(wd) + 7) % 7
	return last.AddDate(0, 0, -delta)
}

// easter is the anonymous Gregorian computus for Easter Sunday.
func easter(y int) time.Time {
	a := y % 19
	b := y / 100
	c := y % 100
	d := b / 4
	e := b % 4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i := c / 4
	k := c % 4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := ((h + l - 7*m + 114) % 31) + 1
	return time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

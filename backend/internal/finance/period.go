package finance

import (
	"fmt"
	"time"
)

// Period is an inclusive range of calendar days (times are UTC midnights that
// stand for a business-local date).
type Period struct{ From, To time.Time }

func Day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// Today is the calendar date in the business timezone.
func Today(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return Day(y, m, d)
}

func Preset(name string, today time.Time, weekStart time.Weekday) (Period, error) {
	y, m, _ := today.Date()
	week := today.AddDate(0, 0, -((int(today.Weekday()) - int(weekStart) + 7) % 7))
	switch name {
	case "today":
		return Period{today, today}, nil
	case "yesterday":
		d := today.AddDate(0, 0, -1)
		return Period{d, d}, nil
	case "this_week":
		return Period{week, week.AddDate(0, 0, 6)}, nil
	case "last_week":
		return Period{week.AddDate(0, 0, -7), week.AddDate(0, 0, -1)}, nil
	case "", "this_month":
		return Period{Day(y, m, 1), Day(y, m+1, 0)}, nil
	case "last_month":
		return Period{Day(y, m-1, 1), Day(y, m, 0)}, nil
	case "this_year":
		return Period{Day(y, 1, 1), Day(y, 12, 31)}, nil
	case "last_year":
		return Period{Day(y-1, 1, 1), Day(y-1, 12, 31)}, nil
	}
	return Period{}, fmt.Errorf("unknown period %q", name)
}

func (p Period) Days() int { return int(p.To.Sub(p.From).Hours()/24) + 1 }

func (p Period) Contains(d time.Time) bool { return !d.Before(p.From) && !d.After(p.To) }

// Previous is the comparable period before p: whole months and years step back
// by calendar, anything else by its own length.
func (p Period) Previous() Period {
	y, m, d := p.From.Date()
	switch {
	case d == 1 && m == 1 && p.To.Equal(Day(y, 12, 31)):
		return Period{Day(y-1, 1, 1), Day(y-1, 12, 31)}
	case d == 1 && p.To.Equal(Day(y, m+1, 0)):
		return Period{Day(y, m-1, 1), Day(y, m, 0)}
	}
	return Period{p.From.AddDate(0, 0, -p.Days()), p.From.AddDate(0, 0, -1)}
}

type Bucket struct {
	Label string
	Period
}

// Buckets splits p for charting: days up to 8 days, weeks up to ~3 months, else months.
func (p Period) Buckets(weekStart time.Weekday) []Bucket {
	var out []Bucket
	for at := p.From; !at.After(p.To); {
		var end time.Time
		var label string
		switch n := p.Days(); {
		case n <= 8:
			end, label = at, at.Format("Mon 2")
		case n <= 92:
			toEnd := (int(weekStart) + 6 - int(at.Weekday()) + 7) % 7
			end, label = at.AddDate(0, 0, toEnd), at.Format("2 Jan")
		default:
			end, label = Day(at.Year(), at.Month()+1, 0), at.Format("Jan")
			if p.Days() > 366 {
				label = at.Format("Jan 06")
			}
		}
		if end.After(p.To) {
			end = p.To
		}
		out = append(out, Bucket{label, Period{at, end}})
		at = end.AddDate(0, 0, 1)
	}
	return out
}

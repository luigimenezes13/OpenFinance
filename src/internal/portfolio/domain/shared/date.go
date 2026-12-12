package shared

import (
	"errors"
	"time"
)

var ErrDateRange = errors.New("período inválido: o fim vem antes do início")

// Date is a calendar day, without time of day nor zone.
type Date struct {
	day time.Time
}

// DateOf returns the calendar day of instant in the zone that instant carries.
func DateOf(instant time.Time) Date {
	return Date{day: time.Date(instant.Year(), instant.Month(), instant.Day(), 0, 0, 0, 0, time.UTC)}
}

// Time returns the start of the day in UTC.
func (d Date) Time() time.Time { return d.day }

func (d Date) Before(other Date) bool { return d.day.Before(other.day) }

func (d Date) After(other Date) bool { return d.day.After(other.day) }

func (d Date) AddDays(days int) Date { return Date{day: d.day.AddDate(0, 0, days)} }

// IsZero tells the zero value, which stands for a day that was not given.
func (d Date) IsZero() bool { return d.day.IsZero() }

func (d Date) Equal(other Date) bool { return d.day.Equal(other.day) }

func (d Date) String() string { return d.day.Format(time.DateOnly) }

// DateRange is the days from From to To, both included.
type DateRange struct {
	from Date
	to   Date
}

func NewDateRange(from, to Date) (DateRange, error) {
	if to.Before(from) {
		return DateRange{}, ErrDateRange
	}
	return DateRange{from: from, to: to}, nil
}

// Until is every day up to and including to, from the first day ever.
func Until(to Date) DateRange {
	return DateRange{to: to}
}

func (r DateRange) From() Date { return r.from }

func (r DateRange) To() Date { return r.to }

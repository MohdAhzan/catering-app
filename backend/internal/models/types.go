package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// Date is a calendar day with no time or timezone, "2006-01-02" on the wire.
type Date struct{ time.Time }

const DateFormat = "2006-01-02"

func NewDate(t time.Time) Date {
	y, m, d := t.Date()
	return Date{time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

func ParseDate(s string) (Date, error) {
	t, err := time.Parse(DateFormat, s)
	if err != nil {
		return Date{}, fmt.Errorf("date must look like 2026-01-31")
	}
	return Date{t}, nil
}

func (d Date) String() string               { return d.Format(DateFormat) }
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }
func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("date must be text like 2026-01-31")
	}
	v, err := ParseDate(s)
	if err == nil {
		*d = v
	}
	return err
}
func (d Date) Value() (driver.Value, error) { return d.String(), nil }
func (d *Date) Scan(v any) error {
	switch x := v.(type) {
	case time.Time:
		*d = NewDate(x)
		return nil
	case string:
		p, err := ParseDate(x)
		*d = p
		return err
	}
	return fmt.Errorf("cannot read %T as a date", v)
}
func (Date) GormDataType() string { return "date" }

// JSON is a raw jsonb column.
type JSON json.RawMessage

func (j JSON) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return j, nil
}
func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return string(j), nil
}
func (j *JSON) Scan(v any) error {
	switch x := v.(type) {
	case nil:
		*j = nil
	case []byte:
		*j = append(JSON{}, x...)
	case string:
		*j = JSON(x)
	default:
		return fmt.Errorf("cannot read %T as json", v)
	}
	return nil
}
func (JSON) GormDataType() string { return "jsonb" }

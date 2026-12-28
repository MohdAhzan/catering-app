package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"cateringapp/internal/finance"
	"cateringapp/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The server works out what each person should be reminded of; their phone keeps
// the coming ones and shows them on time, even without a connection. The phone's
// copy is only as fresh as the last time the app was open, so the wording never
// states an amount or claims something is still so.

const (
	remindDays = 30
	remindMax  = 60 // iPhones keep at most 64 per app
)

type ReminderView struct {
	models.Reminder
	EventName string      `json:"event_name"`
	Date      models.Date `json:"date"` // where the business is
	Time      string      `json:"time"`
}

// Alert is one notification for a phone to show.
type Alert struct {
	Key     string     `json:"key"`
	Kind    string     `json:"kind"`
	At      time.Time  `json:"at"`
	Title   string     `json:"title"`
	Body    string     `json:"body"`
	EventID *uuid.UUID `json:"event_id"`
}

type Reminders struct {
	Settings models.ReminderSettings `json:"settings"`
	Mine     []ReminderView          `json:"mine"`
	Schedule []Alert                 `json:"schedule"`
}

func reminderSettings(tx *gorm.DB, id uuid.UUID) (models.ReminderSettings, error) {
	st := models.ReminderSettings{UserID: id, AtTime: "08:00", DayBefore: true, SameDay: true, Payments: true, Completion: true, Bills: true}
	var saved models.ReminderSettings
	err := tx.First(&saved, "user_id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return st, nil
	}
	return saved, err
}

func (s *App) SaveReminderSettings(ctx context.Context, a *Actor, in models.ReminderSettings) (*models.ReminderSettings, error) {
	if _, err := time.Parse("15:04", in.AtTime); err != nil || len(in.AtTime) != 5 {
		return nil, Invalid("Choose a time like 08:00")
	}
	in.UserID = a.ID()
	return &in, s.db(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&in).Error
}

func (s *App) Reminders(ctx context.Context, a *Actor) (*Reminders, error) {
	db := s.db(ctx)
	today, biz, err := s.today(db)
	if err != nil {
		return nil, err
	}
	loc, err := timeLocation(biz.Timezone)
	if err != nil {
		return nil, err
	}
	out := &Reminders{Mine: []ReminderView{}, Schedule: []Alert{}}
	if out.Settings, err = reminderSettings(db, a.ID()); err != nil {
		return nil, err
	}

	var mine []models.Reminder
	if err := db.Where("user_id = ? AND (done_at IS NULL OR done_at > ?)", a.ID(), s.Now().AddDate(0, 0, -7)).
		Order("done_at IS NOT NULL, remind_at").Limit(200).Find(&mine).Error; err != nil {
		return nil, err
	}
	// Someone taken off an event keeps their own note but no longer sees its name.
	names := map[uuid.UUID]string{}
	var events []models.Event
	if err := visibleEvents(db, a).Where("events.id IN (SELECT event_id FROM reminders WHERE user_id = ?)", a.ID()).Find(&events).Error; err != nil {
		return nil, err
	}
	for _, e := range events {
		names[e.ID] = e.Name
	}
	add := func(x Alert) {
		if x.At.After(s.Now()) && x.At.Before(s.Now().AddDate(0, 0, remindDays)) {
			out.Schedule = append(out.Schedule, x)
		}
	}
	for _, r := range mine {
		v := ReminderView{Reminder: r, Date: models.NewDate(r.RemindAt.In(loc)), Time: r.RemindAt.In(loc).Format("15:04")}
		if r.EventID != nil {
			if v.EventName = names[*r.EventID]; v.EventName == "" {
				v.EventID = nil
			}
		}
		out.Mine = append(out.Mine, v)
		if r.DoneAt == nil {
			body := r.Note
			if body == "" {
				body = v.EventName
			}
			add(Alert{Key: "mine:" + r.ID.String(), Kind: "mine", At: r.RemindAt.In(loc), Title: r.Title, Body: body, EventID: v.EventID})
		}
	}
	if err := s.autoAlerts(db, a, out.Settings, today, loc, add); err != nil {
		return nil, err
	}
	slices.SortStableFunc(out.Schedule, func(x, y Alert) int { return x.At.Compare(y.At) })
	out.Schedule = out.Schedule[:min(len(out.Schedule), remindMax)]
	return out, nil
}

func (s *App) autoAlerts(db *gorm.DB, a *Actor, st models.ReminderSettings, today time.Time, loc *time.Location, add func(Alert)) error {
	clock, err := time.Parse("15:04", st.AtTime)
	if err != nil {
		return err
	}
	on := func(d models.Date, days int) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day()+days, clock.Hour(), clock.Minute(), 0, 0, loc)
	}
	var events []models.Event
	if err := visibleEvents(db, a).Where("status IN ('confirmed','in_progress') AND event_date BETWEEN ? AND ?",
		models.NewDate(today.AddDate(0, 0, -1)), models.NewDate(today.AddDate(0, 0, remindDays+7))).Order("event_date").Find(&events).Error; err != nil {
		return err
	}
	for _, e := range events {
		id := e.ID
		where := strings.Join(slices.DeleteFunc([]string{e.EventTime, e.Location}, func(v string) bool { return strings.TrimSpace(v) == "" }), ", ")
		for _, x := range []struct {
			want  bool
			days  int
			title string
		}{{st.WeekBefore, -7, "In a week: "}, {st.DayBefore, -1, "Tomorrow: "}, {st.SameDay, 0, "Today: "}} {
			if x.want {
				add(Alert{Key: fmt.Sprintf("event%d:%s", x.days, id), Kind: "event", At: on(e.EventDate, x.days), Title: x.title + e.Name, Body: where, EventID: &id})
			}
		}
		if st.Completion && a.Can("events.update") {
			add(Alert{Key: "done:" + id.String(), Kind: "completion", At: on(e.EventDate, 1), Title: "Did " + e.Name + " go well?",
				Body: "If it's finished, add the last expenses and mark it completed so its profit counts.", EventID: &id})
		}
	}
	if st.Payments && a.Can("events.view_financials") {
		var owed []models.Event
		if err := visibleEvents(db, a).Where("status IN ('confirmed','in_progress','completed') AND event_date BETWEEN ? AND ?",
			models.NewDate(today.AddDate(0, 0, -60)), models.NewDate(today)).Find(&owed).Error; err != nil {
			return err
		}
		inputs, err := loadInputs(db, owed)
		if err != nil {
			return err
		}
		for _, e := range owed {
			if !finance.Event(inputs[e.ID]).Outstanding.IsPositive() {
				continue
			}
			id := e.ID
			for _, n := range []int{3, 7, 14, 30, 60} {
				if at := on(e.EventDate, n); at.After(s.Now()) { // only the next one
					add(Alert{Key: "owed:" + id.String(), Kind: "payment", At: at, Title: "Payment to collect: " + e.Name,
						Body: "Check whether the balance has been paid.", EventID: &id})
					break
				}
			}
		}
	}
	if st.Bills && a.Can("business_expenses.view") {
		var bills []models.RecurringExpense
		if err := db.Where("is_active AND next_due <= ?", models.NewDate(today.AddDate(0, 0, remindDays))).Find(&bills).Error; err != nil {
			return err
		}
		for _, b := range bills {
			add(Alert{Key: "bill:" + b.ID.String(), Kind: "bill", At: on(b.NextDue, 0), Title: b.Title + " is due", Body: "A repeating business expense."})
		}
	}
	return nil
}

type ReminderInput struct {
	Title   string      `json:"title" binding:"required,max=120"`
	Note    string      `json:"note" binding:"max=500"`
	Date    models.Date `json:"date"`
	Time    string      `json:"time" binding:"required"`
	EventID *uuid.UUID  `json:"event_id"`
	Done    bool        `json:"done"`
}

// SaveReminder adds (id nil) or changes one of the actor's own reminders.
func (s *App) SaveReminder(ctx context.Context, a *Actor, id *uuid.UUID, in ReminderInput) (*models.Reminder, error) {
	in.Title = strings.TrimSpace(in.Title)
	clock, err := time.Parse("15:04", in.Time)
	switch {
	case in.Title == "":
		return nil, Invalid("Say what to remind you about")
	case in.Date.IsZero():
		return nil, Invalid("Choose a date")
	case err != nil:
		return nil, Invalid("Choose a time like 08:00")
	}
	var r models.Reminder
	err = s.tx(ctx, func(tx *gorm.DB) error {
		_, st, err := s.today(tx)
		if err != nil {
			return err
		}
		loc, err := timeLocation(st.Timezone)
		if err != nil {
			return err
		}
		if id != nil {
			if err := forUpdate(tx).First(&r, "id = ? AND user_id = ?", *id, a.ID()).Error; err != nil {
				return orNotFound(err, "Reminder")
			}
		}
		if in.EventID != nil {
			if _, err := findEvent(tx, a, *in.EventID); err != nil {
				return err
			}
		}
		at := time.Date(in.Date.Year(), in.Date.Month(), in.Date.Day(), clock.Hour(), clock.Minute(), 0, 0, loc)
		if !in.Done && !at.After(s.Now()) && (id == nil || !at.Equal(r.RemindAt)) {
			return Invalid("That time has already passed")
		}
		r.UserID, r.EventID, r.Title, r.Note, r.RemindAt = a.ID(), in.EventID, in.Title, strings.TrimSpace(in.Note), at
		if !in.Done {
			r.DoneAt = nil
		} else if r.DoneAt == nil {
			now := s.Now()
			r.DoneAt = &now
		}
		return tx.Save(&r).Error
	})
	return &r, err
}

func (s *App) DeleteReminder(ctx context.Context, a *Actor, id uuid.UUID) error {
	q := s.db(ctx).Where("id = ? AND user_id = ?", id, a.ID()).Delete(&models.Reminder{})
	if q.Error == nil && q.RowsAffected == 0 {
		return NotFound("Reminder")
	}
	return q.Error
}

// dueReminders puts the actor's own reminders in their notification list once
// their time has come, for anyone who hasn't allowed phone notifications.
func (s *App) dueReminders(db *gorm.DB, a *Actor) error {
	return db.Exec(`INSERT INTO notifications (user_id, type, title, body, event_id, dedupe_key, created_at)
		SELECT user_id, 'reminder', title, note, event_id, 'reminder:' || id || ':' || extract(epoch FROM remind_at)::bigint, remind_at
		FROM reminders WHERE user_id = ? AND done_at IS NULL AND remind_at <= ? ON CONFLICT DO NOTHING`, a.ID(), s.Now()).Error
}

package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"cateringapp/internal/finance"
	"cateringapp/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── Reading the audit log ───────────────────────────────────────────────────

type AuditFilter struct {
	Page
	Search     string `form:"search"`
	UserID     string `form:"user_id"`
	EntityType string `form:"entity_type"`
	EntityID   string `form:"entity_id"`
	Action     string `form:"action"`
	From       string `form:"from"`
	To         string `form:"to"`
}

func (s *App) AuditLogs(ctx context.Context, a *Actor, f AuditFilter) (*List[models.AuditLog], error) {
	if err := a.Require("audit_logs.view"); err != nil {
		return nil, err
	}
	db := s.db(ctx)
	q := db.Model(&models.AuditLog{})
	if f.Search != "" {
		q = q.Where("summary ILIKE ? OR user_name ILIKE ?", like(f.Search), like(f.Search))
	}
	if f.UserID != "" {
		id, err := uuid.Parse(f.UserID)
		if err != nil {
			return nil, Invalid("Bad user")
		}
		q = q.Where("user_id = ?", id)
	}
	for col, v := range map[string]string{"entity_type": f.EntityType, "entity_id": f.EntityID, "action": f.Action} {
		if v != "" {
			q = q.Where(clause.Eq{Column: clause.Column{Name: col}, Value: v})
		}
	}
	if f.From != "" || f.To != "" {
		_, st, err := s.today(db)
		if err != nil {
			return nil, err
		}
		loc, _ := timeLocation(st.Timezone)
		for _, r := range []struct {
			v, cond string
			add     int
		}{{f.From, "created_at >= ?", 0}, {f.To, "created_at < ?", 1}} {
			if r.v == "" {
				continue
			}
			t, err := time.ParseInLocation(models.DateFormat, r.v, loc)
			if err != nil {
				return nil, Invalid("Bad date")
			}
			q = q.Where(r.cond, t.AddDate(0, 0, r.add))
		}
	}
	out := List[models.AuditLog]{Data: []models.AuditLog{}}
	if err := q.Count(&out.Total).Error; err != nil {
		return nil, err
	}
	return &out, f.apply(q.Order("id DESC")).Find(&out.Data).Error
}

// EventActivity is the timeline of one event, trimmed to what the viewer may see.
func (s *App) EventActivity(ctx context.Context, a *Actor, eventID uuid.UUID, p Page) ([]models.AuditLog, error) {
	db := s.db(ctx)
	if _, err := findEvent(db, a, eventID); err != nil {
		return nil, err
	}
	types := []string{"event"}
	for perm, t := range map[string]string{"items.view": "event_item", "expenses.view": "expense", "payments.view": "payment", "invoices.view": "invoice"} {
		if a.Can(perm) {
			types = append(types, t)
		}
	}
	out := []models.AuditLog{}
	if err := p.apply(db.Where("event_id = ? AND entity_type IN ?", eventID, types).Order("id DESC")).Find(&out).Error; err != nil {
		return nil, err
	}
	if !a.Can("events.view_financials") {
		for i := range out { // event snapshots contain the price
			if out[i].EntityType == "event" {
				out[i].Before, out[i].After = nil, nil
			}
		}
	}
	return out, nil
}

// ── Notifications ───────────────────────────────────────────────────────────

func notify(tx *gorm.DB, n models.Notification) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&n).Error
}

// notifyEvent tells the event's managers and administrator, except the actor.
func (s *App) notifyEvent(tx *gorm.DB, a *Actor, e *models.Event, typ, title, body string) error {
	var ids []uuid.UUID
	if err := tx.Raw(`SELECT DISTINCT u.id FROM users u WHERE u.is_active AND u.id <> ? AND (u.id = ? OR u.id IN
		(SELECT user_id FROM event_assignments WHERE event_id = ? AND unassigned_at IS NULL))`, a.ID(), e.AdminID, e.ID).Scan(&ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		if err := notify(tx, models.Notification{UserID: id, Type: typ, Title: title, Body: body, EventID: &e.ID}); err != nil {
			return err
		}
	}
	return nil
}

// holders finds active users who may see all events and also hold perm.
func holders(tx *gorm.DB, perm string) (ids []uuid.UUID, err error) {
	err = tx.Raw(`SELECT u.id FROM users u JOIN roles r ON r.id = u.role_id WHERE u.is_active AND (r.is_owner OR 2 =
		(SELECT count(*) FROM role_permissions rp WHERE rp.role_id = r.id AND rp.permission_key IN (?, 'events.view_all')))`, perm).Scan(&ids).Error
	return
}

// notifyMoney tells people who oversee money, except the actor.
func notifyMoney(tx *gorm.DB, a *Actor, perm string, n models.Notification) error {
	ids, err := holders(tx, perm)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if a != nil && id == a.ID() {
			continue
		}
		m := n
		m.UserID = id
		if err := notify(tx, m); err != nil {
			return err
		}
	}
	return nil
}

type NotificationList struct {
	Data   []models.Notification `json:"data"`
	Unread int64                 `json:"unread"`
}

func (s *App) Notifications(ctx context.Context, a *Actor, p Page) (*NotificationList, error) {
	if err := s.dueReminders(s.db(ctx), a); err != nil {
		return nil, err
	}
	out := NotificationList{Data: []models.Notification{}}
	q := s.db(ctx).Model(&models.Notification{}).Where("user_id = ?", a.ID())
	if err := q.Session(&gorm.Session{}).Where("read_at IS NULL").Count(&out.Unread).Error; err != nil {
		return nil, err
	}
	return &out, p.apply(q.Session(&gorm.Session{}).Order("created_at DESC")).Find(&out.Data).Error
}

// ReadNotifications marks one (or, with nil, all) of the actor's own as read.
func (s *App) ReadNotifications(ctx context.Context, a *Actor, id *uuid.UUID) error {
	q := s.db(ctx).Model(&models.Notification{}).Where("user_id = ? AND read_at IS NULL", a.ID())
	if id != nil {
		q = q.Where("id = ?", *id)
	}
	return q.Update("read_at", s.Now()).Error
}

// ── Background work ─────────────────────────────────────────────────────────

// RunJobs is safe to run as often as you like, on several servers at once.
func (s *App) RunJobs(ctx context.Context) {
	for name, job := range map[string]func(context.Context) error{"recurring expenses": s.GenerateRecurring, "reminders": s.SendReminders} {
		if err := job(ctx); err != nil {
			slog.Error("background job failed", "job", name, "error", err)
		}
	}
	if err := s.db(ctx).Exec(`DELETE FROM refresh_tokens WHERE expires_at < ?`, s.Now().AddDate(0, 0, -7)).Error; err != nil {
		slog.Error("background job failed", "job", "token cleanup", "error", err)
	}
}

func (s *App) SendReminders(ctx context.Context) error {
	return s.tx(ctx, func(tx *gorm.DB) error {
		today, _, err := s.today(tx)
		if err != nil {
			return err
		}
		var soon []models.Event
		if err := tx.Where("status IN ('confirmed','in_progress') AND event_date BETWEEN ? AND ?",
			models.NewDate(today), models.NewDate(today.AddDate(0, 0, 2))).Find(&soon).Error; err != nil {
			return err
		}
		for _, e := range soon {
			var ids []uuid.UUID
			if err := tx.Raw(`SELECT id FROM users WHERE is_active AND (id = ? OR id IN (SELECT user_id FROM event_assignments WHERE event_id = ? AND unassigned_at IS NULL))
				AND NOT EXISTS (SELECT 1 FROM reminder_settings rs WHERE rs.user_id = users.id AND NOT (rs.day_before OR rs.same_day))`,
				e.AdminID, e.ID).Scan(&ids).Error; err != nil {
				return err
			}
			for _, id := range ids {
				key := "upcoming:" + e.ID.String() + ":" + e.EventDate.String()
				if err := notify(tx, models.Notification{UserID: id, Type: "event_upcoming", Title: "Coming up: " + e.Name,
					Body: e.EventDate.Format("Monday 2 January"), EventID: &e.ID, DedupeKey: &key}); err != nil {
					return err
				}
			}
		}
		if err := s.remindBackup(tx); err != nil {
			return err
		}
		// One reminder per finished event that still has a balance after 3 days.
		var done []models.Event
		if err := tx.Where("status = 'completed' AND event_date <= ?", models.NewDate(today.AddDate(0, 0, -3))).Find(&done).Error; err != nil {
			return err
		}
		inputs, err := loadInputs(tx, done)
		if err != nil {
			return err
		}
		for _, e := range done {
			f := finance.Event(inputs[e.ID])
			if !f.Outstanding.IsPositive() {
				continue
			}
			key := "outstanding:" + e.ID.String()
			if err := notifyMoney(tx, nil, "events.view_financials", models.Notification{Type: "payment_outstanding", Title: "Payment outstanding",
				Body: fmt.Sprintf("%s still owes ₹%s", e.Name, f.Outstanding.StringFixed(2)), EventID: &e.ID, DedupeKey: &key}); err != nil {
				return err
			}
		}
		return nil
	})
}

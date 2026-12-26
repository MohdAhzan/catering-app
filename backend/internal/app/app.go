// Package app holds the business rules. HTTP handlers stay thin and call these
// services; every service method takes the authenticated Actor and enforces
// permissions itself, so no route can forget to.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"cateringapp/internal/config"
	"cateringapp/internal/finance"
	"cateringapp/internal/models"
	"cateringapp/internal/storage"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type App struct {
	DB    *gorm.DB
	Cfg   config.Config
	Store storage.Store
	Now   func() time.Time
}

func New(db *gorm.DB, cfg config.Config) *App {
	s := &App{DB: db, Cfg: cfg, Now: time.Now, Store: storage.Disk{Dir: cfg.UploadDir, Safe: !cfg.DiskIsTemporary}}
	if cfg.S3.Endpoint != "" {
		s.Store = storage.NewS3(cfg.S3)
	}
	return s
}

// ── Errors ──────────────────────────────────────────────────────────────────

// Error is a failure that is safe and useful to show to the user.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func Invalid(msg string) error  { return &Error{http.StatusUnprocessableEntity, "invalid", msg} }
func Conflict(msg string) error { return &Error{http.StatusConflict, "conflict", msg} }
func NotFound(what string) error {
	return &Error{http.StatusNotFound, "not_found", what + " not found"}
}
func Unauthorized(msg string) error { return &Error{http.StatusUnauthorized, "unauthorized", msg} }
func forbidden() error {
	return &Error{http.StatusForbidden, "forbidden", "You don't have permission to do this"}
}

func orNotFound(err error, what string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return NotFound(what)
	}
	return err
}

func orDuplicate(err error, msg string) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return Conflict(msg)
	}
	return err
}

// ── Actor ───────────────────────────────────────────────────────────────────

// Actor is who is making the request, always loaded from the database.
type Actor struct {
	User  models.User
	Role  models.Role
	perms map[string]bool
}

func (a *Actor) ID() uuid.UUID { return a.User.ID }
func (a *Actor) Can(perm string) bool {
	return a.perms[perm]
}
func (a *Actor) Require(perms ...string) error {
	for _, p := range perms {
		if !a.Can(p) {
			return forbidden()
		}
	}
	return nil
}
func (a *Actor) Permissions() []string { return a.Role.Permissions }

// ── Audit ───────────────────────────────────────────────────────────────────

type Entry struct {
	Action, Type string
	ID           any
	EventID      *uuid.UUID
	Summary      string
	Before       any
	After        any
	Reason       string
	Meta         any
}

func toJSON(v any) models.JSON {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

// audit writes inside the caller's transaction: if the entry cannot be saved,
// the change it describes is rolled back too. A nil actor means the system.
func audit(tx *gorm.DB, a *Actor, e Entry) error {
	l := models.AuditLog{UserName: "System", UserRole: "System", Action: e.Action, EntityType: e.Type,
		EventID: e.EventID, Summary: e.Summary, Before: toJSON(e.Before), After: toJSON(e.After),
		Reason: e.Reason, Metadata: toJSON(e.Meta)}
	switch id := e.ID.(type) {
	case uuid.UUID:
		l.EntityID = id.String()
	case string:
		l.EntityID = id
	}
	if a != nil {
		id := a.ID()
		l.UserID, l.UserName, l.UserRole = &id, a.User.Name, a.Role.Name
	}
	return tx.Omit("CreatedAt").Create(&l).Error
}

// ── Small helpers ───────────────────────────────────────────────────────────

func (s *App) db(ctx context.Context) *gorm.DB { return s.DB.WithContext(ctx) }

func (s *App) tx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return s.db(ctx).Transaction(fn)
}

func forUpdate(tx *gorm.DB) *gorm.DB { return tx.Clauses(clause.Locking{Strength: "UPDATE"}) }

var maxMoney = decimal.New(1, 11)

// money checks an amount fits the column exactly, so nothing is rounded silently.
func money(label string, v decimal.Decimal, allowZero bool) error {
	switch {
	case v.IsNegative():
		return Invalid(label + " cannot be negative")
	case v.IsZero() && !allowZero:
		return Invalid(label + " must be more than zero")
	case !v.Equal(v.Round(2)):
		return Invalid(label + " can have at most 2 decimal places")
	case v.GreaterThanOrEqual(maxMoney):
		return Invalid(label + " is too large")
	}
	return nil
}

func quantity(v decimal.Decimal) error {
	if !v.IsPositive() || !v.Equal(v.Round(3)) || v.GreaterThanOrEqual(decimal.New(1, 8)) {
		return Invalid("Quantity must be more than zero, with at most 3 decimal places")
	}
	return nil
}

func oneOf(label, v string, allowed ...string) error {
	for _, a := range allowed {
		if v == a {
			return nil
		}
	}
	return Invalid(label + " must be one of: " + strings.Join(allowed, ", "))
}

var paymentMethods = []string{"cash", "upi", "bank_transfer", "card", "cheque", "other"}

func like(q string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(q)) + "%"
}

type Page struct {
	Page  int `form:"page"`
	Limit int `form:"limit"`
}

func (p Page) apply(q *gorm.DB) *gorm.DB {
	limit, page := p.size(), max(p.Page, 1)
	return q.Limit(limit).Offset((page - 1) * limit)
}
func (p Page) size() int {
	if p.Limit < 1 || p.Limit > 200 {
		return 50
	}
	return p.Limit
}

type List[T any] struct {
	Data  []T   `json:"data"`
	Total int64 `json:"total"`
}

// today is the current date where the business is, not where the server is.
func (s *App) today(tx *gorm.DB) (time.Time, models.BusinessSettings, error) {
	var st models.BusinessSettings
	if err := tx.First(&st, 1).Error; err != nil {
		return time.Time{}, st, err
	}
	loc, err := time.LoadLocation(st.Timezone)
	if err != nil {
		return time.Time{}, st, err
	}
	return finance.Today(s.Now(), loc), st, nil
}

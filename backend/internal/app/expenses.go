package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"cateringapp/internal/models"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ExpenseInput struct {
	EventID       *uuid.UUID       `json:"event_id"` // create only; omit for a business-wide expense
	CategoryID    uuid.UUID        `json:"category_id" binding:"required"`
	Title         string           `json:"title" binding:"max=160"`
	Description   string           `json:"description" binding:"max=2000"`
	Amount        decimal.Decimal  `json:"amount"`
	Quantity      *decimal.Decimal `json:"quantity"`
	ExpenseDate   models.Date      `json:"expense_date"`
	PaidDate      *models.Date     `json:"paid_date"` // null = not paid yet
	PaymentMethod string           `json:"payment_method"`
	PaidBy        string           `json:"paid_by" binding:"max=120"`
	Notes         string           `json:"notes" binding:"max=2000"`
	Reason        string           `json:"reason" binding:"max=500"`
	ClientKey     *uuid.UUID       `json:"client_key"`
}

type ExpenseFilter struct {
	Page
	EventID    string `form:"event_id"`
	Scope      string `form:"scope"` // business = overheads only
	CategoryID string `form:"category_id"`
	Unpaid     bool   `form:"unpaid"`
	Search     string `form:"search"`
	From       string `form:"from"`
	To         string `form:"to"`
}

type ExpenseList struct {
	List[models.Expense]
	Sum decimal.Decimal `json:"sum"` // of every match, not just this page
}

// visibleExpenses limits by scope: event expenses follow event visibility,
// business-wide ones need their own permission.
func visibleExpenses(tx *gorm.DB, a *Actor) *gorm.DB {
	cond := tx.Session(&gorm.Session{NewDB: true}).Where("false")
	if a.Can("expenses.view") {
		cond = cond.Or("expenses.event_id IN (?)", visibleEvents(tx.Session(&gorm.Session{NewDB: true}), a).Select("events.id"))
	}
	if a.Can("business_expenses.view") {
		cond = cond.Or("expenses.event_id IS NULL")
	}
	return tx.Model(&models.Expense{}).Where(cond)
}

func (s *App) Expenses(ctx context.Context, a *Actor, f ExpenseFilter) (*ExpenseList, error) {
	db := s.db(ctx)
	q := visibleExpenses(db, a)
	if f.EventID != "" {
		id, err := uuid.Parse(f.EventID)
		if err != nil {
			return nil, Invalid("Bad event")
		}
		q = q.Where("event_id = ?", id)
	}
	if f.Scope == "business" {
		q = q.Where("event_id IS NULL")
	}
	if f.CategoryID != "" {
		id, err := uuid.Parse(f.CategoryID)
		if err != nil {
			return nil, Invalid("Bad category")
		}
		q = q.Where("category_id = ?", id)
	}
	if f.Unpaid {
		q = q.Where("paid_date IS NULL")
	}
	if f.Search != "" {
		q = q.Where("title ILIKE ? OR description ILIKE ?", like(f.Search), like(f.Search))
	}
	for _, r := range []struct{ v, cond string }{{f.From, "expense_date >= ?"}, {f.To, "expense_date <= ?"}} {
		if r.v != "" {
			d, err := models.ParseDate(r.v)
			if err != nil {
				return nil, Invalid(err.Error())
			}
			q = q.Where(r.cond, d)
		}
	}
	out := ExpenseList{List: List[models.Expense]{Data: []models.Expense{}}}
	if err := q.Session(&gorm.Session{}).Select("count(*) AS total, coalesce(sum(amount),0) AS sum").Row().Scan(&out.Total, &out.Sum); err != nil {
		return nil, err
	}
	if err := f.apply(q.Session(&gorm.Session{}).Order("expense_date DESC, created_at DESC")).Preload("Category").Preload("Recorder").Find(&out.Data).Error; err != nil {
		return nil, err
	}
	return &out, fillExpenses(db, out.Data)
}

func (s *App) Expense(ctx context.Context, a *Actor, id uuid.UUID) (*models.Expense, error) {
	db := s.db(ctx)
	rows := make([]models.Expense, 1)
	if err := visibleExpenses(db, a).Preload("Category").Preload("Recorder").First(&rows[0], "expenses.id = ?", id).Error; err != nil {
		return nil, orNotFound(err, "Expense")
	}
	return &rows[0], fillExpenses(db, rows)
}

func fillExpenses(db *gorm.DB, rows []models.Expense) error {
	ids := make([]uuid.UUID, len(rows))
	at := map[uuid.UUID]int{}
	for i := range rows {
		ids[i], at[rows[i].ID] = rows[i].ID, i
		rows[i].Attachments = []models.Attachment{}
		if rows[i].Recorder != nil {
			rows[i].RecordedName = rows[i].Recorder.Name
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var files []models.Attachment
	if err := db.Where("entity_type = 'expense' AND entity_id IN ?", ids).Order("created_at").Find(&files).Error; err != nil {
		return err
	}
	for _, f := range files {
		i := at[f.EntityID]
		rows[i].Attachments = append(rows[i].Attachments, f)
	}
	return nil
}

func (s *App) applyExpense(tx *gorm.DB, x *models.Expense, in ExpenseInput) error {
	if err := money("Amount", in.Amount, false); err != nil {
		return err
	}
	if in.Quantity != nil {
		if err := quantity(*in.Quantity); err != nil {
			return err
		}
	}
	if in.PaymentMethod == "" {
		in.PaymentMethod = "cash"
	}
	if err := oneOf("Payment method", in.PaymentMethod, paymentMethods...); err != nil {
		return err
	}
	var c models.ExpenseCategory
	if err := tx.First(&c, "id = ?", in.CategoryID).Error; err != nil {
		return orNotFound(err, "Category")
	}
	today, _, err := s.today(tx)
	if err != nil {
		return err
	}
	if in.ExpenseDate.IsZero() {
		in.ExpenseDate = models.NewDate(today)
	}
	if in.PaidDate != nil && in.PaidDate.After(today) {
		return Invalid("Paid date can't be in the future. Leave it unpaid instead.")
	}
	x.Title = strings.TrimSpace(in.Title)
	if x.Title == "" {
		x.Title = c.Name // quickest entry: just an amount and a category
	}
	x.CategoryID, x.Category, x.Description, x.Amount, x.Quantity = in.CategoryID, &c, strings.TrimSpace(in.Description), in.Amount, in.Quantity
	x.ExpenseDate, x.PaidDate, x.PaymentMethod = in.ExpenseDate, in.PaidDate, in.PaymentMethod
	x.PaidBy, x.Notes = strings.TrimSpace(in.PaidBy), strings.TrimSpace(in.Notes)
	return nil
}

func (s *App) CreateExpense(ctx context.Context, a *Actor, in ExpenseInput) (*models.Expense, error) {
	perm := "expenses.create"
	if in.EventID == nil {
		perm = "business_expenses.manage"
	}
	if err := a.Require(perm); err != nil {
		return nil, err
	}
	x := models.Expense{EventID: in.EventID, ClientKey: in.ClientKey, RecordedBy: a.ID(), RecordedName: a.User.Name, Attachments: []models.Attachment{}}
	err := s.tx(ctx, func(tx *gorm.DB) error {
		if in.EventID != nil {
			if _, err := lockEvent(tx, a, *in.EventID); err != nil {
				return err
			}
		}
		if err := s.applyExpense(tx, &x, in); err != nil {
			return err
		}
		if err := tx.Omit(clause.Associations).Create(&x).Error; err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: "create", Type: "expense", ID: x.ID, EventID: x.EventID,
			Summary: "Added expense " + x.Title + " ₹" + x.Amount.StringFixed(2), After: x})
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) && in.ClientKey != nil {
		// The same tap arrived twice: hand back what the first one saved.
		var prev models.Expense
		if err := s.db(ctx).First(&prev, "client_key = ? AND recorded_by = ?", *in.ClientKey, a.ID()).Error; err != nil {
			return nil, Conflict("This expense was already saved")
		}
		return s.Expense(ctx, a, prev.ID)
	}
	return &x, err
}

// expenseForChange checks both the permission and, for people limited to their
// own events, that they recorded the expense themselves.
func expenseForChange(tx *gorm.DB, a *Actor, id uuid.UUID, eventPerm string) (*models.Expense, error) {
	var x models.Expense
	if err := visibleExpenses(tx, a).Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "expenses"}}).
		First(&x, "expenses.id = ?", id).Error; err != nil {
		return nil, orNotFound(err, "Expense")
	}
	if x.EventID == nil {
		return &x, a.Require("business_expenses.manage")
	}
	if err := a.Require(eventPerm); err != nil {
		return nil, err
	}
	if !a.Can("events.view_all") && x.RecordedBy != a.ID() {
		return nil, &Error{403, "forbidden", "You can only change expenses you recorded"}
	}
	return &x, nil
}

func (s *App) UpdateExpense(ctx context.Context, a *Actor, id uuid.UUID, in ExpenseInput) (*models.Expense, error) {
	err := s.tx(ctx, func(tx *gorm.DB) error {
		x, err := expenseForChange(tx, a, id, "expenses.update")
		if err != nil {
			return err
		}
		before := *x
		if err := s.applyExpense(tx, x, in); err != nil {
			return err
		}
		if err := tx.Omit(clause.Associations).Save(x).Error; err != nil {
			return err
		}
		if x.EventID != nil && !before.Amount.Equal(x.Amount) {
			var e models.Event
			if err := tx.First(&e, "id = ?", *x.EventID).Error; err != nil {
				return err
			}
			if err := s.notifyEvent(tx, a, &e, "expense_changed", "Expense changed", x.Title+" on "+e.Name+" is now ₹"+x.Amount.StringFixed(2)); err != nil {
				return err
			}
		}
		return audit(tx, a, Entry{Action: "update", Type: "expense", ID: x.ID, EventID: x.EventID, Summary: "Edited expense " + x.Title,
			Before: before, After: x, Reason: in.Reason})
	})
	if err != nil {
		return nil, err
	}
	return s.Expense(ctx, a, id)
}

func (s *App) DeleteExpense(ctx context.Context, a *Actor, id uuid.UUID, reason string) error {
	return s.tx(ctx, func(tx *gorm.DB) error {
		x, err := expenseForChange(tx, a, id, "expenses.delete")
		if err != nil {
			return err
		}
		if err := tx.Delete(x).Error; err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: "delete", Type: "expense", ID: x.ID, EventID: x.EventID,
			Summary: "Deleted expense " + x.Title + " ₹" + x.Amount.StringFixed(2), Before: x, Reason: reason})
	})
}

// ── Recurring overheads ─────────────────────────────────────────────────────

type RecurringInput struct {
	CategoryID uuid.UUID       `json:"category_id" binding:"required"`
	Title      string          `json:"title" binding:"required,max=160"`
	Amount     decimal.Decimal `json:"amount"`
	Frequency  string          `json:"frequency" binding:"required"`
	StartDate  models.Date     `json:"start_date"` // create only
	IsActive   *bool           `json:"is_active"`
	Notes      string          `json:"notes" binding:"max=2000"`
}

func (s *App) Recurring(ctx context.Context, a *Actor) ([]models.RecurringExpense, error) {
	if err := a.Require("business_expenses.view"); err != nil {
		return nil, err
	}
	out := []models.RecurringExpense{}
	return out, s.db(ctx).Preload("Category").Order("is_active DESC, next_due, title").Find(&out).Error
}

func (s *App) SaveRecurring(ctx context.Context, a *Actor, id *uuid.UUID, in RecurringInput) (*models.RecurringExpense, error) {
	if err := a.Require("business_expenses.manage"); err != nil {
		return nil, err
	}
	if err := money("Amount", in.Amount, false); err != nil {
		return nil, err
	}
	if err := oneOf("Repeats", in.Frequency, "weekly", "monthly", "yearly"); err != nil {
		return nil, err
	}
	var r models.RecurringExpense
	err := s.tx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&models.ExpenseCategory{}, "id = ?", in.CategoryID).Error; err != nil {
			return orNotFound(err, "Category")
		}
		today, _, err := s.today(tx)
		if err != nil {
			return err
		}
		action, before := "create", any(nil)
		if id != nil {
			if err := forUpdate(tx).First(&r, "id = ?", *id).Error; err != nil {
				return orNotFound(err, "Recurring expense")
			}
			action, before = "update", r
			resumed := in.IsActive != nil && *in.IsActive && !r.IsActive
			if in.Frequency != r.Frequency {
				r.StartDate, r.Occurrences = r.NextDue, 0 // restart the pattern from the next due date
			}
			r.Frequency = in.Frequency
			for resumed && r.NextDue.Before(today) { // skip what fell due while paused
				r.Occurrences++
				r.NextDue = models.NewDate(due(r))
			}
		} else {
			if in.StartDate.IsZero() {
				in.StartDate = models.NewDate(today)
			}
			if in.StartDate.Before(today.AddDate(-1, 0, 0)) {
				return Invalid("Start date can be at most a year ago")
			}
			r.StartDate, r.NextDue, r.Frequency, r.IsActive, r.CreatedBy = in.StartDate, in.StartDate, in.Frequency, true, a.ID()
		}
		r.CategoryID, r.Title, r.Amount, r.Notes = in.CategoryID, strings.TrimSpace(in.Title), in.Amount, strings.TrimSpace(in.Notes)
		if in.IsActive != nil {
			r.IsActive = *in.IsActive
		}
		if err := tx.Omit(clause.Associations).Save(&r).Error; err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: action, Type: "recurring_expense", ID: r.ID, Summary: "Saved recurring expense " + r.Title, Before: before, After: r})
	})
	if err == nil {
		err = s.GenerateRecurring(ctx)
	}
	return &r, err
}

// due is occurrence number r.Occurrences, counted from the start date so that a
// rent due on the 31st falls on the last day of short months and then returns to 31.
func due(r models.RecurringExpense) time.Time {
	y, m, d := r.StartDate.Date()
	n := r.Occurrences
	switch r.Frequency {
	case "weekly":
		return r.StartDate.AddDate(0, 0, 7*n)
	case "yearly":
		n *= 12
	}
	last := time.Date(y, m+time.Month(n)+1, 0, 0, 0, 0, 0, time.UTC)
	return time.Date(last.Year(), last.Month(), min(d, last.Day()), 0, 0, 0, 0, time.UTC)
}

// GenerateRecurring creates every overhead that has fallen due, as unpaid, once.
func (s *App) GenerateRecurring(ctx context.Context) error {
	return s.tx(ctx, func(tx *gorm.DB) error {
		today, _, err := s.today(tx)
		if err != nil {
			return err
		}
		var rows []models.RecurringExpense
		if err := forUpdate(tx).Where("is_active AND next_due <= ?", models.NewDate(today)).Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			for !r.NextDue.After(today) {
				x := models.Expense{CategoryID: r.CategoryID, Title: r.Title, Amount: r.Amount, ExpenseDate: r.NextDue, PaymentMethod: "cash",
					Notes: r.Notes, RecurringID: &r.ID, RecordedBy: r.CreatedBy}
				res := tx.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(&x)
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected > 0 {
					if err := audit(tx, nil, Entry{Action: "create", Type: "expense", ID: x.ID, Summary: "Recurring expense due: " + x.Title + " ₹" + x.Amount.StringFixed(2), After: x}); err != nil {
						return err
					}
				}
				r.Occurrences++
				r.NextDue = models.NewDate(due(r))
			}
			if err := tx.Model(&models.RecurringExpense{}).Where("id = ?", r.ID).
				Updates(map[string]any{"occurrences": r.Occurrences, "next_due": r.NextDue}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

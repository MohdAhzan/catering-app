package app

import (
	"context"
	"errors"
	"strings"

	"cateringapp/internal/models"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type PaymentView struct {
	models.Payment
	ReceivedByName string     `json:"received_by_name"`
	EventName      string     `json:"event_name"`
	ReversedByID   *uuid.UUID `json:"reversed_by_id"` // set when this entry was corrected
}

func paymentViews(db *gorm.DB, where string, args ...any) ([]PaymentView, error) {
	out := []PaymentView{}
	err := db.Raw(`SELECT p.*, u.name AS received_by_name, e.name AS event_name, r.id AS reversed_by_id
		FROM payments p JOIN users u ON u.id = p.received_by JOIN events e ON e.id = p.event_id
		LEFT JOIN payments r ON r.reverses_id = p.id WHERE `+where+` ORDER BY p.payment_date DESC, p.created_at DESC`, args...).Scan(&out).Error
	return out, err
}

func (s *App) Payments(ctx context.Context, a *Actor, eventID uuid.UUID) ([]PaymentView, error) {
	if err := a.Require("payments.view"); err != nil {
		return nil, err
	}
	db := s.db(ctx)
	if _, err := findEvent(db, a, eventID); err != nil {
		return nil, err
	}
	return paymentViews(db, "p.event_id = ?", eventID)
}

type PaymentInput struct {
	Kind        string          `json:"kind"` // advance | payment | refund
	Amount      decimal.Decimal `json:"amount"`
	PaymentDate models.Date     `json:"payment_date"`
	Method      string          `json:"method"`
	Reference   string          `json:"reference" binding:"max=120"`
	Notes       string          `json:"notes" binding:"max=1000"`
	ClientKey   *uuid.UUID      `json:"client_key"`
}

func (s *App) newPayment(tx *gorm.DB, a *Actor, eventID uuid.UUID, in PaymentInput) (*models.Payment, error) {
	if err := money("Amount", in.Amount, false); err != nil {
		return nil, err
	}
	if err := oneOf("Type", in.Kind, "advance", "payment", "refund"); err != nil {
		return nil, err
	}
	if in.Method == "" {
		in.Method = "cash"
	}
	if err := oneOf("Payment method", in.Method, paymentMethods...); err != nil {
		return nil, err
	}
	today, _, err := s.today(tx)
	if err != nil {
		return nil, err
	}
	if in.PaymentDate.IsZero() {
		in.PaymentDate = models.NewDate(today)
	}
	if in.PaymentDate.After(today) {
		return nil, Invalid("Payment date can't be in the future")
	}
	p := models.Payment{EventID: eventID, Kind: in.Kind, Amount: in.Amount, Signed: in.Amount, PaymentDate: in.PaymentDate, Method: in.Method,
		Reference: strings.TrimSpace(in.Reference), Notes: strings.TrimSpace(in.Notes), ClientKey: in.ClientKey, ReceivedBy: a.ID()}
	if in.Kind == "refund" {
		p.Signed = in.Amount.Neg()
	}
	return &p, tx.Create(&p).Error
}

// collected must never fall below zero: you can't give back more than came in.
func checkCollected(tx *gorm.DB, eventID uuid.UUID) error {
	var total decimal.Decimal
	if err := tx.Raw(`SELECT coalesce(sum(signed), 0) FROM payments WHERE event_id = ?`, eventID).Row().Scan(&total); err != nil {
		return err
	}
	if total.IsNegative() {
		return Invalid("That is more than the customer has paid")
	}
	return nil
}

func (s *App) RecordPayment(ctx context.Context, a *Actor, eventID uuid.UUID, in PaymentInput) (*models.Payment, error) {
	perm := "payments.create"
	if in.Kind == "refund" {
		perm = "payments.update"
	}
	if err := a.Require(perm); err != nil {
		return nil, err
	}
	var p *models.Payment
	err := s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, eventID)
		if err != nil {
			return err
		}
		if p, err = s.newPayment(tx, a, eventID, in); err != nil {
			return err
		}
		if err := checkCollected(tx, eventID); err != nil {
			return err
		}
		label := map[string]string{"advance": "Advance received", "payment": "Payment received", "refund": "Refund given"}[p.Kind]
		if err := audit(tx, a, Entry{Action: "create", Type: "payment", ID: p.ID, EventID: &eventID,
			Summary: label + " ₹" + p.Amount.StringFixed(2), After: p}); err != nil {
			return err
		}
		return notifyMoney(tx, a, "payments.view", models.Notification{Type: "payment", Title: label,
			Body: "₹" + p.Amount.StringFixed(2) + " for " + e.Name, EventID: &eventID})
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) && in.ClientKey != nil {
		var prev models.Payment
		if err := s.db(ctx).First(&prev, "client_key = ? AND event_id = ? AND received_by = ?", *in.ClientKey, eventID, a.ID()).Error; err != nil {
			return nil, Conflict("This payment was already saved")
		}
		return &prev, nil
	}
	return p, err
}

type CorrectionInput struct {
	Reason      string        `json:"reason" binding:"required,max=500"`
	Replacement *PaymentInput `json:"replacement"` // omit to simply cancel the entry
}

// CorrectPayment never edits the ledger. It adds an entry cancelling the wrong
// one, dated the same day so cash reports for that day come out right, and then
// optionally the correct entry.
func (s *App) CorrectPayment(ctx context.Context, a *Actor, eventID, paymentID uuid.UUID, in CorrectionInput) ([]PaymentView, error) {
	if err := a.Require("payments.update"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Reason) == "" {
		return nil, Invalid("Give a reason for the correction")
	}
	err := s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, eventID)
		if err != nil {
			return err
		}
		var old models.Payment
		if err := tx.First(&old, "id = ? AND event_id = ?", paymentID, eventID).Error; err != nil {
			return orNotFound(err, "Payment")
		}
		if old.Kind == "reversal" {
			return Invalid("A correction can't itself be corrected. Record a new payment instead.")
		}
		rev := models.Payment{EventID: eventID, Kind: "reversal", Amount: old.Amount, Signed: old.Signed.Neg(), PaymentDate: old.PaymentDate,
			Method: old.Method, Reference: old.Reference, Notes: in.Reason, ReversesID: &old.ID, ReceivedBy: a.ID()}
		if err := tx.Create(&rev).Error; err != nil {
			return orDuplicate(err, "This payment has already been corrected")
		}
		var after any = map[string]any{"cancelled": true}
		summary := "Cancelled payment entry ₹" + old.Amount.StringFixed(2)
		if in.Replacement != nil {
			p, err := s.newPayment(tx, a, eventID, *in.Replacement)
			if err != nil {
				return err
			}
			after = p
			summary = "Corrected payment ₹" + old.Amount.StringFixed(2) + " → ₹" + p.Amount.StringFixed(2)
		}
		if err := checkCollected(tx, eventID); err != nil {
			return err
		}
		if err := audit(tx, a, Entry{Action: "correct", Type: "payment", ID: old.ID, EventID: &eventID, Summary: summary, Before: old, After: after, Reason: in.Reason}); err != nil {
			return err
		}
		return notifyMoney(tx, a, "payments.view", models.Notification{Type: "payment", Title: "Payment corrected", Body: summary + " on " + e.Name, EventID: &eventID})
	})
	if err != nil {
		return nil, err
	}
	return paymentViews(s.db(ctx), "p.event_id = ?", eventID)
}

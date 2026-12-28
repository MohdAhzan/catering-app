package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cateringapp/internal/finance"
	"cateringapp/internal/models"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func committed(status string) bool { return finance.Committed(status) }

type Person struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// EventView is what the API returns. Every money field lives in Financials (and
// the *_amount inputs), which are left out for people who may not see them.
type EventView struct {
	ID              uuid.UUID             `json:"id"`
	Name            string                `json:"name"`
	CustomerID      uuid.UUID             `json:"customer_id"`
	CustomerName    string                `json:"customer_name"`
	CustomerPhone   string                `json:"customer_phone"`
	CustomerEmail   string                `json:"customer_email"`
	EventDate       models.Date           `json:"event_date"`
	EventTime       string                `json:"event_time"`
	Location        string                `json:"location"`
	EventType       string                `json:"event_type"`
	Guests          int                   `json:"guests"`
	Description     string                `json:"description"`
	Notes           string                `json:"notes"`
	Status          string                `json:"status"`
	Version         int                   `json:"version"`
	Admin           *Person               `json:"admin"`
	Managers        []Person              `json:"managers"`
	AgreedAmount    *decimal.Decimal      `json:"agreed_amount,omitempty"`
	CancellationFee *decimal.Decimal      `json:"cancellation_fee,omitempty"`
	GST             *EventGST             `json:"gst,omitempty"`
	Financials      *finance.EventSummary `json:"financials,omitempty"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

// visibleEvents is the single gate for event isolation: every query for events,
// or anything hanging off an event, starts here.
func visibleEvents(tx *gorm.DB, a *Actor) *gorm.DB {
	q := tx.Model(&models.Event{})
	switch {
	case a.Can("events.view_all"):
		return q
	case a.Can("events.view_assigned"):
		return q.Where("events.id IN (SELECT event_id FROM event_assignments WHERE user_id = ? AND unassigned_at IS NULL)", a.ID())
	}
	return q.Where("false")
}

func findEvent(tx *gorm.DB, a *Actor, id uuid.UUID) (*models.Event, error) {
	var e models.Event
	return &e, orNotFound(visibleEvents(tx, a).First(&e, "events.id = ?", id).Error, "Event")
}

// lockEvent also takes the row lock that serialises all money changes on an event.
func lockEvent(tx *gorm.DB, a *Actor, id uuid.UUID) (*models.Event, error) {
	return findEvent(forUpdate(tx), a, id)
}

// loadInputs gathers the raw figures for many events in four queries.
func loadInputs(tx *gorm.DB, events []models.Event) (map[uuid.UUID]finance.EventInput, error) {
	out := make(map[uuid.UUID]finance.EventInput, len(events))
	if len(events) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(events))
	for i, e := range events {
		ids[i] = e.ID
		in := finance.EventInput{Status: e.Status, Agreed: e.AgreedAmount, Discount: e.Discount,
			Additional: e.AdditionalCharges, CancellationFee: e.CancellationFee}
		if e.GSTRate != nil {
			in.GST = &finance.GST{Rate: *e.GSTRate, Inclusive: e.GSTInclusive, Interstate: e.GSTInterstate}
		}
		out[e.ID] = in
	}
	type sum struct {
		EventID uuid.UUID
		Total   decimal.Decimal
		Extra   decimal.Decimal
	}
	for _, q := range []struct {
		sql string
		set func(*finance.EventInput, sum)
	}{
		{`SELECT event_id, sum(total) AS total, 0 AS extra FROM event_items WHERE event_id IN ? GROUP BY 1`,
			func(in *finance.EventInput, s sum) { in.ItemsTotal = s.Total }},
		{`SELECT event_id, sum(amount) AS total, 0 AS extra FROM expenses WHERE deleted_at IS NULL AND event_id IN ? GROUP BY 1`,
			func(in *finance.EventInput, s sum) { in.Expenses = s.Total }},
		// extra = refunds still standing (a corrected refund cancels itself out)
		{`SELECT p.event_id, sum(p.signed) AS total,
			-coalesce(sum(p.signed) FILTER (WHERE p.kind = 'refund' OR o.kind = 'refund'), 0) AS extra
		  FROM payments p LEFT JOIN payments o ON o.id = p.reverses_id WHERE p.event_id IN ? GROUP BY 1`,
			func(in *finance.EventInput, s sum) { in.Collected, in.Refunded = s.Total, s.Extra }},
	} {
		var rows []sum
		if err := tx.Raw(q.sql, ids).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			in := out[r.EventID]
			q.set(&in, r)
			out[r.EventID] = in
		}
	}
	return out, nil
}

func summaryOf(tx *gorm.DB, e *models.Event) (finance.EventSummary, error) {
	in, err := loadInputs(tx, []models.Event{*e})
	return finance.Event(in[e.ID]), err
}

// checkPrice rejects a change that would leave the customer owing less than zero.
func checkPrice(tx *gorm.DB, e *models.Event) error {
	s, err := summaryOf(tx, e)
	if err == nil && s.NetRevenue.IsNegative() {
		return Invalid("The discount is larger than the event price")
	}
	return err
}

// views expects Customer to be preloaded.
func (s *App) views(tx *gorm.DB, a *Actor, events []models.Event) ([]EventView, error) {
	out := make([]EventView, len(events))
	if len(events) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(events))
	for i := range events {
		ids[i] = events[i].ID
	}
	var mgr []struct {
		EventID, ID uuid.UUID
		Name        string
	}
	if err := tx.Raw(`SELECT ea.event_id, u.id, u.name FROM event_assignments ea JOIN users u ON u.id = ea.user_id
		WHERE ea.unassigned_at IS NULL AND ea.event_id IN ? ORDER BY ea.assigned_at`, ids).Scan(&mgr).Error; err != nil {
		return nil, err
	}
	managers := map[uuid.UUID][]Person{}
	for _, m := range mgr {
		managers[m.EventID] = append(managers[m.EventID], Person{m.ID, m.Name})
	}
	var admins []Person
	if err := tx.Raw(`SELECT DISTINCT u.id, u.name FROM events e JOIN users u ON u.id = e.admin_id WHERE e.id IN ?`, ids).Scan(&admins).Error; err != nil {
		return nil, err
	}
	money := a.Can("events.view_financials")
	var inputs map[uuid.UUID]finance.EventInput
	if money {
		var err error
		if inputs, err = loadInputs(tx, events); err != nil {
			return nil, err
		}
	}
	for i, e := range events {
		v := EventView{ID: e.ID, Name: e.Name, CustomerID: e.CustomerID, EventDate: e.EventDate, EventTime: e.EventTime,
			Location: e.Location, EventType: e.EventType, Guests: e.Guests, Description: e.Description, Notes: e.Notes,
			Status: e.Status, Version: e.Version, Managers: managers[e.ID], CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt}
		if v.Managers == nil {
			v.Managers = []Person{}
		}
		if e.Customer != nil {
			v.CustomerName, v.CustomerPhone, v.CustomerEmail = e.Customer.Name, e.Customer.Phone, e.Customer.Email
		}
		for _, p := range admins {
			if e.AdminID != nil && *e.AdminID == p.ID {
				v.Admin = &Person{p.ID, p.Name}
			}
		}
		if money {
			f := finance.Event(inputs[e.ID])
			fee := e.CancellationFee
			v.Financials, v.AgreedAmount, v.CancellationFee = &f, e.AgreedAmount, &fee
			v.GST = &EventGST{Inclusive: e.GSTInclusive, State: e.GSTState}
			if e.GSTRate != nil {
				v.GST.Enabled, v.GST.Rate = true, *e.GSTRate
			}
		}
		out[i] = v
	}
	return out, nil
}

func (s *App) view(tx *gorm.DB, a *Actor, id uuid.UUID) (*EventView, error) {
	var e models.Event
	if err := visibleEvents(tx, a).Preload("Customer").First(&e, "events.id = ?", id).Error; err != nil {
		return nil, orNotFound(err, "Event")
	}
	v, err := s.views(tx, a, []models.Event{e})
	if err != nil {
		return nil, err
	}
	return &v[0], nil
}

type EventFilter struct {
	Page
	Search string `form:"search"`
	Status string `form:"status"` // comma separated
	When   string `form:"when"`   // upcoming | past
	From   string `form:"from"`
	To     string `form:"to"`
	Sort   string `form:"sort"` // date | -date | name | -created
}

func (s *App) Events(ctx context.Context, a *Actor, f EventFilter) (*List[EventView], error) {
	db := s.db(ctx)
	today, _, err := s.today(db)
	if err != nil {
		return nil, err
	}
	q := visibleEvents(db, a)
	if f.Search != "" {
		l := like(f.Search)
		q = q.Where("events.name ILIKE ? OR location ILIKE ? OR customer_id IN (SELECT id FROM customers WHERE name ILIKE ? OR phone LIKE ?)", l, l, l, l)
	}
	if f.Status != "" {
		q = q.Where("status IN ?", strings.Split(f.Status, ","))
	}
	switch f.When {
	case "upcoming":
		q = q.Where("event_date >= ?", models.NewDate(today))
	case "past":
		q = q.Where("event_date < ?", models.NewDate(today))
	}
	for _, r := range []struct{ v, cond string }{{f.From, "event_date >= ?"}, {f.To, "event_date <= ?"}} {
		if r.v != "" {
			d, err := models.ParseDate(r.v)
			if err != nil {
				return nil, Invalid(err.Error())
			}
			q = q.Where(r.cond, d)
		}
	}
	order, ok := map[string]string{"date": "event_date, id", "": "event_date DESC, id", "-date": "event_date DESC, id",
		"name": "lower(events.name), id", "-created": "created_at DESC"}[f.Sort]
	if !ok {
		return nil, Invalid("Unknown sort")
	}
	out := List[EventView]{}
	if err := q.Count(&out.Total).Error; err != nil {
		return nil, err
	}
	var rows []models.Event
	if err := f.apply(q.Order(order)).Preload("Customer").Find(&rows).Error; err != nil {
		return nil, err
	}
	out.Data, err = s.views(db, a, rows)
	return &out, err
}

func (s *App) Event(ctx context.Context, a *Actor, id uuid.UUID) (*EventView, error) {
	return s.view(s.db(ctx), a, id)
}

type EventInput struct {
	Name              string           `json:"name" binding:"required,max=160"`
	CustomerID        uuid.UUID        `json:"customer_id"`
	EventDate         models.Date      `json:"event_date"`
	EventTime         string           `json:"event_time" binding:"max=20"`
	Location          string           `json:"location" binding:"max=300"`
	EventType         string           `json:"event_type" binding:"max=60"`
	Guests            int              `json:"guests" binding:"min=0,max=1000000"`
	Description       string           `json:"description" binding:"max=2000"`
	Notes             string           `json:"notes" binding:"max=4000"`
	AdminID           *uuid.UUID       `json:"admin_id"`
	AgreedAmount      *decimal.Decimal `json:"agreed_amount"`
	Discount          decimal.Decimal  `json:"discount"`
	AdditionalCharges decimal.Decimal  `json:"additional_charges"`
	GST               *EventGST        `json:"gst"`        // absent: business default, or unchanged
	Status            string           `json:"status"`     // create only
	ManagerID         *uuid.UUID       `json:"manager_id"` // create only
	Version           int              `json:"version"`    // update: the version the editor saw
}

func (in EventInput) check() error {
	if strings.TrimSpace(in.Name) == "" {
		return Invalid("Event name is required")
	}
	if in.EventDate.IsZero() {
		return Invalid("Event date is required")
	}
	if in.AgreedAmount != nil {
		if err := money("Agreed amount", *in.AgreedAmount, true); err != nil {
			return err
		}
	}
	if err := money("Discount", in.Discount, true); err != nil {
		return err
	}
	return money("Additional charges", in.AdditionalCharges, true)
}

func (s *App) CreateEvent(ctx context.Context, a *Actor, in EventInput) (*EventView, error) {
	if err := a.Require("events.create"); err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	if in.Status == "" {
		in.Status = finance.Inquiry
	}
	if err := oneOf("Status", in.Status, finance.Inquiry, finance.Quotation, finance.Confirmed, finance.InProgress); err != nil {
		return nil, err
	}
	if !a.Can("events.view_financials") && (in.AgreedAmount != nil || in.GST != nil || !in.Discount.IsZero() || !in.AdditionalCharges.IsZero()) {
		return nil, forbidden()
	}
	e := models.Event{CustomerID: in.CustomerID, Status: in.Status, Version: 1, CreatedBy: a.ID()}
	in.applyDetails(&e)
	in.applyFull(&e)
	if e.AdminID == nil && a.Can("events.view_all") {
		id := a.ID()
		e.AdminID = &id
	}
	var out *EventView
	err := s.tx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&models.Customer{}, "id = ?", in.CustomerID).Error; err != nil {
			return orNotFound(err, "Customer")
		}
		if err := setGST(tx, &e, in.GST); err != nil {
			return err
		}
		if err := tx.Omit(clause.Associations).Create(&e).Error; err != nil {
			return err
		}
		if e.AgreedAmount != nil { // item-priced events start empty; checked as items change
			if err := checkPrice(tx, &e); err != nil {
				return err
			}
		}
		if err := audit(tx, a, Entry{Action: "create", Type: "event", ID: e.ID, EventID: &e.ID, Summary: "Created event " + e.Name, After: e}); err != nil {
			return err
		}
		mgr := in.ManagerID
		if mgr != nil {
			if err := a.Require("events.assign"); err != nil {
				return err
			}
		} else if !a.Can("events.view_all") {
			id := a.ID() // otherwise its creator could not open it
			mgr = &id
		}
		if mgr != nil {
			if err := s.assign(tx, a, &e, []uuid.UUID{*mgr}, ""); err != nil {
				return err
			}
		}
		var err error
		out, err = s.view(tx, a, e.ID)
		return err
	})
	return out, err
}

// applyDetails: what an event manager may change. applyFull: the rest.
func (in EventInput) applyDetails(e *models.Event) {
	e.EventTime, e.Location, e.Guests = strings.TrimSpace(in.EventTime), strings.TrimSpace(in.Location), in.Guests
	e.Description, e.Notes = strings.TrimSpace(in.Description), strings.TrimSpace(in.Notes)
}
func (in EventInput) applyFull(e *models.Event) {
	e.Name, e.EventType, e.EventDate = strings.TrimSpace(in.Name), strings.TrimSpace(in.EventType), in.EventDate
	e.AdminID, e.AgreedAmount = in.AdminID, in.AgreedAmount
	e.Discount, e.AdditionalCharges = in.Discount, in.AdditionalCharges
}

func (s *App) UpdateEvent(ctx context.Context, a *Actor, id uuid.UUID, in EventInput) (*EventView, error) {
	full := a.Can("events.update")
	if !full && !a.Can("events.update_assigned") {
		return nil, forbidden()
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	var out *EventView
	err := s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, id)
		if err != nil {
			return err
		}
		if in.Version != e.Version {
			return &Error{409, "stale", "Someone else changed this event. Reload it and try again."}
		}
		if e.Status == finance.Cancelled {
			return Invalid("This event is cancelled")
		}
		before := *e
		in.applyDetails(e)
		if full {
			agreed, disc, add := e.AgreedAmount, e.Discount, e.AdditionalCharges
			in.applyFull(e)
			if in.CustomerID != uuid.Nil {
				if err := tx.First(&models.Customer{}, "id = ?", in.CustomerID).Error; err != nil {
					return orNotFound(err, "Customer")
				}
				e.CustomerID = in.CustomerID
			}
			if !a.Can("events.view_financials") { // can't see prices, so can't blank them either
				e.AgreedAmount, e.Discount, e.AdditionalCharges = agreed, disc, add
			} else if in.GST != nil {
				if err := setGST(tx, e, in.GST); err != nil {
					return err
				}
			}
			if err := checkPrice(tx, e); err != nil {
				return err
			}
		}
		if err := saveEvent(tx, e); err != nil {
			return err
		}
		if err := audit(tx, a, Entry{Action: "update", Type: "event", ID: e.ID, EventID: &e.ID, Summary: "Edited event details", Before: before, After: e}); err != nil {
			return err
		}
		if err := s.notifyEvent(tx, a, e, "event_updated", "Event updated", e.Name+" was changed by "+a.User.Name); err != nil {
			return err
		}
		out, err = s.view(tx, a, id)
		return err
	})
	return out, err
}

func saveEvent(tx *gorm.DB, e *models.Event) error {
	e.Version++
	return tx.Omit(clause.Associations).Save(e).Error
}

type StatusInput struct {
	Status          string          `json:"status" binding:"required"`
	Reason          string          `json:"reason" binding:"max=500"`
	CancellationFee decimal.Decimal `json:"cancellation_fee"`
}

func (s *App) SetEventStatus(ctx context.Context, a *Actor, id uuid.UUID, in StatusInput) (*EventView, error) {
	perm := "events.update"
	if in.Status == finance.Cancelled {
		perm = "events.delete"
		if strings.TrimSpace(in.Reason) == "" {
			return nil, Invalid("Give a reason for cancelling")
		}
		if err := money("Cancellation fee", in.CancellationFee, true); err != nil {
			return nil, err
		}
	}
	if err := a.Require(perm); err != nil {
		return nil, err
	}
	if err := oneOf("Status", in.Status, finance.Inquiry, finance.Quotation, finance.Confirmed, finance.InProgress, finance.Completed, finance.Cancelled); err != nil {
		return nil, err
	}
	var out *EventView
	err := s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, id)
		if err != nil {
			return err
		}
		if in.Status == e.Status {
			return Invalid("The event already has that status")
		}
		if finance.Recognized(e.Status) && strings.TrimSpace(in.Reason) == "" {
			return Invalid("Give a reason for reopening this event")
		}
		if in.Status == finance.Completed {
			today, _, err := s.today(tx)
			if err != nil {
				return err
			}
			if e.EventDate.After(today) {
				return Invalid("This event hasn't happened yet, so it can't be completed")
			}
		}
		before := *e
		e.Status, e.CancellationFee = in.Status, decimal.Zero
		if in.Status == finance.Cancelled {
			e.CancellationFee = in.CancellationFee
		}
		if err := saveEvent(tx, e); err != nil {
			return err
		}
		label := strings.ReplaceAll(in.Status, "_", " ")
		if err := audit(tx, a, Entry{Action: "status", Type: "event", ID: e.ID, EventID: &e.ID,
			Summary: "Changed status from " + strings.ReplaceAll(before.Status, "_", " ") + " to " + label,
			Before:  before, After: e, Reason: in.Reason}); err != nil {
			return err
		}
		if err := s.notifyEvent(tx, a, e, "event_status", "Event "+label, e.Name+" is now "+label); err != nil {
			return err
		}
		out, err = s.view(tx, a, id)
		return err
	})
	return out, err
}

// DeleteEvent only removes entries made by mistake. Once money is involved the
// event must be cancelled instead, so the figures stay complete.
func (s *App) DeleteEvent(ctx context.Context, a *Actor, id uuid.UUID, reason string) error {
	if err := a.Require("events.delete"); err != nil {
		return err
	}
	return s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, id)
		if err != nil {
			return err
		}
		var n int64
		if err := tx.Raw(`SELECT (SELECT count(*) FROM payments WHERE event_id = @id) + (SELECT count(*) FROM invoices WHERE event_id = @id)
			+ (SELECT count(*) FROM expenses WHERE event_id = @id AND deleted_at IS NULL)`, map[string]any{"id": id}).Scan(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return Conflict("This event has payments, expenses or invoices. Cancel it instead.")
		}
		if err := tx.Delete(e).Error; err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: "delete", Type: "event", ID: id, EventID: &id, Summary: "Deleted event " + e.Name, Before: e, Reason: reason})
	})
}

// ── Assignment ──────────────────────────────────────────────────────────────

type AssignInput struct {
	UserIDs []uuid.UUID `json:"user_ids"`
	Reason  string      `json:"reason" binding:"max=500"`
}

// AssignEvent makes UserIDs the complete set of managers for the event.
func (s *App) AssignEvent(ctx context.Context, a *Actor, id uuid.UUID, in AssignInput) (*EventView, error) {
	if err := a.Require("events.assign"); err != nil {
		return nil, err
	}
	var out *EventView
	err := s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, id)
		if err != nil {
			return err
		}
		if err := s.assign(tx, a, e, in.UserIDs, in.Reason); err != nil {
			return err
		}
		out, err = s.view(tx, a, id)
		return err
	})
	return out, err
}

func (s *App) assign(tx *gorm.DB, a *Actor, e *models.Event, want []uuid.UUID, reason string) error {
	managers := func() (ps []Person, err error) {
		ps = []Person{}
		err = tx.Raw(`SELECT u.id, u.name FROM event_assignments ea JOIN users u ON u.id = ea.user_id
			WHERE ea.event_id = ? AND ea.unassigned_at IS NULL ORDER BY u.name`, e.ID).Scan(&ps).Error
		return
	}
	before, err := managers()
	if err != nil {
		return err
	}
	keep := map[uuid.UUID]bool{}
	for _, id := range want {
		keep[id] = true
	}
	had := map[uuid.UUID]bool{}
	for _, p := range before {
		had[p.ID] = true
		if !keep[p.ID] {
			if err := tx.Model(&models.EventAssignment{}).Where("event_id = ? AND user_id = ? AND unassigned_at IS NULL", e.ID, p.ID).
				Updates(map[string]any{"unassigned_at": s.Now(), "unassigned_by": a.ID()}).Error; err != nil {
				return err
			}
		}
	}
	changed := len(keep) != len(had)
	for id := range keep {
		if had[id] {
			continue
		}
		changed = true
		var u models.User
		if err := tx.First(&u, "id = ? AND is_active", id).Error; err != nil {
			return orNotFound(err, "Team member")
		}
		if err := tx.Create(&models.EventAssignment{EventID: e.ID, UserID: id, AssignedBy: a.ID(), AssignedAt: s.Now(), Reason: reason}).Error; err != nil {
			return err
		}
		if id != a.ID() {
			if err := notify(tx, models.Notification{UserID: id, Type: "event_assigned", Title: "New event assigned",
				Body: fmt.Sprintf("%s on %s", e.Name, e.EventDate.Format("2 Jan 2006")), EventID: &e.ID}); err != nil {
				return err
			}
		}
	}
	if !changed {
		return nil
	}
	after, err := managers()
	if err != nil {
		return err
	}
	return audit(tx, a, Entry{Action: "assign", Type: "event", ID: e.ID, EventID: &e.ID,
		Summary: "Event manager: " + names(before) + " → " + names(after),
		Before:  map[string]any{"managers": before}, After: map[string]any{"managers": after}, Reason: reason})
}

func names(ps []Person) string {
	if len(ps) == 0 {
		return "nobody"
	}
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Name
	}
	return strings.Join(out, ", ")
}

// ── Event items ─────────────────────────────────────────────────────────────

func (s *App) EventItems(ctx context.Context, a *Actor, eventID uuid.UUID) ([]models.EventItem, error) {
	db := s.db(ctx)
	if err := a.Require("items.view"); err != nil {
		return nil, err
	}
	if _, err := findEvent(db, a, eventID); err != nil {
		return nil, err
	}
	out := []models.EventItem{}
	return out, db.Where("event_id = ?", eventID).Order("created_at, id").Find(&out).Error
}

type EventItemInput struct {
	CatalogItemID uuid.UUID        `json:"catalog_item_id"` // add only
	Quantity      decimal.Decimal  `json:"quantity"`
	UnitPrice     *decimal.Decimal `json:"unit_price"` // omit to use the catalog price
	Notes         string           `json:"notes" binding:"max=500"`
	Reason        string           `json:"reason" binding:"max=500"`
}

func editable(e *models.Event) error {
	if finance.Recognized(e.Status) {
		return Invalid("This event is " + e.Status + ". Reopen it to change its items.")
	}
	return nil
}

// AddEventItems adds several catalog items at once: all or none.
func (s *App) AddEventItems(ctx context.Context, a *Actor, eventID uuid.UUID, ins []EventItemInput) ([]models.EventItem, error) {
	if err := a.Require("event_items.manage"); err != nil {
		return nil, err
	}
	if len(ins) == 0 || len(ins) > 200 {
		return nil, Invalid("Choose between 1 and 200 items")
	}
	out := []models.EventItem{}
	err := s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, eventID)
		if err != nil {
			return err
		}
		if err := editable(e); err != nil {
			return err
		}
		for _, in := range ins {
			if err := quantity(in.Quantity); err != nil {
				return err
			}
			var c models.CatalogItem
			if err := tx.Preload("Unit").First(&c, "id = ? AND is_active", in.CatalogItemID).Error; err != nil {
				return orNotFound(err, "Catalog item")
			}
			it := models.EventItem{EventID: eventID, CatalogItemID: c.ID, Name: c.Name, Unit: c.Unit.Name, CatalogPrice: c.SellingPrice,
				Quantity: in.Quantity, UnitPrice: c.SellingPrice, Notes: strings.TrimSpace(in.Notes), CreatedBy: a.ID()}
			if err := setPrice(a, &it, in.UnitPrice); err != nil {
				return err
			}
			if err := tx.Create(&it).Error; err != nil {
				return err
			}
			if err := audit(tx, a, Entry{Action: "create", Type: "event_item", ID: it.ID, EventID: &eventID,
				Summary: fmt.Sprintf("Added %s × %s", it.Quantity, it.Name), After: it, Reason: in.Reason}); err != nil {
				return err
			}
			out = append(out, it)
		}
		return nil
	})
	return out, err
}

func setPrice(a *Actor, it *models.EventItem, price *decimal.Decimal) error {
	if price != nil && !price.Equal(it.UnitPrice) {
		if err := a.Require("event_items.override_price"); err != nil {
			return err
		}
		if err := money("Price", *price, true); err != nil {
			return err
		}
		it.UnitPrice = *price
	}
	it.Total = finance.ItemTotal(it.Quantity, it.UnitPrice)
	return money("Total", it.Total, true)
}

// ChangeEventItem edits an item, or removes it when in is nil.
func (s *App) ChangeEventItem(ctx context.Context, a *Actor, eventID, itemID uuid.UUID, in *EventItemInput) (*models.EventItem, error) {
	if err := a.Require("event_items.manage"); err != nil {
		return nil, err
	}
	var it models.EventItem
	err := s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, eventID)
		if err != nil {
			return err
		}
		if err := editable(e); err != nil {
			return err
		}
		if err := tx.First(&it, "id = ? AND event_id = ?", itemID, eventID).Error; err != nil {
			return orNotFound(err, "Item")
		}
		before := it
		entry := Entry{Type: "event_item", ID: it.ID, EventID: &eventID, Before: before}
		if in == nil {
			if err := tx.Delete(&it).Error; err != nil {
				return err
			}
			entry.Action, entry.Summary = "delete", "Removed "+it.Name
		} else {
			if err := quantity(in.Quantity); err != nil {
				return err
			}
			it.Quantity, it.Notes = in.Quantity, strings.TrimSpace(in.Notes)
			if err := setPrice(a, &it, in.UnitPrice); err != nil {
				return err
			}
			if err := tx.Save(&it).Error; err != nil {
				return err
			}
			entry.Action, entry.After, entry.Reason = "update", it, in.Reason
			entry.Summary = fmt.Sprintf("Changed %s to %s × %s", it.Name, it.Quantity, it.Unit)
		}
		if e.AgreedAmount == nil {
			if err := checkPrice(tx, e); err != nil {
				return err
			}
		}
		return audit(tx, a, entry)
	})
	return &it, err
}

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"cateringapp/internal/models"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// InvoiceDoc is the complete printed document, frozen into each revision.
type InvoiceDoc struct {
	Number        string          `json:"number"`
	InvoiceDate   models.Date     `json:"invoice_date"`
	Business      InvoiceParty    `json:"business"`
	Customer      InvoiceParty    `json:"customer"`
	Event         InvoiceEvent    `json:"event"`
	Pricing       string          `json:"pricing"` // "items" or "agreed" (one package price)
	Lines         []InvoiceLine   `json:"lines"`
	Subtotal      decimal.Decimal `json:"subtotal"`
	Additional    decimal.Decimal `json:"additional_charges"`
	Discount      decimal.Decimal `json:"discount"`
	GST           *InvoiceGST     `json:"gst,omitempty"`
	Total         decimal.Decimal `json:"total"`
	Advances      decimal.Decimal `json:"advances"`
	OtherPayments decimal.Decimal `json:"other_payments"`
	Refunds       decimal.Decimal `json:"refunds"`
	Balance       decimal.Decimal `json:"balance"`
	Terms         string          `json:"terms"`
	Notes         string          `json:"notes"`
	Footer        string          `json:"footer"`
	// Left out when empty, so invoices made before these existed don't look changed.
	PaymentDetails string `json:"payment_details,omitempty"`
	Signatory      string `json:"signatory,omitempty"`
}
type InvoiceParty struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	TaxID   string `json:"tax_id,omitempty"`
}
type InvoiceEvent struct {
	Name     string      `json:"name"`
	Date     models.Date `json:"date"`
	Location string      `json:"location"`
	Guests   int         `json:"guests"`
}
type InvoiceLine struct {
	Name      string          `json:"name"`
	Unit      string          `json:"unit"`
	Quantity  decimal.Decimal `json:"quantity"`
	UnitPrice decimal.Decimal `json:"unit_price"`
	Total     decimal.Decimal `json:"total"`
}

func (s *App) buildInvoice(tx *gorm.DB, e *models.Event, number string, date models.Date, terms, notes string) (*InvoiceDoc, error) {
	_, st, err := s.today(tx)
	if err != nil {
		return nil, err
	}
	var c models.Customer
	if err := tx.Unscoped().First(&c, "id = ?", e.CustomerID).Error; err != nil {
		return nil, err
	}
	var items []models.EventItem
	if err := tx.Where("event_id = ?", e.ID).Order("created_at, id").Find(&items).Error; err != nil {
		return nil, err
	}
	f, err := summaryOf(tx, e)
	if err != nil {
		return nil, err
	}
	d := &InvoiceDoc{Number: number, InvoiceDate: date,
		Business: InvoiceParty{st.BusinessName, st.Address, st.Phone, st.Email, st.TaxID},
		Customer: InvoiceParty{Name: c.Name, Address: c.Address, Phone: c.Phone, Email: c.Email, TaxID: c.TaxID},
		Event:    InvoiceEvent{e.Name, e.EventDate, e.Location, e.Guests},
		Pricing:  f.PriceSource, Lines: []InvoiceLine{}, Subtotal: f.BaseAmount, Additional: f.AdditionalCharges, Discount: f.Discount,
		GST: invoiceGST(st, e, f), Total: f.Total, Balance: f.Total.Sub(f.Collected), Terms: terms, Notes: notes, Footer: st.InvoiceFooter,
		PaymentDetails: text(st.PaymentDetails), Signatory: text(st.Signatory)}
	for _, it := range items {
		d.Lines = append(d.Lines, InvoiceLine{it.Name, it.Unit, it.Quantity, it.UnitPrice, it.Total})
	}
	err = tx.Raw(`SELECT coalesce(sum(p.signed) FILTER (WHERE coalesce(o.kind, p.kind) = 'advance'), 0),
		coalesce(sum(p.signed) FILTER (WHERE coalesce(o.kind, p.kind) = 'payment'), 0),
		-coalesce(sum(p.signed) FILTER (WHERE coalesce(o.kind, p.kind) = 'refund'), 0)
		FROM payments p LEFT JOIN payments o ON o.id = p.reverses_id WHERE p.event_id = ?`, e.ID).Row().Scan(&d.Advances, &d.OtherPayments, &d.Refunds)
	return d, err
}

// Change is one difference between two versions of an invoice.
type Change struct {
	Field string `json:"field"`
	Old   any    `json:"old"`
	New   any    `json:"new"`
}

// Diff compares two JSON documents field by field; list lines are matched by position.
func Diff(a, b models.JSON) []Change {
	out := []Change{}
	var x, y any
	_ = json.Unmarshal(a, &x)
	_ = json.Unmarshal(b, &y)
	fa, fb := map[string]any{}, map[string]any{}
	var keys []string
	flatten("", x, fa, &keys)
	flatten("", y, fb, &keys)
	seen := map[string]bool{}
	for _, k := range keys {
		if !seen[k] && !reflect.DeepEqual(fa[k], fb[k]) {
			out = append(out, Change{k, fa[k], fb[k]})
		}
		seen[k] = true
	}
	return out
}

func flatten(path string, v any, out map[string]any, keys *[]string) {
	join := func(k string) string {
		if path == "" {
			return k
		}
		return path + "." + k
	}
	switch x := v.(type) {
	case map[string]any:
		for _, k := range sortedKeys(x) {
			flatten(join(k), x[k], out, keys)
		}
	case []any:
		for i, e := range x {
			flatten(join(fmt.Sprint(i+1)), e, out, keys)
		}
	default:
		out[path] = v
		*keys = append(*keys, path)
	}
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

func fiscalYear(t time.Time) string { // India: April to March
	y := t.Year()
	if t.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%02d%02d", y%100, (y+1)%100)
}

type InvoiceInput struct {
	Reason string  `json:"reason" binding:"max=500"`
	Notes  *string `json:"notes"`
	Terms  *string `json:"terms"`
}

type InvoiceView struct {
	models.Invoice
	EventName    string                   `json:"event_name"`
	CustomerName string                   `json:"customer_name"`
	Doc          *InvoiceDoc              `gorm:"-" json:"doc,omitempty"`
	Revisions    []models.InvoiceRevision `gorm:"-" json:"revisions,omitempty"`
	Outdated     bool                     `gorm:"-" json:"outdated"` // the event changed since this version
}

// CreateInvoice makes a draft from the event as it stands now.
func (s *App) CreateInvoice(ctx context.Context, a *Actor, eventID uuid.UUID, in InvoiceInput) (*InvoiceView, error) {
	if err := a.Require("invoices.create"); err != nil {
		return nil, err
	}
	var inv models.Invoice
	err := s.tx(ctx, func(tx *gorm.DB) error {
		e, err := lockEvent(tx, a, eventID)
		if err != nil {
			return err
		}
		today, st, err := s.today(tx)
		if err != nil {
			return err
		}
		fy := fiscalYear(today)
		var n int
		// The counter row is locked until commit, so numbers have no gaps or repeats.
		if err := tx.Raw(`INSERT INTO invoice_counters VALUES (?, 1) ON CONFLICT (fiscal_year)
			DO UPDATE SET last_number = invoice_counters.last_number + 1 RETURNING last_number`, fy).Scan(&n).Error; err != nil {
			return err
		}
		terms, notes := st.PaymentTerms, ""
		if in.Terms != nil {
			terms = *in.Terms
		}
		if in.Notes != nil {
			notes = *in.Notes
		}
		doc, err := s.buildInvoice(tx, e, fmt.Sprintf("%s-%s-%04d", st.InvoicePrefix, fy, n), models.NewDate(today), terms, notes)
		if err != nil {
			return err
		}
		if !doc.Total.IsPositive() {
			return Invalid("Add items or an agreed amount before making an invoice")
		}
		inv = models.Invoice{EventID: eventID, Number: doc.Number, Status: "draft", CurrentRevision: 1, Total: doc.Total, CreatedBy: a.ID()}
		if err := tx.Create(&inv).Error; err != nil {
			return orDuplicate(err, "This event already has an invoice")
		}
		return s.addRevision(tx, a, &inv, doc, nil, "Created", "create")
	})
	if err != nil {
		return nil, err
	}
	return s.Invoice(ctx, a, inv.ID)
}

func (s *App) addRevision(tx *gorm.DB, a *Actor, inv *models.Invoice, doc *InvoiceDoc, prev models.JSON, reason, action string) error {
	snap := toJSON(doc)
	changes := []Change{}
	if prev != nil {
		changes = Diff(prev, snap)
	}
	r := models.InvoiceRevision{InvoiceID: inv.ID, EventID: inv.EventID, Revision: inv.CurrentRevision, Status: inv.Status, Total: inv.Total,
		Snapshot: snap, Changes: toJSON(changes), Reason: reason, UserID: a.ID(), UserName: a.User.Name, UserRole: a.Role.Name, CreatedAt: s.Now()}
	if err := tx.Create(&r).Error; err != nil {
		return err
	}
	e := Entry{Action: action, Type: "invoice", ID: inv.ID, EventID: &inv.EventID, Reason: reason, After: doc,
		Summary: fmt.Sprintf("Invoice %s version %d (%s) ₹%s", inv.Number, r.Revision, inv.Status, inv.Total.StringFixed(2)), Meta: map[string]any{"changes": changes}}
	if prev != nil {
		e.Before = prev
	}
	return audit(tx, a, e)
}

func lockInvoice(tx *gorm.DB, a *Actor, id uuid.UUID) (*models.Invoice, *models.Event, *models.InvoiceRevision, error) {
	var inv models.Invoice
	if err := tx.First(&inv, "id = ?", id).Error; err != nil {
		return nil, nil, nil, orNotFound(err, "Invoice")
	}
	// Event first, always, so two people can't deadlock each other.
	e, err := lockEvent(tx, a, inv.EventID)
	if err != nil {
		return nil, nil, nil, NotFound("Invoice")
	}
	if err := forUpdate(tx).First(&inv, "id = ?", id).Error; err != nil {
		return nil, nil, nil, err
	}
	var last models.InvoiceRevision
	err = tx.First(&last, "invoice_id = ? AND revision = ?", id, inv.CurrentRevision).Error
	return &inv, e, &last, err
}

// ReviseInvoice brings an invoice up to date with its event as a new version.
// Once issued it needs a reason; the earlier versions stay exactly as they were.
func (s *App) ReviseInvoice(ctx context.Context, a *Actor, id uuid.UUID, in InvoiceInput) (*InvoiceView, error) {
	if err := a.Require("invoices.update"); err != nil {
		return nil, err
	}
	err := s.tx(ctx, func(tx *gorm.DB) error {
		inv, e, last, err := lockInvoice(tx, a, id)
		if err != nil {
			return err
		}
		if inv.Status == "cancelled" {
			return Invalid("This invoice is cancelled")
		}
		if inv.Status == "issued" {
			if err := a.Require("invoices.finalize"); err != nil {
				return err
			}
			if strings.TrimSpace(in.Reason) == "" {
				return Invalid("Give a reason for changing an issued invoice")
			}
		}
		var old InvoiceDoc
		if err := json.Unmarshal(last.Snapshot, &old); err != nil {
			return err
		}
		if in.Terms != nil {
			old.Terms = *in.Terms
		}
		if in.Notes != nil {
			old.Notes = *in.Notes
		}
		doc, err := s.buildInvoice(tx, e, inv.Number, old.InvoiceDate, old.Terms, old.Notes)
		if err != nil {
			return err
		}
		if len(Diff(last.Snapshot, toJSON(doc))) == 0 {
			return Invalid("Nothing has changed since the last version")
		}
		if !doc.Total.IsPositive() {
			return Invalid("The total is zero. Cancel the invoice instead.")
		}
		inv.CurrentRevision++
		inv.Total = doc.Total
		if err := tx.Save(inv).Error; err != nil {
			return err
		}
		if err := s.addRevision(tx, a, inv, doc, last.Snapshot, in.Reason, "revise"); err != nil {
			return err
		}
		return notifyMoney(tx, a, "invoices.view", models.Notification{Type: "invoice", Title: "Invoice revised",
			Body: fmt.Sprintf("%s is now version %d", inv.Number, inv.CurrentRevision), EventID: &inv.EventID})
	})
	if err != nil {
		return nil, err
	}
	return s.Invoice(ctx, a, id)
}

// FinalizeInvoice issues the draft as it was last reviewed.
func (s *App) FinalizeInvoice(ctx context.Context, a *Actor, id uuid.UUID) (*InvoiceView, error) {
	if err := a.Require("invoices.finalize"); err != nil {
		return nil, err
	}
	return s.closeInvoice(ctx, a, id, "issued", "")
}

func (s *App) CancelInvoice(ctx context.Context, a *Actor, id uuid.UUID, reason string) (*InvoiceView, error) {
	if err := a.Require("invoices.update", "invoices.finalize"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(reason) == "" {
		return nil, Invalid("Give a reason for cancelling")
	}
	return s.closeInvoice(ctx, a, id, "cancelled", reason)
}

func (s *App) closeInvoice(ctx context.Context, a *Actor, id uuid.UUID, status, reason string) (*InvoiceView, error) {
	err := s.tx(ctx, func(tx *gorm.DB) error {
		inv, e, last, err := lockInvoice(tx, a, id)
		if err != nil {
			return err
		}
		if inv.Status == status || inv.Status == "cancelled" {
			return Invalid("This invoice is already " + inv.Status)
		}
		var doc InvoiceDoc
		if err := json.Unmarshal(last.Snapshot, &doc); err != nil {
			return err
		}
		action := "cancel"
		if status == "issued" {
			action = "finalize"
			today, _, err := s.today(tx)
			if err != nil {
				return err
			}
			now, err := s.buildInvoice(tx, e, inv.Number, doc.InvoiceDate, doc.Terms, doc.Notes)
			if err != nil {
				return err
			}
			if len(Diff(last.Snapshot, toJSON(now))) > 0 {
				return Conflict("The event changed after this draft was made. Update the draft, check it, then finalize.")
			}
			at := s.Now()
			inv.IssuedAt, doc.InvoiceDate = &at, models.NewDate(today)
			reason = "Finalized and issued"
		} else {
			inv.CancelReason = reason
		}
		inv.Status = status
		inv.CurrentRevision++
		if err := tx.Save(inv).Error; err != nil {
			return err
		}
		return s.addRevision(tx, a, inv, &doc, last.Snapshot, reason, action)
	})
	if err != nil {
		return nil, err
	}
	return s.Invoice(ctx, a, id)
}

type InvoiceFilter struct {
	Page
	Search  string `form:"search"`
	Status  string `form:"status"`
	EventID string `form:"event_id"`
}

func (s *App) Invoices(ctx context.Context, a *Actor, f InvoiceFilter) (*List[InvoiceView], error) {
	if err := a.Require("invoices.view"); err != nil {
		return nil, err
	}
	db := s.db(ctx)
	q := db.Table("invoices i").Joins("JOIN events e ON e.id = i.event_id").Joins("JOIN customers c ON c.id = e.customer_id").
		Where("i.event_id IN (?)", visibleEvents(s.db(ctx), a).Select("events.id"))
	if f.Search != "" {
		l := like(f.Search)
		q = q.Where("i.number ILIKE ? OR e.name ILIKE ? OR c.name ILIKE ?", l, l, l)
	}
	if f.Status != "" {
		q = q.Where("i.status = ?", f.Status)
	}
	if f.EventID != "" {
		id, err := uuid.Parse(f.EventID)
		if err != nil {
			return nil, Invalid("Bad event")
		}
		q = q.Where("i.event_id = ?", id)
	}
	out := List[InvoiceView]{Data: []InvoiceView{}}
	if err := q.Session(&gorm.Session{}).Count(&out.Total).Error; err != nil {
		return nil, err
	}
	return &out, f.apply(q.Session(&gorm.Session{}).Select("i.*, e.name AS event_name, c.name AS customer_name").Order("i.created_at DESC")).Scan(&out.Data).Error
}

func (s *App) Invoice(ctx context.Context, a *Actor, id uuid.UUID) (*InvoiceView, error) {
	if err := a.Require("invoices.view"); err != nil {
		return nil, err
	}
	db := s.db(ctx)
	var v InvoiceView
	if err := db.First(&v.Invoice, "id = ?", id).Error; err != nil {
		return nil, orNotFound(err, "Invoice")
	}
	e, err := findEvent(db, a, v.EventID)
	if err != nil {
		return nil, NotFound("Invoice")
	}
	if err := db.Where("invoice_id = ?", id).Order("revision DESC").Find(&v.Revisions).Error; err != nil {
		return nil, err
	}
	v.Doc = &InvoiceDoc{}
	if err := json.Unmarshal(v.Revisions[0].Snapshot, v.Doc); err != nil {
		return nil, err
	}
	v.EventName, v.CustomerName = e.Name, v.Doc.Customer.Name
	if v.Status != "cancelled" {
		now, err := s.buildInvoice(db, e, v.Number, v.Doc.InvoiceDate, v.Doc.Terms, v.Doc.Notes)
		if err != nil {
			return nil, err
		}
		v.Outdated = len(Diff(v.Revisions[0].Snapshot, toJSON(now))) > 0
	}
	return &v, nil
}

// CompareInvoice lists what changed between any two versions.
func (s *App) CompareInvoice(ctx context.Context, a *Actor, id uuid.UUID, from, to int) ([]Change, error) {
	v, err := s.Invoice(ctx, a, id)
	if err != nil {
		return nil, err
	}
	var x, y models.JSON
	for _, r := range v.Revisions {
		if r.Revision == from {
			x = r.Snapshot
		}
		if r.Revision == to {
			y = r.Snapshot
		}
	}
	if x == nil || y == nil {
		return nil, NotFound("Version")
	}
	return Diff(x, y), nil
}

// InvoiceForPrint returns one version; revision 0 means the latest.
func (s *App) InvoiceForPrint(ctx context.Context, a *Actor, id uuid.UUID, revision int) (*InvoiceDoc, *models.InvoiceRevision, error) {
	if err := a.Require("invoices.print"); err != nil {
		return nil, nil, err
	}
	v, err := s.Invoice(ctx, a, id)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range v.Revisions {
		if r.Revision == revision || revision == 0 {
			var d InvoiceDoc
			err := json.Unmarshal(r.Snapshot, &d)
			return &d, &r, err
		}
	}
	return nil, nil, NotFound("Version")
}

func sortedKeys(m map[string]any) []string { return slices.Sorted(maps.Keys(m)) }

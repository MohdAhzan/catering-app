package app

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"cateringapp/internal/finance"
	"cateringapp/internal/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// A GST invoice number may have at most 16 characters: PREFIX-2627-0001.
const maxGSTPrefix = 6

const gstPaid = "GST paid to government"

var (
	sacCode = regexp.MustCompile(`^\d{4,8}$`)
	maxRate = decimal.NewFromInt(40)
)

func checkRate(r decimal.Decimal) error {
	if !r.IsPositive() || r.GreaterThan(maxRate) || !r.Equal(r.Round(2)) {
		return Invalid("The GST rate must be between 0 and 40, with at most two decimals")
	}
	return nil
}

func cleanGSTIN(v string) (string, error) {
	v = strings.ToUpper(strings.Join(strings.Fields(v), ""))
	if v != "" && !finance.ValidGSTIN(v) {
		return "", Invalid("That GSTIN is not right. Check it against the registration certificate.")
	}
	return v, nil
}

type GSTInput struct {
	Enabled   bool            `json:"enabled"`
	GSTIN     string          `json:"gstin"`
	Rate      decimal.Decimal `json:"rate"`
	Inclusive bool            `json:"inclusive"`
	SAC       string          `json:"sac"`
}

// SaveGST turns GST on or off for new events. Existing ones keep what they have.
func (s *App) SaveGST(ctx context.Context, a *Actor, in GSTInput) (*models.BusinessSettings, error) {
	if err := a.Require("settings.manage"); err != nil {
		return nil, err
	}
	no, err := cleanGSTIN(in.GSTIN)
	if err != nil {
		return nil, err
	}
	if err := checkRate(in.Rate); err != nil {
		return nil, err
	}
	in.SAC = strings.TrimSpace(in.SAC)
	if !sacCode.MatchString(in.SAC) {
		return nil, Invalid("The SAC code is 4 to 8 digits. Outdoor catering is 996334.")
	}
	var st models.BusinessSettings
	err = s.tx(ctx, func(tx *gorm.DB) error {
		if err := forUpdate(tx).First(&st, 1).Error; err != nil {
			return err
		}
		before := st
		st.TaxID, st.GSTEnabled, st.GSTRate, st.GSTInclusive, st.GSTSAC = no, in.Enabled, in.Rate, in.Inclusive, in.SAC
		if err := gstReady(st); err != nil {
			return err
		}
		if err := tx.Save(&st).Error; err != nil {
			return err
		}
		if in.Enabled {
			// Somewhere to record paying it that doesn't reduce profit a second time.
			if err := tx.Exec(`INSERT INTO expense_categories (name, scope, report_group, sort) SELECT ?, 'business', 'gst', 95
				WHERE NOT EXISTS (SELECT 1 FROM expense_categories WHERE report_group = 'gst') ON CONFLICT DO NOTHING`, gstPaid).Error; err != nil {
				return err
			}
		}
		say := "Changed GST settings"
		if before.GSTEnabled != st.GSTEnabled {
			say = "Turned GST off"
			if st.GSTEnabled {
				say = "Turned GST on"
			}
		}
		return audit(tx, a, Entry{Action: "update", Type: "settings", ID: "1", Summary: say, Before: before, After: st})
	})
	return &st, err
}

// gstReady: what must be true while GST is on.
func gstReady(st models.BusinessSettings) error {
	switch {
	case !st.GSTEnabled:
		return nil
	case !finance.ValidGSTIN(st.TaxID):
		return Invalid("GST is on, so a valid GSTIN is needed")
	case len(st.InvoicePrefix) > maxGSTPrefix:
		return Invalid("GST invoice numbers can have at most 16 characters. Shorten the invoice prefix to 6 letters or fewer.")
	}
	return nil
}

// EventGST is one event's own choice.
type EventGST struct {
	Enabled   bool            `json:"enabled"`
	Rate      decimal.Decimal `json:"rate"`
	Inclusive bool            `json:"inclusive"`
	State     string          `json:"state"` // where it is held; empty = the business's own state
}

// setGST applies a choice to an event; nil means the business default.
func setGST(tx *gorm.DB, e *models.Event, in *EventGST) error {
	var st models.BusinessSettings
	if err := tx.First(&st, 1).Error; err != nil {
		return err
	}
	if in == nil {
		in = &EventGST{Enabled: st.GSTEnabled, Rate: st.GSTRate, Inclusive: st.GSTInclusive}
	}
	if !in.Enabled {
		e.GSTRate, e.GSTInclusive, e.GSTState, e.GSTInterstate = nil, false, "", false
		return nil
	}
	if !st.GSTEnabled && e.GSTRate == nil {
		return Invalid("Turn on GST for the business first, in More, GST")
	}
	if !finance.ValidGSTIN(st.TaxID) {
		return Invalid("Add your GSTIN first, in More, GST")
	}
	if err := checkRate(in.Rate); err != nil {
		return err
	}
	home := st.TaxID[:2]
	if in.State == "" {
		in.State = home
	}
	if finance.StateName(in.State) == "" {
		return Invalid("Choose the state from the list")
	}
	rate := in.Rate
	e.GSTRate, e.GSTInclusive, e.GSTState, e.GSTInterstate = &rate, in.Inclusive, in.State, in.State != home
	return nil
}

// InvoiceGST is the tax part of a printed invoice.
type InvoiceGST struct {
	finance.Tax
	Rate       decimal.Decimal `json:"rate"`
	Inclusive  bool            `json:"inclusive"`
	SAC        string          `json:"sac"`
	Place      string          `json:"place_of_supply"`
	StateLabel string          `json:"state_tax"` // SGST or UTGST
}

func invoiceGST(st models.BusinessSettings, e *models.Event, f finance.EventSummary) *InvoiceGST {
	if f.GSTRate == nil {
		return nil
	}
	return &InvoiceGST{Tax: finance.Tax{Taxable: f.NetRevenue, CGST: f.CGST, SGST: f.SGST, IGST: f.IGST, Total: f.GST}, Rate: *f.GSTRate, Inclusive: f.GSTInclusive,
		SAC: st.GSTSAC, Place: e.GSTState + "-" + finance.StateName(e.GSTState), StateLabel: finance.StateTax(e.GSTState)}
}

// LookupGST is what the event form needs to know.
type LookupGST struct {
	Enabled   bool            `json:"enabled"`
	Rate      decimal.Decimal `json:"rate"`
	Inclusive bool            `json:"inclusive"`
	State     string          `json:"state"`
	States    []finance.State `json:"states"`
}

func lookupGST(st models.BusinessSettings) LookupGST {
	g := LookupGST{Enabled: st.GSTEnabled, Rate: st.GSTRate, Inclusive: st.GSTInclusive, States: finance.States}
	if finance.ValidGSTIN(st.TaxID) {
		g.State = st.TaxID[:2]
	}
	return g
}

// ── Report ──────────────────────────────────────────────────────────────────

type GSTInvoice struct {
	Number   string          `json:"number"`
	Date     models.Date     `json:"date"`
	Customer string          `json:"customer"`
	GSTIN    string          `json:"gstin"`
	Place    string          `json:"place_of_supply"`
	Rate     decimal.Decimal `json:"rate"`
	finance.Tax
	Value decimal.Decimal `json:"value"`
}

// GSTReport lists issued GST invoices by invoice date, on either basis. It helps
// an accountant prepare a return; it is not one.
type GSTReport struct {
	finance.Tax
	Value       decimal.Decimal `json:"value"`
	Invoices    []GSTInvoice    `json:"invoices"`
	NotInvoiced int             `json:"not_invoiced"` // finished GST events in the period without an issued invoice
}

func gstReport(tx *gorm.DB, r *Report) (*GSTReport, error) {
	var docs []struct{ Snapshot models.JSON }
	if err := tx.Raw(`SELECT v.snapshot FROM invoices i JOIN invoice_revisions v ON v.invoice_id = i.id AND v.revision = i.current_revision
		WHERE i.status = 'issued' AND v.snapshot->'gst' IS NOT NULL AND (v.snapshot->>'invoice_date')::date BETWEEN ? AND ?
		ORDER BY i.number`, r.From, r.To).Scan(&docs).Error; err != nil {
		return nil, err
	}
	out := &GSTReport{Invoices: []GSTInvoice{}}
	if err := tx.Raw(`SELECT count(*) FROM events e WHERE e.deleted_at IS NULL AND e.status = 'completed' AND e.gst_rate IS NOT NULL AND e.event_date BETWEEN ? AND ?
		AND NOT EXISTS (SELECT 1 FROM invoices i WHERE i.event_id = e.id AND i.status = 'issued')`, r.From, r.To).Scan(&out.NotInvoiced).Error; err != nil {
		return nil, err
	}
	for _, x := range docs {
		var d InvoiceDoc
		if err := json.Unmarshal(x.Snapshot, &d); err != nil {
			return nil, err
		}
		g := d.GST
		out.Invoices = append(out.Invoices, GSTInvoice{Number: d.Number, Date: d.InvoiceDate, Customer: d.Customer.Name, GSTIN: d.Customer.TaxID,
			Place: g.Place, Rate: g.Rate, Tax: g.Tax, Value: d.Total})
		out.Taxable, out.CGST, out.SGST, out.IGST = out.Taxable.Add(g.Taxable), out.CGST.Add(g.CGST), out.SGST.Add(g.SGST), out.IGST.Add(g.IGST)
		out.Total, out.Value = out.Total.Add(g.Total), out.Value.Add(d.Total)
	}
	if len(out.Invoices) == 0 && out.NotInvoiced == 0 {
		return nil, nil
	}
	return out, nil
}

// groupGST marks the expense category for tax handed to the government.
const groupGST = "gst"

func groupOf(row any) string {
	if c, ok := row.(*models.ExpenseCategory); ok {
		return c.ReportGroup
	}
	return ""
}

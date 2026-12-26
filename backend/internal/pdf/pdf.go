// Package pdf renders invoices and financial reports.
package pdf

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"

	"cateringapp/internal/app"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"
)

// DejaVu is bundled because the standard PDF fonts have no ₹ sign.
//
//go:embed fonts/DejaVuSans.ttf
var regular []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var bold []byte

type doc struct{ *fpdf.Fpdf }

const width = 180.0 // A4 minus 15mm margins

func newDoc(title string) doc {
	p := fpdf.New("P", "mm", "A4", "")
	p.AddUTF8FontFromBytes("d", "", regular)
	p.AddUTF8FontFromBytes("d", "B", bold)
	p.SetTitle(title, true)
	p.SetMargins(15, 15, 15)
	p.SetAutoPageBreak(true, 18)
	p.AliasNbPages("")
	p.SetFooterFunc(func() {
		p.SetY(-12)
		p.SetFont("d", "", 7)
		p.SetTextColor(120, 120, 120)
		p.CellFormat(0, 5, fmt.Sprintf("Page %d of {nb}", p.PageNo()), "", 0, "R", false, 0, "")
	})
	p.AddPage()
	return doc{p}
}

func (d doc) font(style string, size float64) {
	d.SetFont("d", style, size)
	d.SetTextColor(25, 32, 30)
}
func (d doc) muted(size float64) { d.SetFont("d", "", size); d.SetTextColor(105, 115, 111) }
func (d doc) rule() {
	d.SetDrawColor(215, 221, 218)
	d.Line(15, d.GetY(), 195, d.GetY())
}

// fit shortens text with an ellipsis to stay inside w.
func (d doc) fit(s string, w float64) string {
	s = strings.Join(strings.Fields(s), " ")
	if d.GetStringWidth(s) <= w-2 {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && d.GetStringWidth(string(r)+"…") > w-2 {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func (d doc) row(h float64, widths []float64, aligns string, fill bool, cells ...string) {
	if d.GetY()+h > 279 {
		d.AddPage()
	}
	for i, c := range cells {
		d.CellFormat(widths[i], h, d.fit(c, widths[i]), "", 0, aligns[i:i+1], fill, 0, "")
	}
	d.Ln(h)
}

func (d doc) head(widths []float64, aligns string, cells ...string) {
	d.font("B", 8)
	d.SetFillColor(236, 243, 240)
	d.row(7, widths, aligns, true, cells...)
	d.font("", 8.5)
}

func (d doc) section(title string) {
	if d.GetY() > 250 {
		d.AddPage()
	}
	d.Ln(5)
	d.font("B", 11)
	d.CellFormat(0, 8, title, "", 1, "L", false, 0, "")
}

func (d doc) bytes() ([]byte, error) {
	var b bytes.Buffer
	err := d.Output(&b)
	return b.Bytes(), err
}

// Money formats rupees with Indian digit grouping: ₹12,34,567.50
func Money(v decimal.Decimal) string {
	s := v.Abs().StringFixed(2)
	whole, frac := s[:len(s)-3], s[len(s)-3:]
	if len(whole) > 3 {
		head, tail := whole[:len(whole)-3], whole[len(whole)-3:]
		for len(head) > 2 {
			tail = head[len(head)-2:] + "," + tail
			head = head[:len(head)-2]
		}
		whole = head + "," + tail
	}
	sign := ""
	if v.IsNegative() {
		sign = "-"
	}
	return sign + "₹" + whole + frac
}

func Invoice(v *app.InvoiceDoc, status string, revision int) ([]byte, error) {
	d := newDoc("Invoice " + v.Number)
	if status != "issued" {
		d.SetFont("d", "B", 60)
		d.SetTextColor(238, 238, 238)
		d.TransformBegin()
		d.TransformRotate(40, 105, 150)
		d.Text(55, 160, strings.ToUpper(status))
		d.TransformEnd()
	}
	d.font("B", 16)
	d.CellFormat(110, 9, d.fit(v.Business.Name, 110), "", 0, "L", false, 0, "")
	d.CellFormat(70, 9, "INVOICE", "", 1, "R", false, 0, "")
	top := d.GetY()
	d.muted(8.5)
	for _, l := range []string{v.Business.Address, v.Business.Phone, v.Business.Email, prefix("Tax ID ", v.Business.TaxID)} {
		if strings.TrimSpace(l) != "" {
			d.MultiCell(105, 4.5, l, "", "L", false)
		}
	}
	left := d.GetY()
	d.SetY(top)
	d.font("", 9)
	d.CellFormat(width, 5, v.Number, "", 1, "R", false, 0, "")
	d.CellFormat(width, 5, v.InvoiceDate.Format("2 January 2006"), "", 1, "R", false, 0, "")
	d.muted(8)
	d.CellFormat(width, 5, fmt.Sprintf("Version %d", revision), "", 1, "R", false, 0, "")
	d.SetY(max(left, d.GetY()) + 4)
	d.rule()
	d.Ln(4)

	top = d.GetY()
	block := func(x float64, title string, lines ...string) float64 {
		d.SetXY(x, top)
		d.muted(8)
		d.CellFormat(85, 5, title, "", 2, "L", false, 0, "")
		for i, l := range lines {
			if strings.TrimSpace(l) == "" {
				continue
			}
			if i == 0 {
				d.font("B", 10)
			} else {
				d.font("", 8.5)
			}
			d.SetX(x)
			d.MultiCell(85, 4.8, l, "", "L", false)
		}
		return d.GetY()
	}
	guests := ""
	if v.Event.Guests > 0 {
		guests = fmt.Sprintf("%d guests", v.Event.Guests)
	}
	y1 := block(15, "Billed to", v.Customer.Name, v.Customer.Address, v.Customer.Phone, v.Customer.Email)
	y2 := block(110, "Event", v.Event.Name, v.Event.Date.Format("2 January 2006"), v.Event.Location, guests)
	d.SetXY(15, max(y1, y2)+6)

	if v.Pricing == "agreed" {
		w := []float64{120, 30, 30}
		d.head(w, "LRL", "Included", "Quantity", "Unit")
		for _, l := range v.Lines {
			d.row(6.5, w, "LRL", false, l.Name, l.Quantity.String(), l.Unit)
		}
	} else {
		w := []float64{74, 22, 22, 30, 32}
		d.head(w, "LRLRR", "Item", "Quantity", "Unit", "Price", "Amount")
		for _, l := range v.Lines {
			d.row(6.5, w, "LRLRR", false, l.Name, l.Quantity.String(), l.Unit, Money(l.UnitPrice), Money(l.Total))
		}
	}
	d.Ln(2)
	d.rule()
	d.Ln(3)
	if d.GetY() > 225 {
		d.AddPage()
	}
	line := func(label string, amt decimal.Decimal, always, strong bool) {
		if amt.IsZero() && !always {
			return
		}
		style, size, h := "", 9.0, 5.8
		if strong {
			style, size, h = "B", 11, 7.5
		}
		d.font(style, size)
		d.SetX(105)
		d.CellFormat(50, h, label, "", 0, "L", false, 0, "")
		d.CellFormat(40, h, Money(amt), "", 1, "R", false, 0, "")
	}
	sub := "Subtotal"
	if v.Pricing == "agreed" {
		sub = "Agreed price"
	}
	line(sub, v.Subtotal, true, false)
	line("Additional charges", v.Additional, false, false)
	line("Discount", v.Discount.Neg(), false, false)
	line("Total", v.Total, true, true)
	line("Advance paid", v.Advances.Neg(), false, false)
	line("Other payments", v.OtherPayments.Neg(), false, false)
	line("Refunded", v.Refunds, false, false)
	if v.Balance.IsNegative() {
		line("Refund due", v.Balance.Neg(), true, true)
	} else {
		line("Balance due", v.Balance, true, true)
	}
	for _, t := range [][2]string{{"Payment terms", v.Terms}, {"Notes", v.Notes}} {
		if strings.TrimSpace(t[1]) != "" {
			d.Ln(4)
			d.muted(8)
			d.CellFormat(0, 5, t[0], "", 1, "L", false, 0, "")
			d.font("", 9)
			d.MultiCell(width, 4.8, t[1], "", "L", false)
		}
	}
	if v.Footer != "" {
		d.Ln(8)
		d.muted(8.5)
		d.MultiCell(width, 4.8, v.Footer, "", "C", false)
	}
	return d.bytes()
}

func prefix(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}

func Report(r *app.Report, business string) ([]byte, error) {
	d := newDoc("Financial report")
	d.font("B", 15)
	d.CellFormat(0, 8, "Financial report", "", 1, "L", false, 0, "")
	d.muted(9)
	d.CellFormat(0, 5, business, "", 1, "L", false, 0, "")
	basis := r.Labels["basis"]
	if r.IncludeUpcoming {
		basis += ", including estimates for unfinished events"
	}
	d.CellFormat(0, 5, r.From.Format("2 Jan 2006")+" to "+r.To.Format("2 Jan 2006")+"  ·  "+basis, "", 1, "L", false, 0, "")

	two := []float64{120, 60}
	kv := func(k string, v string) { d.row(6, two, "LR", false, k, v) }
	strong := func(k string, v string) { d.font("B", 9.5); d.row(7, two, "LR", false, k, v); d.font("", 9) }
	d.section("Summary")
	d.font("", 9)
	kv(r.Labels["income"], Money(r.Totals.Income))
	if r.Basis == app.BasisEvent {
		kv("   Additional charges included", Money(r.Additional))
		kv("   Discounts already taken off", Money(r.Discounts))
	}
	kv("Event expenses", Money(r.Totals.EventExpenses))
	if r.Basis == app.BasisEvent {
		kv("Gross profit from events", Money(r.Totals.GrossProfit))
	}
	kv("Business-wide expenses", Money(r.Totals.BusinessExpenses))
	kv("Total "+strings.ToLower(r.Labels["expenses"]), Money(r.Totals.TotalExpenses))
	strong(r.Labels["net"], Money(r.Totals.Net))
	if r.Basis == app.BasisEvent && r.Totals.Margin != nil {
		kv("Profit margin", r.Totals.Margin.String()+"%")
	}
	kv("Previous period ("+r.PreviousFrom.Format("2 Jan 2006")+" to "+r.PreviousTo.Format("2 Jan 2006")+")", Money(r.Previous.Net))

	d.section("Payments received in this period")
	d.font("", 9)
	kv("Advances", Money(r.Payments.Advances))
	kv("Other payments", Money(r.Payments.Payments))
	kv("Refunds", Money(r.Payments.Refunds.Neg()))
	strong("Total collected", Money(r.Payments.Collected))
	kv("Outstanding on events in this period", Money(r.EventsDue))
	kv("Outstanding today, all events", Money(r.ReceivableNow))
	kv("Bills not yet paid", Money(r.UnpaidExpenses))

	c := r.Counts
	d.section("Events in this period")
	d.font("", 9)
	kv("Total", fmt.Sprint(c.Total))
	kv("Enquiries / confirmed / in progress", fmt.Sprintf("%d / %d / %d", c.Enquiries, c.Confirmed, c.InProgress))
	kv("Completed / cancelled", fmt.Sprintf("%d / %d", c.Completed, c.Cancelled))
	kv("Profitable / loss-making", fmt.Sprintf("%d / %d", c.Profitable, c.LossMaking))
	kv("Fully paid / partly paid / unpaid", fmt.Sprintf("%d / %d / %d", c.FullyPaid, c.PartiallyPaid, c.Unpaid))

	if len(r.Categories) > 0 {
		d.section("Expenses by category")
		w := []float64{100, 50, 30}
		d.head(w, "LRR", "Category", "Amount", "Share")
		for _, x := range r.Categories {
			d.row(6, w, "LRR", false, x.Name, Money(x.Amount), x.Share.String()+"%")
		}
	}
	if len(r.Trend) > 1 {
		d.section("Over time")
		w := []float64{60, 40, 40, 40}
		d.head(w, "LRRR", "Period", r.Labels["income"], r.Labels["expenses"], r.Labels["net"])
		for _, t := range r.Trend {
			d.row(6, w, "LRRR", false, t.From.Format("2 Jan")+" - "+t.To.Format("2 Jan 2006"), Money(t.Income), Money(t.Expenses), Money(t.Net))
		}
	}
	if len(r.Events) > 0 {
		d.section("Event by event")
		w := []float64{20, 48, 24, 29, 29, 30}
		d.head(w, "LLLRRR", "Date", "Event", "Status", "Revenue", "Expenses", "Profit")
		for _, e := range r.Events {
			profit := Money(e.Profit)
			if !e.IsActual {
				profit += " est."
			}
			d.row(6, w, "LLLRRR", false, e.Date.Format("2 Jan 06"), e.Name, strings.ReplaceAll(e.Status, "_", " "), Money(e.NetRevenue), Money(e.Expenses), profit)
		}
	}
	return d.bytes()
}

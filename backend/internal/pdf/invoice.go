package pdf

import (
	"fmt"
	"strings"

	"cateringapp/internal/app"
	"cateringapp/internal/finance"

	"github.com/shopspring/decimal"
)

// Invoice lays out one version of an invoice. To add a layout: write its
// function, add it here and to app.InvoiceLayouts, and name it in the app.
func Invoice(v *app.InvoiceDoc, status string, revision int, l app.Look) *Sheet {
	c := newCanvas("Invoice "+v.Number, l.Logo)
	i := &inv{canvas: c, v: v, status: status, revision: revision}
	switch l.Layout {
	case "classic":
		i.classic()
	case "detailed":
		i.detailed()
	case "minimal":
		i.minimal()
	default:
		i.modern()
	}
	for n := range c.Pages { // the number of pages is known only now
		c.Pages[n].Ops = append(c.Pages[n].Ops, Op{T: "text", X: 196, Y: 290, S: 7, A: "r", C: "#6d7a7d", V: fmt.Sprintf("%s · Page %d of %d", v.Number, n+1, len(c.Pages))})
	}
	return c.Sheet
}

type inv struct {
	*canvas
	v        *app.InvoiceDoc
	status   string
	revision int
}

const grey = "#5b6b6f"

// ── What an invoice says, the same in every layout ──────────────────────────

func (i *inv) title(plain string) string {
	if i.v.GST != nil {
		return "TAX INVOICE"
	}
	return plain
}

// mark is what makes a draft or cancelled copy impossible to pass off as real.
func (i *inv) mark() string {
	switch i.status {
	case "draft":
		return "DRAFT - NOT A FINAL BILL"
	case "cancelled":
		return "CANCELLED"
	}
	return ""
}

// stamp prints the mark across the top edge of every page.
func (i *inv) stamp(c *canvas) {
	if m := i.mark(); m != "" {
		c.box(0, 0, pageW, 6.5, 0, "#b93227", "")
		c.text(pageW/2, 4.5, m, look{size: 8, bold: true, color: "#ffffff", align: "c"})
	}
}

func prefix(p, s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return p + s
}

func join(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// gstin is shown only on GST invoices, like the tax itself.
func (i *inv) gstin(no string) string {
	if i.v.GST == nil {
		return ""
	}
	return prefix("GSTIN: ", no)
}

func (i *inv) contact() string {
	return join("  ·  ", prefix("Phone: ", i.v.Business.Phone), i.v.Business.Email)
}

func (i *inv) guests() string {
	if i.v.Event.Guests > 0 {
		return fmt.Sprintf("%d guests", i.v.Event.Guests)
	}
	return ""
}

type item struct {
	name, unit, qty, rate, amount string
	note                          bool // part of a package: no price of its own
}

func (i *inv) items() (out []item) {
	v := i.v
	if v.Pricing == "agreed" {
		out = append(out, item{name: "Catering service (package)", qty: "1", rate: num(v.Subtotal), amount: num(v.Subtotal)})
	}
	for _, l := range v.Lines {
		x := item{name: l.Name, unit: l.Unit, qty: l.Quantity.String()}
		if x.unit == "piece" {
			x.unit = "pcs"
		}
		if v.Pricing == "agreed" {
			x.note = true
		} else {
			x.rate, x.amount = num(l.UnitPrice), num(l.Total)
		}
		out = append(out, x)
	}
	return out
}

type sum struct {
	label  string
	amount decimal.Decimal
}

func (i *inv) subtotal() string {
	if i.v.Pricing == "agreed" {
		return "Agreed price"
	}
	return "Subtotal"
}

// sums runs from the subtotal to just before the total.
func (i *inv) sums() (out []sum) {
	v := i.v
	if v.GST == nil || !v.GST.Taxable.Equal(v.Subtotal) { // else the next line says the same
		out = append(out, sum{i.subtotal(), v.Subtotal})
	}
	if !v.Additional.IsZero() {
		out = append(out, sum{"Additional charges", v.Additional})
	}
	if !v.Discount.IsZero() {
		out = append(out, sum{"Discount", v.Discount.Neg()})
	}
	if v.GST != nil {
		out = append(out, sum{"Taxable value", v.GST.Taxable})
		out = append(out, i.taxes()...)
	}
	return out
}

func (i *inv) taxes() []sum {
	g := i.v.GST
	half := g.Rate.Div(decimal.NewFromInt(2)).String()
	if g.IGST.IsZero() {
		return []sum{{"CGST " + half + "%", g.CGST}, {g.StateLabel + " " + half + "%", g.SGST}}
	}
	return []sum{{"IGST " + g.Rate.String() + "%", g.IGST}}
}

func (i *inv) paid() (out []sum) {
	v := i.v
	for _, s := range []sum{{"Advance paid", v.Advances.Neg()}, {"Other payments", v.OtherPayments.Neg()}, {"Refunded", v.Refunds}} {
		if !s.amount.IsZero() {
			out = append(out, s)
		}
	}
	return out
}

func (i *inv) balance() sum {
	if i.v.Balance.IsNegative() {
		return sum{"Refund due", i.v.Balance.Neg()}
	}
	return sum{"Balance due", i.v.Balance}
}

func (i *inv) gstLine() string {
	g := i.v.GST
	if g == nil {
		return ""
	}
	s := "SAC " + g.SAC + "  ·  Place of supply: " + g.Place + "  ·  Reverse charge: No"
	if g.Inclusive {
		s += "  ·  Prices include GST"
	}
	return s
}

func (i *inv) notes() [][2]string {
	var out [][2]string
	for _, t := range [][2]string{{"Payment details", i.v.PaymentDetails}, {"Payment terms", i.v.Terms}, {"Notes", i.v.Notes}} {
		if strings.TrimSpace(t[1]) != "" {
			out = append(out, t)
		}
	}
	return out
}

// num is an amount without the ₹ sign, for columns that already say rupees.
func num(v decimal.Decimal) string { return strings.Replace(Money(v), "₹", "", 1) }

// ── Shared pieces ───────────────────────────────────────────────────────────

// party writes a heading, a name in bold and the lines under it.
func (i *inv) party(x, y, w float64, head, name string, lines ...string) float64 {
	i.text(x, y+2.6, head, look{size: 7.5, color: grey})
	y = i.para(x, y+4.6, w, name, look{size: 10.5, bold: true})
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			y = i.para(x, y+0.4, w, l, look{size: 8.5, color: "#33454a"})
		}
	}
	return y
}

type col struct {
	head  string
	x, w  float64
	align string // "" left, "r", "c"
}

func (i *inv) cell(k col, y float64, s string, l look) {
	const pad = 2
	l.align = k.align
	switch k.align {
	case "r":
		i.shrink(k.x+k.w-pad, y, k.w-2*pad, s, l)
	case "c":
		i.shrink(k.x+k.w/2, y, k.w-2*pad, s, l)
	default:
		i.fit(k.x+pad, y, k.w-2*pad, s, l)
	}
}

func (i *inv) signature(x, w float64) {
	i.need(27)
	y := i.y
	i.fit(x+w/2, y+3, w, "For "+i.v.Business.Name, look{size: 8.5, bold: true, align: "c"})
	i.line(x+6, y+18, w-12, 0, "#9aa8ab")
	i.fit(x+w/2, y+22, w, join(", ", i.v.Signatory, "Authorised signatory"), look{size: 7.5, color: grey, align: "c"})
}

// closing writes notes on the left and the signature on the right.
func (i *inv) closing(x, w float64) {
	left := w - 74
	y := i.y
	height := 0.0
	for _, n := range i.notes() {
		height += 6 + float64(len(i.wrap(n[1], left, look{size: 8.5})))*lead(8.5)
	}
	if height > 60 { // long terms go across the page, with the signature after them
		left = w
	}
	start := len(i.Pages)
	for _, n := range i.notes() {
		i.need(12)
		i.text(x, i.y+3, n[0], look{size: 7.5, color: grey})
		i.y += 4.6
		for _, t := range i.wrap(n[1], left, look{size: 8.5}) {
			i.need(lead(8.5))
			i.text(x, i.y+3, t, look{size: 8.5})
			i.y += lead(8.5)
		}
		i.y += 2
	}
	end := i.y
	if left < w && len(i.Pages) == start {
		i.y = y
	}
	i.signature(x+w-66, 66)
	i.y = max(end, i.y+24)
	if f := i.v.Footer; strings.TrimSpace(f) != "" {
		i.need(8)
		for _, t := range i.wrap(f, w, look{size: 8.5}) {
			i.text(x+w/2, i.y+5, t, look{size: 8.5, color: grey, align: "c"})
			i.y += lead(8.5)
		}
	}
}

func (i *inv) inWords(x, w float64) {
	i.y = i.para(x, i.y, w, InWords(i.v.Total), look{size: 8.5, bold: true})
}

// totals is a right-hand column of figures; returns where it ends.
func (i *inv) totals(x, w float64, accent, onAccent string) {
	y := i.y
	row := func(s sum, l look, h float64) {
		i.text(x+3, y+h-1.8, s.label, l)
		l.align = "r"
		i.shrink(x+w-3, y+h-1.8, w-38, Money(s.amount), l)
		y += h
	}
	for _, s := range i.sums() {
		row(s, look{size: 8.8, color: "#33454a"}, 5.6)
	}
	i.line(x, y+1, w, 0, "#b9c4c6")
	y += 1.5
	row(sum{"Total", i.v.Total}, look{size: 11.5, bold: true}, 7.5)
	for _, s := range i.paid() {
		row(s, look{size: 8.8, color: "#33454a"}, 5.6)
	}
	y += 1.5
	if accent != "" {
		i.box(x, y, w, 9.5, 1.5, accent, "")
	} else {
		i.line(x, y, w, 0, "#1b2426")
	}
	y += 1
	row(i.balance(), look{size: 10.5, bold: true, color: onAccent}, 7.5)
	i.y = y + 1
}

func (i *inv) totalsHeight() float64 {
	return 5.6*float64(len(i.sums())+len(i.paid())) + 22
}

// ── Modern: a band of colour, open rows ─────────────────────────────────────

func (i *inv) modern() {
	const brand, soft, x, w = "#14424a", "#eef4f5", 14.0, 182.0
	v := i.v
	i.each = i.stamp
	cols := []col{{"#", x, 10, ""}, {"Item", x + 10, 82, ""}, {"Qty", x + 92, 32, "r"}, {"Rate (₹)", x + 124, 26, "r"}, {"Amount (₹)", x + 150, 32, "r"}}
	head := func() {
		i.box(x, i.y, w, 8, 1.5, brand, "")
		for _, k := range cols {
			i.cell(k, i.y+5.3, k.head, look{size: 8, bold: true, color: "#ffffff"})
		}
		i.y += 8.5
	}
	table := false
	i.next = func(int) {
		i.fit(x, 15, 110, v.Business.Name, look{size: 10, bold: true})
		i.text(x+w, 15, i.title("INVOICE")+" "+v.Number, look{size: 9, color: grey, align: "r"})
		i.y = 20
		if table {
			head()
		}
	}
	i.page()

	// The band grows with the address.
	top, tx, tw := 0.0, x, 104.0
	if i.mark() != "" {
		top = 6.5
	}
	if i.logo != nil {
		tx, tw = x+27, 80
	}
	small := look{size: 8.3, color: "#d5e4e7"}
	name := look{size: 16, bold: true, color: "#ffffff"}
	for name.size > 11 && len(i.wrap(v.Business.Name, tw, name)) > 1 {
		name.size -= 0.5
	}
	h := 7 + float64(len(i.wrap(v.Business.Name, tw, name)))*lead(name.size) + 1.5
	lines := []string{v.Business.Address, i.contact(), i.gstin(v.Business.TaxID)}
	for _, l := range lines {
		h += float64(len(i.wrap(l, tw, small))) * lead(small.size)
	}
	h = max(h+6, 36)
	i.box(0, top, pageW, h, 0, brand, "")
	if i.logo != nil {
		i.box(x, top+6.5, 23, 23, 2.5, "#ffffff", "")
		i.logoIn(x+1.5, top+8, 20, 20, 0.5)
	}
	y := i.para(tx, top+7, tw, v.Business.Name, name) + 1.5
	for _, l := range lines {
		y = i.para(tx, y, tw, l, small)
	}
	i.text(x+w, top+13, i.title("INVOICE"), look{size: 15, bold: true, color: "#ffffff", align: "r"})
	i.text(x+w, top+20, v.Number, look{size: 10.5, bold: true, color: "#f2c06b", align: "r"})
	i.text(x+w, top+25.5, v.InvoiceDate.Format("2 January 2006"), look{size: 9, color: "#ffffff", align: "r"})
	if i.revision > 1 {
		i.text(x+w, top+30.5, fmt.Sprintf("Version %d", i.revision), look{size: 7.5, color: "#d5e4e7", align: "r"})
	}
	i.y = top + h + 6

	y = i.y
	a := i.party(x, y, 86, "BILLED TO", v.Customer.Name, v.Customer.Address, join("  ·  ", v.Customer.Phone, v.Customer.Email), i.gstin(v.Customer.TaxID))
	b := i.party(x+96, y, 86, "EVENT", v.Event.Name, v.Event.Date.Format("Monday, 2 January 2006"), prefix("Venue: ", v.Event.Location), i.guests())
	i.y = max(a, b) + 5
	if g := i.gstLine(); g != "" {
		i.box(x, i.y, w, 7, 1.5, soft, "")
		i.fit(x+3, i.y+4.6, w-6, g, look{size: 8, color: "#33454a"})
		i.y += 10
	}
	head()
	table = true
	for n, it := range i.items() {
		ls := i.wrap(it.name, 78, look{size: 9})
		h := max(7, float64(len(ls))*lead(9)+2.6)
		i.need(h)
		if n%2 == 1 {
			i.box(x, i.y, w, h, 0, "#f6f9f9", "")
		}
		l := look{size: 9}
		if it.note {
			l.color = "#33454a"
		}
		i.cell(cols[0], i.y+4.7, fmt.Sprint(n+1), look{size: 8, color: grey})
		i.para(cols[1].x+2, i.y+1.5, 78, it.name, l)
		i.cell(cols[2], i.y+4.7, join(" ", it.qty, it.unit), l)
		i.cell(cols[3], i.y+4.7, it.rate, l)
		i.cell(cols[4], i.y+4.7, it.amount, look{size: 9, bold: true})
		i.y += h
	}
	table = false
	i.line(x, i.y+1, w, 0, "#b9c4c6")
	i.y += 4
	i.need(i.totalsHeight())
	y = i.y
	i.text(x, y+3, "Amount in words", look{size: 7.5, color: grey})
	i.para(x, y+4.6, 92, InWords(v.Total), look{size: 8.8, bold: true})
	i.totals(x+106, 76, brand, "#ffffff")
	i.y += 7
	i.closing(x, w)
}

// ── Classic: the printed bill book ──────────────────────────────────────────

func (i *inv) classic() {
	const x, w, ink = 16.0, 178.0, "#1d2b4f"
	v := i.v
	i.ink = ink
	i.each = i.stamp
	i.bottom = 270
	cols := []col{{"No.", x, 13, "c"}, {"Particulars", x + 13, 77, ""}, {"Qty", x + 90, 26, "r"}, {"Rate (₹)", x + 116, 28, "r"}, {"Amount (₹)", x + 144, 34, "r"}}
	from := 0.0
	grid := func() { // the vertical rules, once the height is known
		i.box(x, from, w, i.y-from, 0, "", ink)
		for _, k := range cols[1:] {
			i.line(k.x, from, 0, i.y-from, ink)
		}
	}
	row := func(h float64, l look, cells ...string) {
		for n, s := range cells {
			i.cell(cols[n], i.y+h-2.3, s, l)
		}
		i.y += h
		i.line(x, i.y, w, 0, ink)
	}
	head := func() {
		from = i.y
		i.box(x, i.y, w, 7.5, 0, "#e8ecf5", "")
		row(7.5, look{size: 8.8, bold: true}, "No.", "Particulars", "Qty", "Rate (₹)", "Amount (₹)")
	}
	i.next = func(int) {
		i.fit(x, 15, 110, v.Business.Name, look{size: 10, bold: true})
		i.text(x+w, 15, "Bill No. "+v.Number, look{size: 9, align: "r"})
		i.y = 19
	}
	i.page()
	i.y = 11
	if i.logo != nil {
		i.logoIn(x, i.y, 28, 20, 0)
	}
	mid := x + w/2
	centre := func(s string, l look, wide float64) {
		l.align = "c"
		for _, t := range i.wrap(s, wide, l) {
			i.text(mid, i.y+l.size*ptMM, t, l)
			i.y += lead(l.size)
		}
	}
	side := w - 62.0 // clear of the logo
	centre(v.Business.Name, look{size: 17, bold: true}, side)
	centre(v.Business.Address, look{size: 8.8}, side)
	centre(i.contact(), look{size: 8.8}, side)
	centre(i.gstin(v.Business.TaxID), look{size: 8.8, bold: true}, side)
	i.y = max(i.y, 31) + 2
	title := i.title("CASH / CREDIT BILL")
	tw := i.width(title, 10.5, true) + 12
	i.box(mid-tw/2, i.y, tw, 7, 3.5, ink, "")
	i.text(mid, i.y+4.9, title, look{size: 10.5, bold: true, color: "#ffffff", align: "c"})
	i.y += 10

	i.text(x, i.y+4, "Bill No.", look{size: 9})
	i.text(x+14, i.y+4, v.Number, look{size: 11, bold: true, color: "#b93227"})
	i.text(x+w, i.y+4, "Date: "+v.InvoiceDate.Format("02-01-2006"), look{size: 10, bold: true, align: "r"})
	i.y += 7.5
	from = i.y
	fact := func(k, s string) {
		if strings.TrimSpace(s) == "" {
			return
		}
		i.text(x+3, i.y+4.7, k, look{size: 8.8})
		ls := i.wrap(s, w-40, look{size: 9.3, bold: true})
		for n, t := range ls {
			i.text(x+36, i.y+4.7+float64(n)*lead(9.3), t, look{size: 9.3, bold: true})
		}
		i.y += 6.8 + float64(len(ls)-1)*lead(9.3)
		i.line(x, i.y, w, 0, ink)
	}
	fact("M/s.", join(", ", v.Customer.Name, v.Customer.Address))
	fact("Phone", v.Customer.Phone)
	if v.GST != nil {
		fact("Customer GSTIN", v.Customer.TaxID)
	}
	fact("Function", join("  ·  ", v.Event.Name, i.guests()))
	fact("Function site", v.Event.Location)
	fact("Function date", v.Event.Date.Format("02-01-2006 (Monday)"))
	if v.GST != nil {
		fact("SAC / Supply", v.GST.SAC+"  ·  "+v.GST.Place+"  ·  Reverse charge: No")
	}
	i.box(x, from, w, i.y-from, 0, "", ink)
	i.y += 3
	head()
	more := func(h float64) {
		if i.y+h > i.bottom {
			grid()
			i.page()
			head()
		}
	}
	rows := 0
	for n, it := range i.items() {
		ls := i.wrap(it.name, 73, look{size: 9.3})
		h := 7 + float64(len(ls)-1)*lead(9.3)
		more(h)
		i.cell(cols[0], i.y+4.7, fmt.Sprint(n+1), look{size: 9})
		for k, t := range ls {
			i.text(cols[1].x+2, i.y+4.7+float64(k)*lead(9.3), t, look{size: 9.3})
		}
		q := it.qty
		if it.unit != "" && it.unit != "pcs" {
			q += " " + it.unit
		}
		for k, s := range []string{q, it.rate, it.amount} {
			i.cell(cols[k+2], i.y+4.7, s, look{size: 9.3})
		}
		i.y += h
		i.line(x, i.y, w, 0, ink)
		rows++
	}
	for ; rows < 10 && i.y < 175; rows++ { // looks like the bill book even with one line
		row(7, look{size: 9})
	}
	grid()
	// The totals sit in the last two columns, as on the printed bill.
	sums := append(i.sums(), sum{"Total", v.Total})
	if len(sums) == 2 {
		sums = sums[1:] // nothing between the items and the total
	}
	total := len(sums) - 1
	sums = append(sums, i.paid()...)
	if len(sums) > total+1 || !v.Balance.Equal(v.Total) {
		sums = append(sums, i.balance())
	}
	h := 7 * float64(len(sums))
	if i.need(h + 2) {
		from = i.y
		i.line(x, i.y, w, 0, ink)
	}
	from = i.y
	for n, s := range sums {
		l := look{size: 9.3}
		if n == total || n == len(sums)-1 {
			l = look{size: 11, bold: true}
		}
		l.align = "r"
		i.text(cols[4].x-3, i.y+4.9, s.label, l)
		i.shrink(x+w-2, i.y+4.9, 30, Money(s.amount), l)
		i.y += 7
		i.line(cols[4].x, i.y, cols[4].w, 0, ink)
	}
	i.box(x, from, w, i.y-from, 0, "", ink)
	i.line(cols[4].x, from, 0, i.y-from, ink)
	i.para(x+3, from+2, 80, InWords(v.Total), look{size: 8.5, bold: true})
	i.y += 5
	i.closing(x, w)
}

// ── Detailed: everything in ruled boxes, as accountants like it ─────────────

func (i *inv) detailed() {
	const x, w, ink = 12.0, 186.0, "#40484a"
	v := i.v
	i.each = i.stamp
	i.bottom = 280
	i.next = func(int) {
		i.fit(x, 14, 110, v.Business.Name, look{size: 9.5, bold: true})
		i.text(x+w, 14, i.title("INVOICE")+" "+v.Number+" (continued)", look{size: 8.5, align: "r"})
		i.y = 18
	}
	i.page()
	i.text(pageW/2, 14, i.title("INVOICE"), look{size: 13, bold: true, align: "c"})
	i.y = 18
	half := w / 2
	top := i.y

	// Seller and buyer on the left, facts on the right.
	tx, tw := x+3, half-6
	if i.logo != nil {
		used := i.logoIn(x+3, i.y+3, 24, 18, 0)
		tx, tw = tx+used+3, tw-used-3
	}
	y := i.para(tx, i.y+3, tw, v.Business.Name, look{size: 12, bold: true})
	state := ""
	if v.GST != nil && len(v.Business.TaxID) > 2 {
		state = "State: " + finance.StateName(v.Business.TaxID[:2]) + ", Code: " + v.Business.TaxID[:2]
	}
	for _, l := range []string{v.Business.Address, prefix("Phone: ", v.Business.Phone), prefix("Email: ", v.Business.Email), i.gstin(v.Business.TaxID), state} {
		y = i.para(tx, y, tw, l, look{size: 8.3})
	}
	y = max(y, i.y+22) + 2
	mid := y
	y = i.party(x+3, y+1.5, half-6, "Buyer (billed to)", v.Customer.Name, v.Customer.Address, prefix("Phone: ", v.Customer.Phone), prefix("Email: ", v.Customer.Email), i.gstin(v.Customer.TaxID)) + 3

	facts := [][2]string{{"Invoice no.", v.Number}, {"Invoice date", v.InvoiceDate.Format("2 Jan 2006")}, {"Event", v.Event.Name}, {"Event date", v.Event.Date.Format("2 Jan 2006")}}
	if i.guests() != "" {
		facts = append(facts, [2]string{"Guests", fmt.Sprint(v.Event.Guests)})
	}
	if i.revision > 1 {
		facts = append(facts, [2]string{"Version", fmt.Sprint(i.revision)})
	}
	if v.GST != nil {
		facts = append(facts, [2]string{"Place of supply", v.GST.Place}, [2]string{"Reverse charge", "No"})
	}
	fy := i.y
	for n := 0; n < len(facts); n += 2 {
		h := 0.0
		for k := range 2 {
			if n+k < len(facts) {
				h = max(h, float64(len(i.wrap(facts[n+k][1], half/2-6, look{size: 9, bold: true}))))
			}
		}
		h = 6 + h*lead(9) + 1
		for k := range 2 {
			if n+k < len(facts) {
				fx := x + half + float64(k)*half/2
				i.text(fx+3, fy+4, facts[n+k][0], look{size: 7.3, color: grey})
				i.para(fx+3, fy+5.2, half/2-6, facts[n+k][1], look{size: 9, bold: true})
			}
		}
		i.line(x+half+half/2, fy, 0, h, ink)
		fy += h
		i.line(x+half, fy, half, 0, ink)
	}
	i.text(x+half+3, fy+4, "Venue", look{size: 7.3, color: grey})
	venue := v.Event.Location
	if strings.TrimSpace(venue) == "" {
		venue = "-"
	}
	fy = i.para(x+half+3, fy+5.2, half-6, venue, look{size: 9, bold: true}) + 2
	i.y = max(y, fy)
	i.box(x, top, w, i.y-top, 0, "", ink)
	i.line(x+half, top, 0, i.y-top, ink)
	i.line(x, mid, half, 0, ink)

	cols := []col{{"No.", x, 11, "c"}, {"Description of service", x + 11, 73, ""}, {"SAC", x + 84, 19, "c"}, {"Qty", x + 103, 19, "r"}, {"Unit", x + 122, 15, "c"}, {"Rate (₹)", x + 137, 22, "r"}, {"Amount (₹)", x + 159, 27, "r"}}
	sac := ""
	if v.GST != nil {
		sac = v.GST.SAC
	} else { // no code to show, so its room goes to the description
		cols[1].w += cols[2].w
		cols[2].w = 0
	}
	from := 0.0
	head := func() {
		from = i.y
		i.box(x, i.y, w, 7, 0, "#eceff0", "")
		for _, k := range cols {
			if k.w > 0 {
				i.cell(k, i.y+4.7, k.head, look{size: 8, bold: true})
			}
		}
		i.y += 7
		i.line(x, i.y, w, 0, ink)
	}
	grid := func() {
		i.box(x, from, w, i.y-from, 0, "", ink)
		for _, k := range cols[1:] {
			if k.w > 0 {
				i.line(k.x, from, 0, i.y-from, ink)
			}
		}
	}
	head()
	for n, it := range i.items() {
		ls := i.wrap(it.name, cols[1].w-4, look{size: 8.8})
		h := 6.2 + float64(len(ls)-1)*lead(8.8)
		if i.y+h > i.bottom {
			grid()
			i.page()
			head()
		}
		l := look{size: 8.8}
		i.cell(cols[0], i.y+4.4, fmt.Sprint(n+1), l)
		for k, t := range ls {
			i.text(cols[1].x+2, i.y+4.4+float64(k)*lead(8.8), t, l)
		}
		if !it.note && sac != "" {
			i.cell(cols[2], i.y+4.4, sac, l)
		}
		for k, s := range []string{it.qty, it.unit, it.rate, it.amount} {
			i.cell(cols[k+3], i.y+4.4, s, l)
		}
		i.y += h
	}
	i.y += 2
	grid()

	sums := append(i.sums(), sum{"Total", v.Total})
	total := len(sums) - 1
	sums = append(append(sums, i.paid()...), i.balance())
	h := 5.8*float64(len(sums)) + 1.5
	i.need(max(h, 20))
	from = i.y
	for n, s := range sums {
		l := look{size: 8.8, align: "r"}
		if n == total || n == len(sums)-1 {
			l.size, l.bold = 10, true
			i.line(x+half+16, i.y+0.4, half-16, 0, ink)
		}
		i.text(x+w-42, i.y+4.6, s.label, l)
		i.shrink(x+w-2, i.y+4.6, 36, Money(s.amount), l)
		i.y += 5.8
	}
	i.y += 1.5
	i.box(x, from, w, i.y-from, 0, "", ink)
	i.line(x+half+16, from, 0, i.y-from, ink)
	i.text(x+3, from+4, "Amount chargeable (in words)", look{size: 7.3, color: grey})
	i.para(x+3, from+5.4, half+8, InWords(v.Total), look{size: 8.8, bold: true})

	if g := v.GST; g != nil { // tax summary, as filed
		ts := i.taxes()
		i.need(24)
		i.y += 3
		from = i.y
		type part struct{ head, val string }
		parts := []part{{"SAC", g.SAC}, {"Taxable value", num(g.Taxable)}}
		for _, t := range ts {
			parts = append(parts, part{t.label, num(t.amount)})
		}
		parts = append(parts, part{"Total tax", num(g.Total)})
		cw := w / float64(len(parts))
		i.box(x, i.y, w, 6.2, 0, "#eceff0", "")
		for n, p := range parts {
			k := col{x: x + float64(n)*cw, w: cw, align: "c"}
			i.cell(k, i.y+4.3, p.head, look{size: 8, bold: true})
			i.cell(k, i.y+10.5, p.val, look{size: 8.8})
			if n > 0 {
				i.line(k.x, from, 0, 12.4, ink)
			}
		}
		i.line(x, i.y+6.2, w, 0, ink)
		i.box(x, i.y, w, 12.4, 0, "", ink)
		i.y += 14
		s := "Tax amount in words: " + InWords(g.Total)
		if g.Inclusive {
			s += "  (Prices above include GST.)"
		}
		i.y = i.para(x, i.y, w, s, look{size: 8, color: "#33454a"})
	}
	i.y += 4
	i.closing(x+2, w-4)
	i.need(5)
	i.text(pageW/2, 290, "We declare that this invoice shows the actual price of the services described.", look{size: 7, color: grey, align: "c"})
}

// ── Minimal: black on white, little ink ─────────────────────────────────────

func (i *inv) minimal() {
	const x, w, rule = 20.0, 170.0, "#c9cfd0"
	v := i.v
	i.ink = "#111111"
	i.each = i.stamp
	i.next = func(int) {
		i.text(x+w, 16, v.Number, look{size: 8.5, color: grey, align: "r"})
		i.y = 21
	}
	i.page()
	i.y = 18
	if i.logo != nil {
		i.logoIn(x+w-36, 17, 36, 18, 1)
	}
	i.y = i.para(x, i.y, 125, v.Business.Name, look{size: 15, bold: true}) + 1
	for _, l := range []string{v.Business.Address, i.contact(), i.gstin(v.Business.TaxID)} {
		i.y = i.para(x, i.y, 110, l, look{size: 8.5, color: "#444444"})
	}
	i.y = max(i.y, 37) + 10
	i.text(x, i.y+6, i.title("Invoice"), look{size: 20, bold: true})
	i.y += 13
	kv := func(kx float64, k, s string) {
		i.text(kx, i.y, k, look{size: 7.5, color: grey})
		i.fit(kx, i.y+5, w/4-3, s, look{size: 9.5, bold: true})
	}
	kv(x, "Number", v.Number)
	kv(x+w/4, "Date", v.InvoiceDate.Format("2 Jan 2006"))
	kv(x+w/2, "Event date", v.Event.Date.Format("2 Jan 2006"))
	kv(x+3*w/4, "Balance due", Money(v.Balance))
	i.y += 11
	i.line(x, i.y, w, 0, rule)
	i.y += 5
	y := i.y
	a := i.party(x, y, w/2-6, "To", v.Customer.Name, v.Customer.Address, join("  ·  ", v.Customer.Phone, v.Customer.Email), i.gstin(v.Customer.TaxID))
	b := i.party(x+w/2, y, w/2-2, "For", v.Event.Name, v.Event.Location, i.guests())
	i.y = max(a, b) + 6
	if g := i.gstLine(); g != "" {
		i.y = i.para(x, i.y, w, g, look{size: 8, color: "#444444"}) + 2
	}
	i.line(x, i.y, w, 0, "#111111")
	for _, it := range i.items() {
		ls := i.wrap(it.name, 88, look{size: 9.5})
		h := float64(len(ls))*lead(9.5) + 3.4
		i.need(h)
		i.para(x, i.y+1.9, 88, it.name, look{size: 9.5})
		detail := join(" ", it.qty, it.unit)
		if !it.note && v.Pricing != "agreed" {
			detail += " × ₹" + it.rate
		}
		if it.unit != "" {
			i.shrink(x+w-34, i.y+5.1, 44, detail, look{size: 8.3, color: grey, align: "r"})
		}
		if !it.note {
			i.shrink(x+w, i.y+5.1, 32, "₹"+it.amount, look{size: 9.5, align: "r"})
		}
		i.y += h
		i.line(x, i.y, w, 0, rule)
	}
	i.y += 3
	i.need(i.totalsHeight())
	y = i.y
	i.text(x, y+3, "Amount in words", look{size: 7.5, color: grey})
	i.para(x, y+4.6, 80, InWords(v.Total), look{size: 8.5})
	i.totals(x+w-76, 76, "", "")
	i.y += 8
	i.closing(x, w)
}

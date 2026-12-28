package pdf

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cateringapp/internal/app"
	"cateringapp/internal/finance"
	"cateringapp/internal/models"

	"github.com/shopspring/decimal"
)

var n = decimal.RequireFromString

func logoPNG(w, h int) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x-w/2)*(x-w/2)*h*h+(y-h/2)*(y-h/2)*w*w < w*w*h*h/4 {
				m.Set(x, y, color.NRGBA{200, 90, 30, 255})
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	return b.Bytes()
}

// The real handwritten bill: 33,900.
func bill() *app.InvoiceDoc {
	d := &app.InvoiceDoc{Number: "INV-2627-0012", InvoiceDate: models.NewDate(time.Date(2026, 4, 12, 0, 0, 0, 0, time.UTC)),
		Business: app.InvoiceParty{Name: "Sample Caterers", Address: "Door 12/345, Market Road\nPanavoor, Thiruvananthapuram, Kerala 695568", Phone: "90000 00000", Email: "hello@example.test", TaxID: "32AAPFU0939F1Z4"},
		Customer: app.InvoiceParty{Name: "Adhithi Caterers", Address: "Near Town Hall, Nedumangad, Kerala", Phone: "90000 11111"},
		Event:    app.InvoiceEvent{Name: "Wedding", Date: models.NewDate(time.Date(2026, 4, 11, 0, 0, 0, 0, time.UTC)), Location: "Ranganath Auditorium, Panavoor", Guests: 800},
		Pricing:  "items", Terms: "Balance due within 7 days of the event.", Footer: "Thank you for your business."}
	for _, l := range [][3]string{{"Setting Charge", "2", "600"}, {"Counter Setting Table", "30", "70"}, {"Premium Counter", "13", "1500"}, {"Chair Cover", "150", "10"},
		{"Paper Roll / Colour Roll", "1", "300"}, {"Plate Rack", "800", "4"}, {"Chafing Dish Gold", "16", "200"}, {"Waste Stand", "6", "50"}, {"Transportation", "2", "1300"}} {
		x := app.InvoiceLine{Name: l[0], Unit: "piece", Quantity: n(l[1]), UnitPrice: n(l[2])}
		x.Total = x.Quantity.Mul(x.UnitPrice)
		d.Lines, d.Subtotal = append(d.Lines, x), d.Subtotal.Add(x.Total)
	}
	d.Total, d.Balance = d.Subtotal, d.Subtotal
	return d
}

func withGST(d *app.InvoiceDoc, inter bool) *app.InvoiceDoc {
	t := finance.GST{Rate: n("5"), Interstate: inter}.Split(d.Total, false)
	d.GST = &app.InvoiceGST{Tax: t, Rate: n("5"), SAC: "996334", Place: "32-Kerala", StateLabel: "SGST"}
	d.Customer.TaxID = "27AAPFU0939F1ZV"
	d.Total = t.Taxable.Add(t.Total)
	d.Advances = n("10000")
	d.Balance = d.Total.Sub(d.Advances)
	d.PaymentDetails, d.Signatory = "Account 000000000000, IFSC TEST0000000\nUPI: sample@upi", "Partner Name"
	return d
}

func cases() map[string]*app.InvoiceDoc {
	long := withGST(bill(), true)
	long.Lines = nil
	for i := range 45 {
		long.Lines = append(long.Lines, app.InvoiceLine{Name: fmt.Sprintf("Item %d", i+1), Unit: "plate", Quantity: n("12345.125"), UnitPrice: n("98765.43"), Total: n("1219269921.12")})
	}
	long.Lines[20].Name = strings.Repeat("A very long description of a dish ", 8)
	long.Lines[21].Name = strings.Repeat("W", 118)
	long.Business.Name = "Sree Lakshmi Narayana Traditional Sadya Catering Services and Event Management Private Limited"
	long.Business.Address = strings.Repeat("Fourth floor, Long Building Name, Some Road, ", 6)
	long.Customer.Name, long.Customer.Address = strings.Repeat("Customer Name ", 8), strings.Repeat("Address line, ", 30)
	long.Event.Location = strings.Repeat("Venue place, ", 20)
	long.Terms, long.Notes = strings.Repeat("Some payment term that goes on. ", 25), strings.Repeat("A note. ", 60)
	long.Subtotal, long.Total, long.Discount, long.Additional = n("98765432109.12"), n("98765432109.12"), n("1000"), n("500")
	pack := withGST(bill(), false)
	pack.Pricing = "agreed"
	bare := bill()
	bare.Business = app.InvoiceParty{Name: "B"}
	bare.Customer, bare.Event = app.InvoiceParty{Name: "C"}, app.InvoiceEvent{Name: "E", Date: bare.InvoiceDate}
	bare.Lines, bare.Pricing, bare.Terms, bare.Footer = nil, "agreed", "", ""
	return map[string]*app.InvoiceDoc{"bill": bill(), "gst": withGST(bill(), false), "long": long, "package": pack, "bare": bare}
}

// In every layout, whatever the text: nothing is missing, runs off the page or
// is written over the page's foot.
func TestLayouts(t *testing.T) {
	out := os.Getenv("PDF_OUT")
	for name, d := range cases() {
		for _, l := range app.InvoiceLayouts {
			for _, logo := range [][]byte{nil, logoPNG(300, 120)} {
				id := fmt.Sprintf("%s-%s-%v", name, l, logo != nil)
				c := newCanvas("", nil)
				status := "issued"
				if name == "package" {
					status = "draft"
				}
				s := Invoice(d, status, 2, app.Look{Layout: l, Logo: logo})
				var all []string
				for p, pg := range s.Pages {
					for _, o := range pg.Ops {
						x, w := o.X, o.W
						if o.T == "text" {
							w = c.width(o.V, o.S, o.B)
							switch o.A {
							case "r":
								x -= w
							case "c":
								x -= w / 2
							}
							all = append(all, o.V)
							if o.S < 5 {
								t.Errorf("%s: %q is too small to read", id, o.V)
							}
						}
						if x < -0.01 || x+w > pageW+0.01 || o.Y < 0 || o.Y+o.H > 291 {
							t.Errorf("%s page %d: outside the page: %+v", id, p+1, o)
						}
					}
				}
				text := strings.Join(all, " ")
				must := []string{d.Number, Money(d.Total), "Authorised signatory", "Rupees "}
				if name != "long" { // long names wrap over several lines
					must = append(must, d.Business.Name, d.Customer.Name, d.Event.Name, clean(d.Event.Location))
					for _, x := range strings.Split(d.Business.Address, "\n") {
						must = append(must, x)
					}
					must = append(must, d.Business.Phone, d.Customer.Address)
				}
				for _, x := range d.Lines {
					if len(x.Name) < 40 {
						must = append(must, x.Name)
					}
				}
				if d.GST != nil {
					must = append(must, "TAX INVOICE", "GSTIN: "+d.Business.TaxID, d.Customer.TaxID, d.GST.SAC, d.GST.Place, "Reverse charge", Money(d.GST.Taxable))
					for _, x := range []decimal.Decimal{d.GST.CGST, d.GST.IGST} {
						if !x.IsZero() {
							must = append(must, Money(x))
						}
					}
				} else if strings.Contains(text, "GST") || strings.Contains(text, "TAX") {
					t.Errorf("%s: mentions GST", id)
				}
				if status == "draft" {
					must = append(must, "DRAFT")
				}
				for _, m := range must {
					if !strings.Contains(text, m) {
						t.Errorf("%s: %q is missing", id, m)
					}
				}
				b, err := s.PDF(logo)
				if err != nil || !bytes.HasPrefix(b, []byte("%PDF")) {
					t.Fatalf("%s: %v", id, err)
				}
				if out != "" {
					_ = os.WriteFile(filepath.Join(out, id+".pdf"), b, 0o600)
				}
			}
		}
	}
}

func TestBrokenLogoDoesNotStopAnInvoice(t *testing.T) {
	bad := []byte("not a picture")
	if _, err := Invoice(bill(), "issued", 1, app.Look{Layout: "modern", Logo: bad}).PDF(bad); err != nil {
		t.Fatal(err)
	}
}

func TestIndianScriptIsReported(t *testing.T) {
	d := bill()
	if Invoice(d, "issued", 1, app.Look{Layout: "modern"}).Unprintable {
		t.Error("English reported as unprintable")
	}
	d.Customer.Name = "അദിതി"
	if !Invoice(d, "issued", 1, app.Look{Layout: "modern"}).Unprintable {
		t.Error("Malayalam not reported")
	}
}

func TestInWords(t *testing.T) {
	for v, w := range map[string]string{"33900": "Rupees Thirty Three Thousand Nine Hundred Only", "0": "Rupees Zero Only", "100000": "Rupees One Lakh Only",
		"12345678.05":    "Rupees One Crore Twenty Three Lakh Forty Five Thousand Six Hundred Seventy Eight and Five Paise Only",
		"98765432109.12": "Rupees Nine Thousand Eight Hundred Seventy Six Crore Fifty Four Lakh Thirty Two Thousand One Hundred Nine and Twelve Paise Only"} {
		if g := InWords(n(v)); g != w {
			t.Errorf("%s: %s", v, g)
		}
	}
}

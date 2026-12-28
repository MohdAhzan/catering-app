package httpapi

import (
	"bytes"
	"strings"
	"testing"
)

const keralaGSTIN = "32AAPFU0939F1Z4"

func (c *client) gst(on bool, extra obj) obj {
	c.e.t.Helper()
	b := obj{"enabled": on, "gstin": keralaGSTIN, "rate": "5", "inclusive": false, "sac": "996334"}
	for k, v := range extra {
		b[k] = v
	}
	return c.ok("PUT", "/settings/gst", b)
}

func TestGSTSettings(t *testing.T) {
	_, p := setup(t)
	want(t, p.ok("GET", "/lookups", nil), "gst.enabled", false)
	base := obj{"enabled": true, "gstin": keralaGSTIN, "rate": "5", "sac": "996334"}
	for k, bad := range map[string][]string{"gstin": {"", "32AAPFU0939F1Z5", "hello"}, "rate": {"0", "-5", "41", "5.555"}, "sac": {"", "abc", "123"}} {
		for _, v := range bad {
			b := obj{}
			for x, y := range base {
				b[x] = y
			}
			b[k] = v
			p.fails(422, "PUT", "/settings/gst", b)
		}
	}
	p.user("Admin B", "admin").fails(403, "PUT", "/settings/gst", base)
	want(t, p.gst(true, obj{"gstin": " 32aapfu0939f1z4 "}), "tax_id", keralaGSTIN)

	// The older app saves business settings without knowing about GST.
	old := obj{"business_name": "X", "timezone": "Asia/Kolkata", "invoice_prefix": "INV", "tax_id": keralaGSTIN}
	want(t, p.ok("PUT", "/settings", old), "gst_enabled", true)
	old["tax_id"] = ""
	p.fails(422, "PUT", "/settings", old) // GST needs a GSTIN
	old["tax_id"], old["invoice_prefix"] = keralaGSTIN, "CATERING"
	p.fails(422, "PUT", "/settings", old) // over 16 characters
	want(t, p.gst(false, nil), "gst_enabled", false)
	p.ok("PUT", "/settings", old)
}

func TestGSTOnEventsInvoicesAndReports(t *testing.T) {
	e, p := setup(t)
	agreed := obj{"agreed_amount": "50000", "status": "in_progress"}
	before := p.event("Before", "2026-06-10", agreed)
	p.fails(422, "PUT", "/events/"+before, obj{"name": "Before", "event_date": "2026-06-10", "agreed_amount": "50000", "version": 1, "gst": obj{"enabled": true, "rate": "5"}})
	p.pay(before, "payment", "50000", "2026-06-10")

	p.gst(true, nil)
	// Turning GST on never changes what an existing customer owes.
	b := p.ok("GET", "/events/"+before, nil)
	want(t, b, "financials.total", "50000")
	want(t, b, "financials.payment_status", "fully_paid")
	want(t, b, "gst.enabled", false)

	// A new event follows the setting, even from the older app.
	id := p.event("After", "2026-06-11", agreed)
	path := "/events/" + id
	f := p.ok("GET", path, nil)
	want(t, f, "financials.net_revenue", "50000")
	want(t, f, "financials.cgst", "1250")
	want(t, f, "financials.sgst", "1250")
	want(t, f, "financials.total", "52500")
	want(t, f, "financials.outstanding", "52500")
	edit := func(version int, extra obj) obj {
		x := obj{"name": "After", "event_date": "2026-06-11", "agreed_amount": "50000", "version": version}
		for k, v := range extra {
			x[k] = v
		}
		return p.ok("PUT", path, x)
	}
	want(t, edit(1, nil), "financials.gst", "2500") // no gst sent: unchanged
	f = edit(2, obj{"gst": obj{"enabled": true, "rate": "5", "state": "33"}})
	want(t, f, "financials.igst", "2500")
	want(t, f, "financials.cgst", "0")
	f = edit(3, obj{"agreed_amount": "52500", "gst": obj{"enabled": true, "rate": "5", "inclusive": true}})
	want(t, f, "financials.net_revenue", "50000")
	want(t, f, "financials.total", "52500")
	want(t, edit(4, obj{"gst": obj{"enabled": false}}), "financials.total", "50000")
	p.fails(422, "PUT", path, obj{"name": "After", "event_date": "2026-06-11", "agreed_amount": "1", "version": 5, "gst": obj{"enabled": true, "rate": "5", "state": "77"}})
	edit(5, obj{"gst": obj{"enabled": true, "rate": "5"}})

	// Event managers without prices don't see GST and can't change it.
	m := p.user("Manager One", "sub_admin")
	mine := p.event("Managed", "2026-06-25", obj{"manager_id": m.id})
	if s := m.raw("GET", "/events/"+mine, nil).Body.String(); strings.Contains(s, `"gst"`) || strings.Contains(s, "financials") {
		t.Errorf("manager sees GST: %s", s)
	}

	// The invoice.
	cust := at(t, f, "customer_id").(string)
	p.fails(422, "PUT", "/customers/"+cust, obj{"name": "Buyer", "tax_id": "nope"})
	p.ok("PUT", "/customers/"+cust, obj{"name": "Buyer", "tax_id": "27AAPFU0939F1ZV"})
	want(t, p.ok("PUT", "/customers/"+cust, obj{"name": "Buyer"}), "tax_id", "27AAPFU0939F1ZV") // older app
	p.pay(id, "advance", "2500", "2026-06-01")
	inv := p.ok("POST", path+"/invoice", obj{})
	want(t, inv, "total", "52500")
	want(t, inv, "doc.balance", "50000")
	want(t, inv, "doc.gst.taxable", "50000")
	want(t, inv, "doc.gst.cgst", "1250")
	want(t, inv, "doc.gst.place_of_supply", "32-Kerala")
	want(t, inv, "doc.customer.tax_id", "27AAPFU0939F1ZV")
	ip := "/invoices/" + inv["id"].(string)
	p.ok("POST", ip+"/finalize", nil)
	if w := p.raw("GET", ip+"/pdf", nil); w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF")) {
		t.Errorf("pdf: %d", w.Code)
	}

	// Turning it off, or changing the rate, leaves the event and invoice alone.
	p.gst(false, obj{"rate": "18"})
	want(t, p.ok("GET", path, nil), "financials.total", "52500")
	v := p.ok("GET", ip, nil)
	want(t, v, "outdated", false)
	want(t, v, "doc.gst.rate", "5")
	want(t, p.ok("GET", "/events/"+p.event("Later", "2026-06-12", agreed), nil), "financials.total", "50000")
	p.gst(true, nil)

	// Reports: GST apart from profit, and paying it isn't a cost.
	p.status(before, "completed")
	p.status(id, "completed")
	var cat string
	e.s.DB.Raw("SELECT id FROM expense_categories WHERE report_group = 'gst'").Scan(&cat)
	p.ok("POST", "/expenses", obj{"category_id": cat, "amount": "2500", "expense_date": "2026-06-14", "paid_date": "2026-06-14"})
	const month = "?from=2026-06-01&to=2026-06-30"
	r := p.ok("GET", "/reports/financial"+month, nil)
	want(t, r, "totals.income", "100000")
	want(t, r, "totals.net", "100000")
	want(t, r, "gst.gst", "2500")
	want(t, r, "gst.value", "52500")
	want(t, r, "gst.not_invoiced", 0)
	want(t, r, "gst.invoices.0.gstin", "27AAPFU0939F1ZV")
	r = p.ok("GET", "/reports/financial"+month+"&basis=transaction", nil)
	want(t, r, "totals.total_expenses", "2500")
	want(t, r, "gst.gst", "2500")
	if s := p.raw("GET", "/reports/financial/csv"+month, nil).Body.String(); !strings.Contains(s, "32-Kerala,5,50000.00,1250.00,1250.00,0.00,2500.00,52500.00") {
		t.Errorf("csv has no GST list: %s", s)
	}
	if w := p.raw("GET", "/reports/financial/pdf"+month, nil); w.Code != 200 {
		t.Errorf("report pdf: %d", w.Code)
	}
	want(t, p.ok("GET", "/customers/"+cust, nil), "total_billed", "52500")
	want(t, p.ok("GET", "/reports/financial?from=2026-01-01&to=2026-01-31", nil), "gst", nil)

	// The special category keeps its meaning.
	p.fails(422, "PUT", "/lookups/expense-categories/"+cat, obj{"name": "GST", "scope": "business", "report_group": "other"})
	p.ok("PUT", "/lookups/expense-categories/"+cat, obj{"name": "GST", "scope": "business", "report_group": "gst"})
	p.fails(422, "POST", "/lookups/expense-categories", obj{"name": "Mine", "scope": "business", "report_group": "gst"})
}

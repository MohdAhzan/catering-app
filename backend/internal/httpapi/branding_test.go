package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	pngenc "image/png"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (c *client) logo(data []byte) *httptest.ResponseRecorder {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	f, _ := m.CreateFormFile("file", "logo.png")
	_, _ = f.Write(data)
	m.Close()
	q := httptest.NewRequest("POST", "/api/v1/settings/logo", &b)
	q.Header.Set("Content-Type", m.FormDataContentType())
	q.Header.Set("Authorization", "Bearer "+c.token)
	w := httptest.NewRecorder()
	c.e.h.ServeHTTP(w, q)
	return w
}

func picture(w, h int) []byte {
	var b bytes.Buffer
	_ = pngenc.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestCompanyDetailsAndLayouts(t *testing.T) {
	_, p := setup(t)
	admin := p.user("Admin B", "admin")
	st := obj{"business_name": "Our Caterers", "address": "Panavoor, Kerala", "phone": "90000", "timezone": "Asia/Kolkata", "invoice_prefix": "INV",
		"invoice_layout": "classic", "payment_details": "UPI: us@upi", "signatory": "A Partner"}
	p.ok("PUT", "/settings", st)
	admin.fails(403, "PUT", "/settings", st)
	// An older app doesn't know the new fields: they stay.
	old := obj{"business_name": "Our Caterers", "address": "Panavoor, Kerala", "phone": "90000", "timezone": "Asia/Kolkata", "invoice_prefix": "INV"}
	got := p.ok("PUT", "/settings", old)
	want(t, got, "invoice_layout", "classic")
	want(t, got, "payment_details", "UPI: us@upi")
	want(t, got, "signatory", "A Partner")
	st["payment_details"] = "" // but can be emptied on purpose
	want(t, p.ok("PUT", "/settings", st), "payment_details", "")
	st["invoice_layout"] = "nope"
	p.fails(422, "PUT", "/settings", st)

	// Logo.
	if w := admin.logo(picture(50, 50)); w.Code != 403 {
		t.Errorf("admin changed the logo: %d", w.Code)
	}
	for name, bad := range map[string][]byte{"text": []byte("hello"), "cut off": picture(200, 200)[:60], "huge": picture(3001, 20), "tiny": picture(4, 4)} {
		if w := p.logo(bad); w.Code != 422 {
			t.Errorf("%s logo: %d %s", name, w.Code, w.Body)
		}
	}
	if w := p.logo(picture(1200, 600)); w.Code != 204 {
		t.Fatalf("logo: %d %s", w.Code, w.Body)
	}

	id := p.event("Wedding", "2026-06-20", obj{"location": "Town Hall"})
	p.ok("POST", "/events/"+id+"/items", obj{"items": []obj{{"catalog_item_id": p.item("Premium Counter", "1500"), "quantity": "13"}}})
	inv := p.ok("POST", "/events/"+id+"/invoice", obj{})
	want(t, inv, "doc.signatory", "A Partner")
	ip := "/invoices/" + inv["id"].(string)
	for _, l := range []string{"modern", "classic", "detailed", "minimal"} {
		w := p.raw("GET", ip+"/preview?layout="+l, nil)
		var v struct {
			Layout string
			Logo   []byte
			Pages  []struct{ Ops []struct{ T, V string } }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 || v.Layout != l || len(v.Pages) != 1 {
			t.Fatalf("%s: %d %v %s", l, w.Code, err, w.Body)
		}
		if c, err := pngenc.DecodeConfig(bytes.NewReader(v.Logo)); err != nil || c.Width != 480 || c.Height != 240 {
			t.Errorf("logo %v %v", c, err)
		}
		for _, s := range []string{"Our Caterers", "Panavoor, Kerala", "Town Hall", "₹19,500.00"} {
			if !strings.Contains(w.Body.String(), s) {
				t.Errorf("%s: no %q", l, s)
			}
		}
		if b := p.raw("GET", ip+"/pdf?layout="+l, nil).Body.Bytes(); !bytes.HasPrefix(b, []byte("%PDF")) {
			t.Errorf("%s: no pdf", l)
		}
	}
	p.fails(422, "GET", ip+"/preview?layout=nope", nil)
	want(t, p.ok("GET", ip+"/preview", nil), "layout", "classic") // the business's own choice
	// Choosing a look changes nothing about the invoice.
	want(t, p.ok("GET", ip, nil), "outdated", false)
	want(t, p.ok("GET", ip, nil), "current_revision", 1)

	m := p.user("Manager One", "sub_admin")
	m.fails(403, "GET", ip+"/preview", nil)
	m.fails(403, "GET", "/settings/invoice-preview", nil)
	want(t, p.ok("GET", "/settings/invoice-preview?layout=minimal", nil), "layout", "minimal")
	p.gst(true, nil)
	if s := p.raw("GET", "/settings/invoice-preview", nil).Body.String(); !strings.Contains(s, keralaGSTIN) || !strings.Contains(s, "CGST") {
		t.Error("sample shows no GST")
	}
	p.ok("DELETE", "/settings/logo", nil)
	want(t, p.ok("GET", ip+"/preview", nil), "logo", nil)
}

func TestBillBookItems(t *testing.T) {
	_, p := setup(t)
	mine := p.item("premium counter", "1750")
	want(t, p.ok("POST", "/items/bill-book", nil), "added", 34)
	want(t, p.ok("POST", "/items/bill-book", nil), "added", 0)
	l := p.ok("GET", "/items?limit=100", nil)
	want(t, l, "total", 35)
	for _, x := range l["data"].([]any) {
		if x := x.(obj); x["id"] == mine && x["selling_price"] != "1750" {
			t.Errorf("changed an existing price: %v", x)
		}
	}
	p.user("Manager One", "sub_admin").fails(403, "POST", "/items/bill-book", nil)
}

func TestInsights(t *testing.T) {
	e, p := setup(t)
	item := p.ok("POST", "/items", obj{"name": "Biryani", "category_id": e.itemC, "unit_id": e.unit, "selling_price": "200", "cost_price": "120"})["id"]
	cust := p.customer("Regular")
	a := p.event("Big wedding", "2026-06-05", obj{"customer_id": cust, "event_type": "Wedding", "guests": 100})
	p.ok("POST", "/events/"+a+"/items", obj{"items": []obj{{"catalog_item_id": item, "quantity": "100"}}})
	p.expense(a, "Groceries", "12000", "2026-06-05", "")
	b := p.event("Small wedding", "2026-06-06", obj{"customer_id": cust, "event_type": "wedding ", "guests": 50})
	p.ok("POST", "/events/"+b+"/items", obj{"items": []obj{{"catalog_item_id": item, "quantity": "50", "unit_price": "160"}}})
	c := p.event("Office", "2026-06-07", obj{"agreed_amount": "9000", "guests": 0})
	p.expense(c, "Labour", "10000", "2026-06-07", "")
	p.event("Not finished", "2026-06-08", obj{"agreed_amount": "99999", "guests": 10})
	for _, x := range []string{a, b, c} {
		p.status(x, "completed")
	}
	const q = "/reports/insights?from=2026-06-01&to=2026-06-30"
	r := p.ok("GET", q, nil)
	want(t, r, "report.totals.income", "37000")
	want(t, r, "types.0.name", "Wedding")
	want(t, r, "types.0.events", 2)
	want(t, r, "types.0.revenue", "28000")
	want(t, r, "types.0.profit", "16000")
	want(t, r, "types.0.margin", "57.1")
	want(t, r, "types.1.name", "Not set")
	want(t, r, "types.1.profit", "-1000")
	want(t, r, "customers.0.events", 2)
	want(t, r, "average.guests", 150)
	want(t, r, "average.price", "186.67")
	want(t, r, "average.cost", "80")
	want(t, r, "per_guest.0.price", "200")
	want(t, r, "per_guest.0.profit", "80")
	if n := len(r["per_guest"].([]any)); n != 2 {
		t.Errorf("%d per guest", n)
	}
	want(t, r, "items.0.quantity", "150")
	want(t, r, "items.0.average", "186.67")
	want(t, r, "items.0.lowest", "160")
	want(t, r, "items.0.margin", "35.7")
	want(t, p.ok("GET", "/reports/insights?from=2025-01-01&to=2025-01-31", nil), "average", nil)
	p.user("Manager One", "sub_admin").fails(403, "GET", q, nil)
}

// The clock is 15 June 2026, 12:00 in India.
func TestReminders(t *testing.T) {
	e, p := setup(t)
	m := p.user("Manager One", "sub_admin")
	keys := func(c *client) string {
		var s []string
		for _, x := range c.ok("GET", "/reminders", nil)["schedule"].([]any) {
			x := x.(obj)
			s = append(s, x["kind"].(string)+" "+x["at"].(string)[:16]+" "+x["title"].(string))
		}
		return strings.Join(s, "\n")
	}
	has := func(c *client, yes bool, s string) {
		t.Helper()
		if k := keys(c); strings.Contains(k, s) != yes {
			t.Errorf("%q present=%v expected; got:\n%s", s, !yes, k)
		}
	}
	ev := p.event("Wedding", "2026-06-20", obj{"location": "Town Hall", "event_time": "12:30"})
	owed := p.event("Past", "2026-06-10", obj{"agreed_amount": "5000"})
	p.status(owed, "completed")
	has(p, true, "event 2026-06-19T08:00 Tomorrow: Wedding")
	has(p, true, "event 2026-06-20T08:00 Today: Wedding")
	has(p, false, "In a week")
	has(p, true, "completion 2026-06-21T08:00")
	has(p, true, "payment 2026-06-17T08:00 Payment to collect: Past")
	has(m, false, "Wedding") // not theirs
	p.ok("POST", "/events/"+ev+"/assign", obj{"user_ids": []string{m.id}})
	has(m, true, "event 2026-06-20T08:00 Today: Wedding")
	has(m, false, "completion") // can't change the status
	has(m, false, "payment")
	p.pay(owed, "payment", "5000", "2026-06-15")
	has(p, false, "payment")

	p.ok("PUT", "/reminders/settings", obj{"at_time": "18:30", "week_before": true})
	has(p, false, "Today: ")
	has(p, false, "completion")
	p.fails(422, "PUT", "/reminders/settings", obj{"at_time": "8"})
	p.ok("PUT", "/reminders/settings", obj{"at_time": "18:30", "same_day": true})
	has(p, true, "event 2026-06-20T18:30 Today: Wedding")
	has(m, true, "T08:00 Today") // each person's own

	// Own reminders.
	r := p.ok("POST", "/reminders", obj{"title": "Order gas", "date": "2026-06-16", "time": "09:15", "event_id": ev})
	id := r["id"].(string)
	has(p, true, "mine 2026-06-16T09:15 Order gas")
	want(t, p.ok("GET", "/reminders", nil), "mine.0.time", "09:15")
	want(t, p.ok("GET", "/reminders", nil), "mine.0.event_name", "Wedding")
	p.fails(422, "POST", "/reminders", obj{"title": "Late", "date": "2026-06-15", "time": "11:00"})
	p.fails(422, "POST", "/reminders", obj{"title": " ", "date": "2026-06-16", "time": "11:00"})
	m.fails(404, "PUT", "/reminders/"+id, obj{"title": "x", "date": "2026-06-16", "time": "11:00"})
	m.fails(404, "DELETE", "/reminders/"+id, nil)
	m.fails(404, "POST", "/reminders", obj{"title": "x", "date": "2026-06-16", "time": "11:00", "event_id": owed})

	want(t, p.ok("GET", "/notifications", nil), "unread", 0)
	e.now = e.now.Add(24 * time.Hour)
	for range 2 { // appears once, however often it is read
		p = e.login("partner@x.test", "password1")
		l := p.ok("GET", "/notifications", nil)
		want(t, l, "unread", 1)
		want(t, l, "data.0.title", "Order gas")
	}
	p.ok("PUT", "/reminders/"+id, obj{"title": "Order gas", "date": "2026-06-16", "time": "09:15", "event_id": ev, "done": true})
	if at(t, p.ok("GET", "/reminders", nil), "mine.0.done_at") == nil {
		t.Error("not done")
	}
	p.ok("DELETE", "/reminders/"+id, nil)
	if n := len(p.ok("GET", "/reminders", nil)["mine"].([]any)); n != 0 {
		t.Errorf("%d left", n)
	}
}

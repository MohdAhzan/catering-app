package httpapi

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestItemsSnapshotPrices(t *testing.T) {
	_, p := setup(t)
	m := p.user("Manager", "sub_admin")
	id := p.event("Wedding", "2026-06-20", obj{"manager_id": m.id})
	rice := p.item("Rice", "120.50")
	items := m.ok("POST", "/events/"+id+"/items", obj{"items": []obj{{"catalog_item_id": rice, "quantity": "2.5"}}})
	want(t, items, "data.0.total", "301.25")
	iid := at(t, items, "data.0.id").(string)

	p.ok("PUT", "/items/"+rice, obj{"name": "Fancy Rice", "category_id": p.e.itemC, "unit_id": p.e.unit, "selling_price": "999"})
	after := m.ok("GET", "/events/"+id+"/items", nil)
	want(t, after, "data.0.unit_price", "120.5")
	want(t, after, "data.0.name", "Rice")

	// Negotiated prices need permission, and are audited.
	m.fails(403, "PUT", "/events/"+id+"/items/"+iid, obj{"quantity": "2", "unit_price": "1"})
	m.ok("PUT", "/events/"+id+"/items/"+iid, obj{"quantity": "4"})
	p.ok("PUT", "/events/"+id+"/items/"+iid, obj{"quantity": "4", "unit_price": "100", "reason": "Regular customer"})
	want(t, p.ok("GET", "/events/"+id, nil), "financials.net_revenue", "400")
	l := p.ok("GET", "/audit-logs?entity_type=event_item&action=update", nil)
	want(t, l, "data.0.reason", "Regular customer")
	want(t, l, "data.0.before.unit_price", "120.5")

	for _, q := range []string{"0", "-1", "1.2345"} {
		m.fails(422, "POST", "/events/"+id+"/items", obj{"items": []obj{{"catalog_item_id": rice, "quantity": q}}})
	}
	// Deactivated items can't be added, but history keeps them.
	p.ok("PUT", "/items/"+rice, obj{"name": "Rice", "category_id": p.e.itemC, "unit_id": p.e.unit, "selling_price": "1", "is_active": false})
	m.fails(404, "POST", "/events/"+id+"/items", obj{"items": []obj{{"catalog_item_id": rice, "quantity": "1"}}})
	if n := len(m.ok("GET", "/events/"+id+"/items", nil)["data"].([]any)); n != 1 {
		t.Errorf("%d items", n)
	}
	// A discount can't exceed the price, whichever side moves.
	p.ok("PUT", "/events/"+id, obj{"name": "W", "event_date": "2026-06-20", "discount": "300", "version": 1})
	p.fails(422, "DELETE", "/events/"+id+"/items/"+iid, nil)
}

func TestPaymentLedger(t *testing.T) {
	_, p := setup(t)
	id := p.event("Wedding", "2026-06-20", obj{"agreed_amount": "50000", "additional_charges": "2000", "discount": "2000"})
	fin := func() obj { return p.ok("GET", "/events/"+id, nil)["financials"].(obj) }
	want(t, fin(), "payment_status", "unpaid")
	p.pay(id, "advance", "20000", "2026-06-01")
	want(t, fin(), "net_revenue", "50000") // an advance is not extra revenue
	want(t, fin(), "outstanding", "30000")
	want(t, fin(), "payment_status", "partially_paid")
	wrong := p.pay(id, "payment", "3000", "2026-06-10")

	path := "/events/" + id + "/payments/" + wrong + "/correct"
	p.fails(422, "POST", path, obj{"reason": ""})
	l := p.ok("POST", path, obj{"reason": "Typed one zero too few", "replacement": obj{"kind": "payment", "amount": "30000", "payment_date": "2026-06-10"}})
	if n := len(l["data"].([]any)); n != 4 {
		t.Errorf("ledger has %d entries, want 4: nothing may be overwritten", n)
	}
	want(t, fin(), "outstanding", "0")
	want(t, fin(), "payment_status", "fully_paid")
	p.fails(409, "POST", path, obj{"reason": "again"})

	p.fails(422, "POST", "/events/"+id+"/payments", obj{"kind": "refund", "amount": "50001"})
	p.pay(id, "refund", "50000", "2026-06-15")
	want(t, fin(), "payment_status", "refunded")
	want(t, fin(), "outstanding", "50000")
	p.fails(422, "POST", "/events/"+id+"/payments", obj{"kind": "payment", "amount": "1", "payment_date": "2026-06-16"}) // tomorrow
	for _, a := range []string{"0", "-5", "1.005", "abc"} {
		p.fails(422, "POST", "/events/"+id+"/payments", obj{"kind": "payment", "amount": a})
	}
	p.fails(409, "DELETE", "/events/"+id, nil) // has money on it
}

func TestDoubleTapSavesOnce(t *testing.T) {
	_, p := setup(t)
	id := p.event("Wedding", "2026-06-20", obj{"agreed_amount": "1000"})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			p.raw("POST", "/events/"+id+"/payments", obj{"kind": "payment", "amount": "10", "client_key": "11111111-1111-1111-1111-111111111111"})
		}()
		go func() {
			defer wg.Done()
			p.raw("POST", "/expenses", obj{"event_id": id, "category_id": p.e.cats["Fuel"], "amount": "7", "client_key": "22222222-2222-2222-2222-222222222222"})
		}()
	}
	wg.Wait()
	f := p.ok("GET", "/events/"+id, nil)
	want(t, f, "financials.collected", "10")
	want(t, f, "financials.expenses", "7")
}

func TestConcurrentRefundsCannotOverdraw(t *testing.T) {
	_, p := setup(t)
	id := p.event("Wedding", "2026-06-20", obj{"agreed_amount": "1000"})
	for round := 0; round < 12; round++ {
		p.pay(id, "advance", "100", "2026-06-01")
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				p.raw("POST", "/events/"+id+"/payments", obj{"kind": "refund", "amount": "100"})
			}()
		}
		close(start)
		wg.Wait()
		want(t, p.ok("GET", "/events/"+id, nil), "financials.collected", "0")
	}
}

func TestStaleEditIsRejected(t *testing.T) {
	_, p := setup(t)
	id := p.event("Wedding", "2026-06-20", nil)
	b := obj{"name": "A", "event_date": "2026-06-20", "version": 1}
	p.ok("PUT", "/events/"+id, b)
	p.fails(409, "PUT", "/events/"+id, b)
}

// A small business over two months, checked figure by figure.
func TestFinancialReports(t *testing.T) {
	_, p := setup(t)
	may := p.event("May wedding", "2026-05-20", obj{"agreed_amount": "50000", "additional_charges": "2000", "discount": "2000"})
	p.expense(may, "Groceries", "15000", "2026-05-19", "2026-05-19")
	p.expense(may, "Labour", "5000", "2026-05-20", "2026-06-02") // paid the next month
	p.expense(may, "Transportation", "2000", "2026-05-20", "2026-05-20")
	p.expense(may, "Miscellaneous", "3000", "2026-05-20", "")
	p.pay(may, "advance", "20000", "2026-04-28")
	p.pay(may, "payment", "10000", "2026-06-03")
	p.status(may, "completed")

	loss := p.event("Loss", "2026-05-31", obj{"agreed_amount": "1000"})
	p.expense(loss, "Groceries", "1500", "2026-05-31", "2026-05-31")
	p.status(loss, "completed")

	gone := p.event("Cancelled", "2026-05-10", obj{"agreed_amount": "80000"})
	p.expense(gone, "Groceries", "700", "2026-05-09", "2026-05-09")
	p.pay(gone, "advance", "9000", "2026-05-01")
	p.ok("POST", "/events/"+gone+"/status", obj{"status": "cancelled", "reason": "Family emergency", "cancellation_fee": "4000"})

	next := p.event("June party", "2026-06-28", obj{"agreed_amount": "30000"})
	p.expense(next, "Groceries", "6000", "2026-06-14", "2026-06-14")
	p.event("Enquiry", "2026-05-25", obj{"agreed_amount": "99999", "status": "inquiry"})
	deleted := p.event("Mistake", "2026-05-25", obj{"agreed_amount": "77777"})
	p.ok("DELETE", "/events/"+deleted, nil)
	x := p.expense("", "Rent", "88888", "2026-05-05", "2026-05-05")
	p.ok("DELETE", "/expenses/"+x, nil)
	p.expense("", "Rent", "10000", "2026-05-05", "2026-05-05")
	p.expense("", "Internet & phone", "999.99", "2026-06-01", "2026-06-01")

	r := p.ok("GET", "/reports/financial?preset=last_month", nil)
	want(t, r, "from", "2026-05-01")
	want(t, r, "to", "2026-05-31")
	want(t, r, "totals.income", "55000")         // 50000 + 1000 + 4000 fee
	want(t, r, "totals.event_expenses", "27200") // 25000 + 1500 + 700, though 5000 was paid in June
	want(t, r, "totals.gross_profit", "27800")
	want(t, r, "totals.business_expenses", "10000")
	want(t, r, "totals.net", "17800")
	want(t, r, "totals.margin", "32.4")
	want(t, r, "discounts", "2000")
	want(t, r, "payments.collected", "9000")
	want(t, r, "events_outstanding", "21000")
	want(t, r, "refunds_due", "5000")
	want(t, r, "unpaid_expenses", "3000")
	for k, v := range (obj{"total": 4, "completed": 2, "cancelled": 1, "enquiries": 1, "profitable": 1, "loss_making": 1}) {
		want(t, r, "counts."+k, v)
	}
	want(t, r, "expense_groups.0.group", "groceries")
	want(t, r, "expense_groups.0.amount", "17200")
	want(t, r, "largest_expenses.0.amount", "15000")

	lab := p.ok("GET", "/reports/financial/expenses?preset=last_month&category=Labour", nil)["data"].([]any)
	if len(lab) != 1 || lab[0].(obj)["amount"] != "5000" {
		t.Errorf("labour drill-down: %v", lab)
	}

	// The same costs seen as cash: only what moved in May.
	c := p.ok("GET", "/reports/financial?preset=last_month&basis=transaction", nil)
	want(t, c, "totals.income", "9000")
	want(t, c, "totals.event_expenses", "19200") // 15000 + 2000 + 1500 + 700
	want(t, c, "totals.net", "-20200")
	want(t, c, "labels.net", "Net cash flow")
	j := p.ok("GET", "/reports/financial?basis=transaction", nil)
	want(t, j, "totals.income", "10000")
	want(t, j, "totals.event_expenses", "11000") // May's labour + June's groceries
	want(t, j, "totals.business_expenses", "999.99")

	// June: nothing finished yet, so actual shows overheads and the estimate shows the plan.
	jun := p.ok("GET", "/reports/financial", nil)
	want(t, jun, "totals.income", "0")
	want(t, jun, "totals.margin", nil)
	want(t, jun, "totals.net", "-999.99")
	want(t, jun, "estimate.income", "30000")
	want(t, jun, "estimate.net", "23000.01")
	want(t, jun, "previous.net", "17800")
	want(t, jun, "counts.upcoming", 1)
	est := p.ok("GET", "/reports/financial?include_upcoming=true", nil)
	want(t, est, "totals.net", "23000.01")

	// Year, custom, week: the parts always add up to the whole.
	y := p.ok("GET", "/reports/financial?preset=this_year", nil)
	want(t, y, "totals.income", "55000")
	want(t, y, "totals.net", "16800.01")
	if n := len(y["trend"].([]any)); n != 12 {
		t.Errorf("%d months", n)
	}
	want(t, y, "trend.4.net", "17800")
	want(t, y, "trend.5.net", "-999.99")
	want(t, p.ok("GET", "/reports/financial?from=2026-05-20&to=2026-05-20", nil), "totals.net", "25000")
	want(t, p.ok("GET", "/reports/financial?from=2026-05-21&to=2026-05-30", nil), "totals.net", "0")
	want(t, p.ok("GET", "/reports/financial?preset=this_week", nil), "from", "2026-06-15")
	p.fails(422, "GET", "/reports/financial?from=2026-05-20&to=2026-05-01", nil)
	p.fails(422, "GET", "/reports/financial?from=2026-05-20", nil)

	csv := p.raw("GET", "/reports/financial/csv?preset=last_month", nil).Body.String()
	if !strings.Contains(csv, "Net profit,17800.00") {
		t.Error("csv disagrees with the report")
	}
	if b := p.raw("GET", "/reports/financial/pdf?preset=last_month", nil).Body.String(); !strings.HasPrefix(b, "%PDF") {
		t.Error("not a pdf")
	}
	// Customer page uses the same engine.
	cid := p.ok("GET", "/events/"+may, nil)["customer_id"].(string)
	want(t, p.ok("GET", "/customers/"+cid, nil), "outstanding", "20000")
}

func TestReopeningAndCompletionRules(t *testing.T) {
	_, p := setup(t)
	future := p.event("Future", "2026-06-20", nil)
	p.fails(422, "POST", "/events/"+future+"/status", obj{"status": "completed"})
	p.fails(422, "POST", "/events/"+future+"/status", obj{"status": "cancelled"}) // no reason
	past := p.event("Past", "2026-06-10", obj{"agreed_amount": "100"})
	want(t, p.ok("GET", "/reports/financial", nil), "counts.needs_completion", 1)
	p.ok("POST", "/events/"+past+"/status", obj{"status": "completed"})
	rice := p.item("Rice", "1")
	p.fails(422, "POST", "/events/"+past+"/items", obj{"items": []obj{{"catalog_item_id": rice, "quantity": "1"}}})
	p.fails(422, "POST", "/events/"+past+"/status", obj{"status": "in_progress"}) // reopening needs a reason
	p.status(past, "in_progress")
	want(t, p.ok("GET", "/reports/financial", nil), "totals.income", "0")
}

func TestRecurringExpensesNeverDouble(t *testing.T) {
	e, p := setup(t)
	id := p.ok("POST", "/recurring-expenses", obj{"category_id": e.cats["Rent"], "title": "Rent", "amount": "1000", "frequency": "monthly", "start_date": "2026-01-31"})["id"].(string)
	list := func() obj { return p.ok("GET", "/expenses?scope=business", nil) }
	want(t, list(), "total", 5) // Jan..May; June's is due on the 30th
	want(t, list(), "sum", "5000")
	want(t, list(), "data.3.expense_date", "2026-02-28")
	want(t, list(), "data.2.expense_date", "2026-03-31")
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); e.s.RunJobs(context.Background()) }()
	}
	wg.Wait()
	want(t, list(), "total", 5)
	// A deleted occurrence stays deleted.
	p.ok("DELETE", "/expenses/"+at(t, list(), "data.0.id").(string), nil)
	e.s.RunJobs(context.Background())
	want(t, list(), "total", 4)
	e.now = time.Date(2026, 6, 30, 1, 0, 0, 0, time.UTC)
	p = e.login("partner@x.test", "password1")
	e.s.RunJobs(context.Background())
	want(t, list(), "total", 5)
	p.ok("PUT", "/recurring-expenses/"+id, obj{"category_id": e.cats["Rent"], "title": "Rent", "amount": "1000", "frequency": "monthly", "is_active": false})
	e.now = time.Date(2026, 9, 1, 1, 0, 0, 0, time.UTC)
	p = e.login("partner@x.test", "password1")
	e.s.RunJobs(context.Background())
	want(t, list(), "total", 5)
}

func TestInvoiceLifecycle(t *testing.T) {
	_, p := setup(t)
	a := p.user("Admin B", "admin")
	id := p.event("Wedding", "2026-06-20", nil)
	p.fails(422, "POST", "/events/"+id+"/invoice", obj{}) // nothing to bill
	rice := p.item("Rice", "500")
	add := func(q string) {
		p.ok("POST", "/events/"+id+"/items", obj{"items": []obj{{"catalog_item_id": rice, "quantity": q}}})
	}
	add("100")
	p.pay(id, "advance", "20000", "2026-06-01")
	inv := p.ok("POST", "/events/"+id+"/invoice", obj{})
	want(t, inv, "number", "INV-2627-0001")
	want(t, inv, "total", "50000")
	want(t, inv, "doc.balance", "30000")
	p.fails(409, "POST", "/events/"+id+"/invoice", obj{})
	path := "/invoices/" + inv["id"].(string)

	add("10")
	want(t, p.ok("GET", path, nil), "outdated", true)
	p.fails(409, "POST", path+"/finalize", nil) // must not issue figures nobody reviewed
	p.ok("POST", path+"/revise", obj{})
	inv = p.ok("POST", path+"/finalize", nil)
	want(t, inv, "status", "issued")
	want(t, inv, "current_revision", 3)
	want(t, inv, "total", "55000")

	// Later changes never touch the issued document by themselves.
	want(t, p.ok("GET", "/items", nil), "total", 1)
	add("2")
	want(t, p.ok("GET", path, nil), "doc.total", "55000")
	a.fails(422, "POST", path+"/revise", obj{}) // reason required
	inv = a.ok("POST", path+"/revise", obj{"reason": "Additional food items"})
	want(t, inv, "revisions.0.revision", 4)
	want(t, inv, "revisions.0.reason", "Additional food items")
	want(t, inv, "revisions.0.user_name", "Admin B")
	want(t, inv, "revisions.0.user_role", "Administrator")
	want(t, inv, "revisions.0.total", "56000")
	want(t, inv, "revisions.1.total", "55000")
	want(t, inv, "revisions.3.total", "50000")
	p.fails(422, "POST", path+"/revise", obj{"reason": "no change"})

	found := false
	for _, c := range p.ok("GET", path+"/compare?from=1&to=4", nil)["data"].([]any) {
		if c := c.(obj); c["field"] == "total" {
			found = c["old"] == "50000" && c["new"] == "56000"
		}
	}
	if !found {
		t.Error("comparison misses the total")
	}
	for _, rev := range []string{"1", "3", "4"} {
		if b := p.raw("GET", path+"/pdf?revision="+rev, nil).Body.String(); !strings.HasPrefix(b, "%PDF") {
			t.Errorf("revision %s: not a pdf", rev)
		}
	}
	p.fails(422, "POST", path+"/cancel", obj{})
	p.ok("POST", path+"/cancel", obj{"reason": "Reissue"})
	p.fails(422, "POST", path+"/revise", obj{"reason": "x"})
	want(t, p.ok("POST", "/events/"+id+"/invoice", obj{}), "number", "INV-2627-0002")
	want(t, p.ok("GET", "/audit-logs?entity_type=invoice&action=finalize", nil), "total", 1)
}

// The acceptance workflow, start to finish, as each person.
func TestBusinessWorkflow(t *testing.T) {
	_, p := setup(t)
	admin := p.user("Admin", "admin")
	mgr := admin.user("Manager", "sub_admin")
	rice := admin.item("Biryani", "200")
	id := admin.event("Reception", "2026-06-15", nil)
	mgr.fails(404, "GET", "/events/"+id, nil)
	admin.ok("POST", "/events/"+id+"/assign", obj{"user_ids": []string{mgr.id}})
	mgr.ok("POST", "/events/"+id+"/items", obj{"items": []obj{{"catalog_item_id": rice, "quantity": "300"}}})
	for cat, amt := range map[string]string{"Groceries": "18000", "Labour": "6000", "Transportation": "2500", "Miscellaneous": "1500"} {
		mgr.expense(id, cat, amt, "2026-06-15", "2026-06-15")
	}
	ev := admin.ok("GET", "/events/"+id, nil)
	want(t, ev, "financials.profit", "32000")
	want(t, ev, "financials.is_actual", false)
	admin.pay(id, "advance", "25000", "2026-06-02")
	want(t, admin.ok("GET", "/events/"+id, nil), "financials.outstanding", "35000")
	inv := admin.ok("POST", "/events/"+id+"/invoice", obj{})["id"].(string)
	admin.ok("POST", "/invoices/"+inv+"/finalize", nil)
	admin.status(id, "completed")
	want(t, admin.ok("GET", "/events/"+id, nil), "financials.is_actual", true)
	p.expense("", "Rent", "12000", "2026-06-01", "2026-06-01")
	r := p.ok("GET", "/reports/financial?preset=this_month", nil)
	want(t, r, "totals.income", "60000")
	want(t, r, "totals.total_expenses", "40000")
	want(t, r, "totals.net", "20000")
	want(t, r, "payments.collected", "25000")
	want(t, r, "receivable_now", "35000")
	want(t, r, "events.0.id", id)
}

func TestSeedDemoRefusesARealDatabase(t *testing.T) {
	e, _ := setup(t)
	e.s.Cfg.Env = "development"
	if e.s.SeedDemo(context.Background()) == nil {
		t.Error("seeded over existing data")
	}
}

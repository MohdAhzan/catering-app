package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestLoginSessionsAndLockout(t *testing.T) {
	e, p := setup(t)
	anon := &client{e: e}
	anon.fails(401, "GET", "/events", nil)
	anon.fails(401, "POST", "/auth/login", obj{"email": "partner@x.test", "password": "wrong"})
	anon.token = "not.a.token"
	anon.fails(401, "GET", "/me", nil)
	anon.token = ""

	s := anon.ok("POST", "/auth/login", obj{"email": "PARTNER@x.test ", "password": "password1"})
	r1 := s["refresh_token"].(string)
	r2 := anon.ok("POST", "/auth/refresh", obj{"refresh_token": r1})["refresh_token"].(string)
	// Replaying a spent token later looks like theft: the whole session dies.
	e.now = e.now.Add(time.Minute)
	anon.fails(401, "POST", "/auth/refresh", obj{"refresh_token": r1})
	anon.fails(401, "POST", "/auth/refresh", obj{"refresh_token": r2})

	e.now = e.now.Add(20 * time.Minute)
	p.fails(401, "GET", "/me", nil) // access token expired

	for i := 0; i < 8; i++ {
		anon.fails(401, "POST", "/auth/login", obj{"email": "victim@x.test", "password": "guess"})
	}
	anon.fails(429, "POST", "/auth/login", obj{"email": "victim@x.test", "password": "guess"})
}

func TestSubAdminIsIsolated(t *testing.T) {
	_, p := setup(t)
	m1, m2 := p.user("Manager One", "sub_admin"), p.user("Manager Two", "sub_admin")
	mine := p.event("Mine", "2026-06-20", obj{"manager_id": m1.id, "agreed_amount": "50000"})
	other := p.event("Other", "2026-06-21", obj{"manager_id": m2.id})
	rice := p.item("Rice", "100")
	xOther := m2.expense(other, "Groceries", "10", "2026-06-14", "")
	xAdmin := p.expense(mine, "Groceries", "10", "2026-06-14", "")

	l := m1.ok("GET", "/events", nil)
	want(t, l, "total", 1)
	want(t, l, "data.0.id", mine)
	if o := l["data"].([]any)[0].(obj); o["financials"] != nil || o["agreed_amount"] != nil {
		t.Error("event price leaked to someone without permission")
	}
	// Direct API calls to someone else's event, by every door.
	for _, c := range []struct {
		m, path string
		body    any
	}{
		{"GET", "/events/" + other, nil}, {"GET", "/events/" + other + "/items", nil}, {"GET", "/events/" + other + "/activity", nil},
		{"POST", "/events/" + other + "/items", obj{"items": []obj{{"catalog_item_id": rice, "quantity": "1"}}}},
		{"POST", "/expenses", obj{"event_id": other, "category_id": p.e.cats["Fuel"], "amount": "5"}},
		{"GET", "/expenses/" + xOther, nil}, {"PUT", "/expenses/" + xOther, obj{"category_id": p.e.cats["Fuel"], "amount": "5"}},
		{"GET", "/files?entity_type=event&entity_id=" + other, nil},
		{"PUT", "/events/" + other, obj{"name": "x", "event_date": "2026-06-20", "version": 1}},
	} {
		m1.fails(404, c.m, c.path, c.body)
	}
	want(t, m1.ok("GET", "/expenses", nil), "total", 1) // only the one on their event
	want(t, m1.ok("GET", "/expenses?event_id="+other, nil), "total", 0)

	for _, c := range []struct {
		m, path string
		body    any
	}{
		{"GET", "/reports/financial", nil}, {"GET", "/reports/financial/csv", nil}, {"GET", "/users", nil}, {"GET", "/audit-logs", nil},
		{"GET", "/customers", nil}, {"GET", "/events/" + mine + "/payments", nil}, {"GET", "/invoices", nil}, {"GET", "/recurring-expenses", nil},
		{"POST", "/items", obj{"name": "Hack", "category_id": p.e.itemC, "unit_id": p.e.unit, "selling_price": "1"}},
		{"PUT", "/items/" + rice, obj{"name": "Rice", "category_id": p.e.itemC, "unit_id": p.e.unit, "selling_price": "1"}},
		{"POST", "/events", obj{"name": "x", "customer_id": mine, "event_date": "2026-06-20"}},
		{"POST", "/events/" + mine + "/status", obj{"status": "completed"}}, {"DELETE", "/events/" + mine, nil},
		{"POST", "/events/" + mine + "/assign", obj{"user_ids": []string{m1.id}}},
		{"POST", "/events/" + mine + "/invoice", obj{}}, {"POST", "/events/" + mine + "/payments", obj{"kind": "advance", "amount": "5"}},
		{"POST", "/expenses", obj{"category_id": p.e.cats["Rent"], "amount": "5"}},          // business-wide
		{"PUT", "/expenses/" + xAdmin, obj{"category_id": p.e.cats["Fuel"], "amount": "5"}}, // recorded by someone else
		{"PUT", "/settings", obj{"business_name": "x", "timezone": "UTC", "invoice_prefix": "X"}},
		{"PUT", "/roles/" + p.e.roles["sub_admin"], obj{"name": "x", "permissions": []string{"reports.view"}}},
	} {
		m1.fails(403, c.m, c.path, c.body)
	}
	// Their edit reaches venue and notes, never name, date or price.
	m1.ok("PUT", "/events/"+mine, obj{"name": "Renamed", "event_date": "2027-01-01", "location": "Hall", "agreed_amount": "1", "version": 1})
	ev := p.ok("GET", "/events/"+mine, nil)
	want(t, ev, "name", "Mine")
	want(t, ev, "event_date", "2026-06-20")
	want(t, ev, "agreed_amount", "50000")
	want(t, ev, "location", "Hall")
	if b := m1.raw("GET", "/events/"+mine+"/activity", nil).Body.String(); strings.Contains(b, "50000") {
		t.Error("event price leaked through the activity timeline")
	}
}

func TestTransferMovesAccessAndIsRecorded(t *testing.T) {
	_, p := setup(t)
	m1, m2 := p.user("Manager One", "sub_admin"), p.user("Manager Two", "sub_admin")
	id := p.event("Wedding", "2026-06-20", obj{"manager_id": m1.id})
	want(t, m1.ok("GET", "/notifications", nil), "unread", 1)
	p.ok("POST", "/events/"+id+"/assign", obj{"user_ids": []string{m2.id}, "reason": "On leave"})
	m1.fails(404, "GET", "/events/"+id, nil)
	m2.ok("GET", "/events/"+id, nil)
	l := p.ok("GET", "/audit-logs?action=assign", nil)
	want(t, l, "data.0.reason", "On leave")
	want(t, l, "data.0.before.managers.0.name", "Manager One")
	want(t, l, "data.0.after.managers.0.name", "Manager Two")
	want(t, l, "data.0.user_name", "Partner A")
}

func TestViewerIsReadOnly(t *testing.T) {
	_, p := setup(t)
	v := p.user("Viewer", "viewer")
	id := p.event("Wedding", "2026-06-20", obj{"manager_id": v.id})
	v.ok("GET", "/events/"+id, nil)
	v.fails(403, "PUT", "/events/"+id, obj{"name": "x", "event_date": "2026-06-20", "version": 1})
	v.fails(403, "POST", "/expenses", obj{"event_id": id, "category_id": p.e.cats["Fuel"], "amount": "5"})
	v.fails(403, "POST", "/events/"+id+"/items", obj{"items": []obj{{"catalog_item_id": id, "quantity": "1"}}})
}

func TestPermissionsCannotBeEscalated(t *testing.T) {
	e, p := setup(t)
	a := p.user("Admin", "admin")
	a.fails(403, "POST", "/users", obj{"name": "x", "email": "x@x.test", "password": "password1", "role_id": e.roles["partner"]})
	a.fails(403, "PUT", "/users/"+p.id, obj{"name": "x", "email": "partner@x.test", "password": "password2", "role_id": e.roles["partner"]})
	a.ok("POST", "/users", obj{"name": "Sub", "email": "sub@x.test", "password": "password1", "role_id": e.roles["sub_admin"]})
	a.fails(403, "PUT", "/settings", obj{"business_name": "x", "timezone": "UTC", "invoice_prefix": "X"})
	p.fails(422, "PUT", "/roles/"+e.roles["partner"], obj{"name": "Partner", "permissions": []string{}})
	p.fails(422, "PUT", "/users/"+p.id, obj{"name": "x", "email": "partner@x.test", "role_id": e.roles["admin"]})

	// A role holding roles.manage can only hand out what it has.
	r := p.ok("POST", "/roles", obj{"name": "HR", "permissions": []string{"roles.manage", "users.view", "users.create"}})["id"].(string)
	e.roles["hr"] = r
	hr := p.user("HR", "hr")
	hr.fails(403, "POST", "/roles", obj{"name": "Sneaky", "permissions": []string{"reports.view"}})
	hr.fails(403, "POST", "/users", obj{"name": "x", "email": "x@x.test", "password": "password1", "role_id": e.roles["admin"]})
}

func TestPermissionAndAccountChangesApplyImmediately(t *testing.T) {
	e, p := setup(t)
	m := p.user("Manager", "sub_admin")
	p.event("Wedding", "2026-06-20", obj{"manager_id": m.id, "agreed_amount": "50000"})
	m.fails(403, "GET", "/customers", nil)
	p.ok("PUT", "/roles/"+e.roles["sub_admin"], obj{"name": "Event Manager", "permissions": []string{"events.view_assigned", "events.view_financials", "customers.view"}})
	m.ok("GET", "/customers", nil)
	want(t, m.ok("GET", "/events", nil), "data.0.financials.net_revenue", "50000")
	p.ok("PUT", "/users/"+m.id, obj{"name": "Manager", "email": "manager@x.test", "role_id": e.roles["sub_admin"], "is_active": false})
	m.fails(401, "GET", "/me", nil)
	p.fails(422, "PUT", "/users/"+p.id, obj{"name": "x", "email": "partner@x.test", "role_id": e.roles["partner"], "is_active": false})
}

func TestReceiptAccessAndValidation(t *testing.T) {
	_, p := setup(t)
	m1, m2 := p.user("Manager One", "sub_admin"), p.user("Manager Two", "sub_admin")
	id := p.event("Wedding", "2026-06-20", obj{"manager_id": m1.id})
	x := m1.expense(id, "Groceries", "10", "2026-06-14", "")
	png := []byte("\x89PNG\r\n\x1a\n0000000000")
	if w := m2.upload("expense", x, "r.png", png); w.Code != 404 {
		t.Errorf("stranger upload: %d", w.Code)
	}
	if w := m1.upload("expense", x, "evil.png", []byte("<html><script>alert(1)</script>")); w.Code != 422 {
		t.Errorf("html disguised as png: %d", w.Code)
	}
	w := m1.upload("expense", x, "../../etc/r.png", png)
	if w.Code != 200 || strings.Contains(w.Body.String(), "..") || !strings.Contains(w.Body.String(), `r.png"`) {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	f := m1.ok("GET", "/expenses/"+x, nil)
	fid := at(t, f, "attachments.0.id").(string)
	m2.fails(404, "GET", "/files/"+fid, nil)
	(&client{e: p.e}).fails(401, "GET", "/files/"+fid, nil)
	if w := m1.raw("GET", "/files/"+fid, nil); w.Code != http.StatusOK || w.Body.String() != string(png) {
		t.Errorf("download: %d", w.Code)
	}
}

func TestAuditIsAppendOnlyAndHoldsNoSecrets(t *testing.T) {
	e, p := setup(t)
	p.user("Someone", "admin")
	id := p.event("Wedding", "2026-06-20", obj{"agreed_amount": "100"})
	p.ok("PUT", "/events/"+id, obj{"name": "Wedding", "event_date": "2026-06-20", "agreed_amount": "150", "version": 1})
	l := p.ok("GET", "/audit-logs?entity_type=event&action=update", nil)
	want(t, l, "data.0.before.agreed_amount", "100")
	want(t, l, "data.0.after.agreed_amount", "150")
	want(t, l, "data.0.user_role", "Partner")
	for _, sql := range []string{"UPDATE audit_logs SET summary='x'", "DELETE FROM audit_logs", "TRUNCATE audit_logs",
		"UPDATE payments SET amount=1", "DELETE FROM invoice_revisions"} {
		if e.s.DB.Exec(sql).Error == nil {
			t.Errorf("allowed: %s", sql)
		}
	}
	if b := p.raw("GET", "/audit-logs?limit=200", nil).Body.String(); strings.Contains(b, "$2a$") || strings.Contains(b, "password1") {
		t.Error("audit log contains password material")
	}
	// If the audit entry can't be written, the change must not happen either.
	e.s.DB.Exec("ALTER TABLE audit_logs ADD CONSTRAINT boom CHECK (entity_type <> 'customer') NOT VALID")
	p.fails(500, "POST", "/customers", obj{"name": "Ghost"})
	want(t, p.ok("GET", "/customers?search=Ghost", nil), "total", 0)
}

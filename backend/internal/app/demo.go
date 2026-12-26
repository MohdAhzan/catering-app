package app

import (
	"context"
	"errors"
	"fmt"

	"cateringapp/internal/models"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SeedDemo goes through the same services as the app, so sample data obeys
// every rule. It refuses to touch a database that is in use.
func (s *App) SeedDemo(ctx context.Context) error {
	if s.Cfg.Env != "development" {
		return errors.New("sample data is only for APP_ENV=development")
	}
	db := s.db(ctx)
	var n int64
	if err := db.Raw(`SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM events)`).Scan(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errors.New("the database already has data; sample data needs an empty one")
	}
	roles, cats, units, xcats := map[string]uuid.UUID{}, map[string]uuid.UUID{}, map[string]uuid.UUID{}, map[string]uuid.UUID{}
	for _, q := range []struct {
		sql string
		m   map[string]uuid.UUID
	}{{"SELECT id, key AS name FROM roles", roles}, {"SELECT id, name FROM item_categories", cats},
		{"SELECT id, name FROM units", units}, {"SELECT id, name FROM expense_categories", xcats}} {
		var rows []Person
		if err := db.Raw(q.sql).Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			q.m[r.Name] = r.ID
		}
	}
	const pw = "demo-pass-123"
	var fail error
	must := func(err error) {
		if fail == nil && err != nil {
			fail = err
		}
	}
	user := func(name, email, role string) *Actor {
		u, err := s.CreateUser(ctx, nil, UserInput{Name: name, Email: email, Password: pw, RoleID: roles[role]})
		must(err)
		if fail != nil {
			return nil
		}
		a, err := s.LoadActor(db, u.ID)
		must(err)
		return a
	}
	partner := user("Demo Partner", "partner@demo.test", "partner")
	user("Demo Partner Two", "partner2@demo.test", "partner")
	user("Demo Admin", "admin@demo.test", "admin")
	manager := user("Demo Manager", "manager@demo.test", "sub_admin")
	if fail != nil {
		return fail
	}
	money := decimal.RequireFromString
	st, err := s.Settings(ctx)
	must(err)
	st.BusinessName, st.Address, st.Phone = "Demo Catering", "12 Market Road, Kochi", "0484 000 0000"
	st.PaymentTerms, st.InvoiceFooter = "Balance due within 7 days of the event.", "Thank you for your business."
	_, err = s.SaveSettings(ctx, partner, *st)
	must(err)

	items := map[string]uuid.UUID{}
	for _, i := range [][4]string{{"Chicken Biryani", "Rice", "plate", "180"}, {"Vegetable Biryani", "Rice", "plate", "140"},
		{"Beef Roast", "Meat & seafood", "plate", "160"}, {"Fish Curry", "Meat & seafood", "plate", "150"},
		{"Welcome Drink", "Beverages", "piece", "35"}, {"Payasam", "Desserts", "piece", "45"}, {"Samosa", "Snacks", "piece", "18"},
		{"Serving Staff", "Labour", "person", "900"}, {"Buffet Setup", "Equipment", "fixed", "6500"}} {
		it, err := s.SaveItem(ctx, partner, nil, ItemInput{Name: i[0], CategoryID: cats[i[1]], UnitID: units[i[2]], SellingPrice: money(i[3])})
		must(err)
		if fail != nil {
			return fail
		}
		items[i[0]] = it.ID
	}
	today, _, err := s.today(db)
	must(err)
	day := func(offset int) models.Date { return models.NewDate(today.AddDate(0, 0, offset)) }
	for i, e := range []struct {
		name, customer, kind string
		offset, guests       int
		main                 string
		costs                [4]string // groceries, labour, transport, misc
		paid                 string
		done, mine           bool
	}{
		{"Nair Wedding Reception", "Anita Nair", "Wedding", -95, 350, "Chicken Biryani", [4]string{"32000", "11000", "4200", "1800"}, "96750", true, false},
		{"Harbour Office Lunch", "Harbour Logistics", "Corporate", -62, 120, "Vegetable Biryani", [4]string{"9800", "4500", "1500", "600"}, "33240", true, true},
		{"Thomas Engagement", "Joseph Thomas", "Engagement", -34, 200, "Fish Curry", [4]string{"24500", "9000", "3800", "7900"}, "40000", true, false},
		{"Iqbal House Warming", "Sameer Iqbal", "House warming", -12, 80, "Beef Roast", [4]string{"9500", "3200", "1200", "0"}, "20000", true, true},
		{"College Alumni Meet", "St. Mary's Alumni", "Corporate", -4, 150, "Chicken Biryani", [4]string{"14200", "5500", "2400", "950"}, "30000", true, false},
		{"Menon Birthday", "Latha Menon", "Birthday", 3, 90, "Chicken Biryani", [4]string{"4200", "0", "0", "0"}, "10000", false, true},
		{"Rahman Wedding", "Faisal Rahman", "Wedding", 19, 500, "Beef Roast", [4]string{"0", "0", "0", "0"}, "50000", false, true},
	} {
		c, err := s.SaveCustomer(ctx, partner, nil, CustomerInput{Name: e.customer, Phone: fmt.Sprintf("90000000%02d", i+1)})
		must(err)
		if fail != nil {
			return fail
		}
		in := EventInput{Name: e.name, CustomerID: c.ID, EventDate: day(e.offset), EventTime: "12:30", Location: "Kochi", EventType: e.kind, Guests: e.guests, Status: "confirmed"}
		if e.mine {
			id := manager.ID()
			in.ManagerID = &id
		}
		ev, err := s.CreateEvent(ctx, partner, in)
		must(err)
		if fail != nil {
			return fail
		}
		g := decimal.NewFromInt(int64(e.guests))
		_, err = s.AddEventItems(ctx, partner, ev.ID, []EventItemInput{{CatalogItemID: items[e.main], Quantity: g},
			{CatalogItemID: items["Welcome Drink"], Quantity: g}, {CatalogItemID: items["Payasam"], Quantity: g}, {CatalogItemID: items["Buffet Setup"], Quantity: decimal.NewFromInt(1)}})
		must(err)
		for j, cat := range []string{"Groceries", "Labour", "Transportation", "Miscellaneous"} {
			if e.costs[j] == "0" {
				continue
			}
			on := day(min(e.offset, 0))
			x := ExpenseInput{EventID: &ev.ID, CategoryID: xcats[cat], Amount: money(e.costs[j]), ExpenseDate: on, PaidDate: &on, PaymentMethod: "upi"}
			_, err = s.CreateExpense(ctx, partner, x)
			must(err)
		}
		_, err = s.RecordPayment(ctx, partner, ev.ID, PaymentInput{Kind: "advance", Amount: money(e.paid), PaymentDate: day(min(e.offset-7, 0)), Method: "bank_transfer"})
		must(err)
		if e.done {
			_, err = s.SetEventStatus(ctx, partner, ev.ID, StatusInput{Status: "completed"})
			must(err)
		}
	}
	start := models.NewDate(today.AddDate(0, -3, 1-today.Day()))
	for _, r := range [][3]string{{"Kitchen rent", "Rent", "12000"}, {"Internet", "Internet & phone", "999"}} {
		_, err = s.SaveRecurring(ctx, partner, nil, RecurringInput{CategoryID: xcats[r[1]], Title: r[0], Amount: money(r[2]), Frequency: "monthly", StartDate: start})
		must(err)
	}
	if fail != nil {
		return fmt.Errorf("sample data stopped part-way: %w", fail)
	}
	fmt.Printf("Sample data added. Sign in as partner@demo.test, admin@demo.test or manager@demo.test with password %s\n", pw)
	return nil
}

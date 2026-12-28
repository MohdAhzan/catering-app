package app

import (
	"context"
	"strings"
	"time"
	_ "time/tzdata" // works on servers without a timezone database

	"cateringapp/internal/models"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func timeLocation(n string) (*time.Location, error) { return time.LoadLocation(n) }

// ── Categories and units ────────────────────────────────────────────────────

type Lookups struct {
	ItemCategories    []models.ItemCategory    `json:"item_categories"`
	Units             []models.Unit            `json:"units"`
	ExpenseCategories []models.ExpenseCategory `json:"expense_categories"`
	PaymentMethods    []string                 `json:"payment_methods"`
	Today             models.Date              `json:"today"`
	BusinessName      string                   `json:"business_name"`
	GST               LookupGST                `json:"gst"`
	InvoiceLayout     string                   `json:"invoice_layout"`
}

// Lookups feeds every picker in the app; it contains nothing sensitive.
func (s *App) Lookups(ctx context.Context) (*Lookups, error) {
	db := s.db(ctx)
	today, st, err := s.today(db)
	if err != nil {
		return nil, err
	}
	out := Lookups{PaymentMethods: paymentMethods, Today: models.NewDate(today), BusinessName: st.BusinessName, GST: lookupGST(st), InvoiceLayout: st.InvoiceLayout}
	for _, q := range []any{&out.ItemCategories, &out.Units, &out.ExpenseCategories} {
		if err := db.Order("sort, lower(name)").Find(q).Error; err != nil {
			return nil, err
		}
	}
	return &out, nil
}

type LookupInput struct {
	Name        string `json:"name" binding:"required,max=60"`
	IsActive    *bool  `json:"is_active"`
	Scope       string `json:"scope"`        // expense categories only
	ReportGroup string `json:"report_group"` // expense categories only
}

// SaveLookup adds or edits a row of one of the small lists. id nil = add.
func (s *App) SaveLookup(ctx context.Context, a *Actor, kind string, id *uuid.UUID, in LookupInput) (any, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, Invalid("Name is required")
	}
	active := in.IsActive == nil || *in.IsActive
	perm := "items.update"
	var row any
	set := func() {}
	switch kind {
	case "item-categories":
		r := &models.ItemCategory{Sort: 100}
		row, set = r, func() { r.Name, r.IsActive = name, active }
	case "units":
		r := &models.Unit{Sort: 100}
		row, set = r, func() { r.Name, r.IsActive = name, active }
	case "expense-categories":
		perm = "business_expenses.manage"
		if in.Scope == "" {
			in.Scope = "both"
		}
		if in.ReportGroup == "" {
			in.ReportGroup = "other"
		}
		if err := oneOf("Used for", in.Scope, "event", "business", "both"); err != nil {
			return nil, err
		}
		if err := oneOf("Report group", in.ReportGroup, "groceries", "labour", "transport", "equipment", "overhead", "miscellaneous", "other", groupGST); err != nil {
			return nil, err
		}
		r := &models.ExpenseCategory{Sort: 100}
		row, set = r, func() { r.Name, r.IsActive, r.Scope, r.ReportGroup = name, active, in.Scope, in.ReportGroup }
	default:
		return nil, NotFound("List")
	}
	if err := a.Require(perm); err != nil {
		return nil, err
	}
	err := s.tx(ctx, func(tx *gorm.DB) error {
		action, before, old := "create", models.JSON(nil), ""
		if id != nil {
			if err := forUpdate(tx).First(row, "id = ?", *id).Error; err != nil {
				return orNotFound(err, "Entry")
			}
			action, before = "update", toJSON(row)
			old = groupOf(row)
		}
		set()
		if (old == groupGST) != (groupOf(row) == groupGST) {
			return Invalid("The report group for GST payments can't be changed or added here")
		}
		if err := tx.Save(row).Error; err != nil {
			return orDuplicate(err, "That name already exists")
		}
		e := Entry{Action: action, Type: strings.ReplaceAll(kind, "-", "_"), ID: name, Summary: "Saved " + name + " in " + strings.ReplaceAll(kind, "-", " "), After: row}
		if before != nil {
			e.Before = before
		}
		return audit(tx, a, e)
	})
	return row, err
}

// ── Customers ───────────────────────────────────────────────────────────────

type CustomerInput struct {
	Name    string `json:"name" binding:"required,max=120"`
	Phone   string `json:"phone" binding:"max=40"`
	Email   string `json:"email" binding:"max=200"`
	Address string `json:"address" binding:"max=500"`
	Notes   string `json:"notes" binding:"max=2000"`
	// Absent = leave as it is; older apps don't send it.
	TaxID *string `json:"tax_id"`
}

func (s *App) Customers(ctx context.Context, a *Actor, search string, p Page) (*List[models.Customer], error) {
	if err := a.Require("customers.view"); err != nil {
		return nil, err
	}
	q := s.db(ctx).Model(&models.Customer{})
	if search != "" {
		q = q.Where("name ILIKE ? OR phone LIKE ? OR email ILIKE ?", like(search), like(search), like(search))
	}
	out := List[models.Customer]{Data: []models.Customer{}}
	if err := q.Count(&out.Total).Error; err != nil {
		return nil, err
	}
	return &out, p.apply(q.Order("lower(name), id")).Find(&out.Data).Error
}

type CustomerDetail struct {
	models.Customer
	Events      []EventView      `json:"events"`
	TotalBilled *decimal.Decimal `json:"total_billed,omitempty"`
	Outstanding *decimal.Decimal `json:"outstanding,omitempty"`
	Payments    []PaymentView    `json:"payments,omitempty"`
}

func (s *App) Customer(ctx context.Context, a *Actor, id uuid.UUID) (*CustomerDetail, error) {
	if err := a.Require("customers.view"); err != nil {
		return nil, err
	}
	db := s.db(ctx)
	var out CustomerDetail
	if err := db.First(&out.Customer, "id = ?", id).Error; err != nil {
		return nil, orNotFound(err, "Customer")
	}
	var events []models.Event
	if err := visibleEvents(db, a).Preload("Customer").Where("customer_id = ?", id).Order("event_date DESC").Find(&events).Error; err != nil {
		return nil, err
	}
	var err error
	if out.Events, err = s.views(db, a, events); err != nil {
		return nil, err
	}
	if a.Can("events.view_financials") {
		billed, due := decimal.Zero, decimal.Zero
		for _, e := range out.Events {
			if committed(e.Status) {
				billed, due = billed.Add(e.Financials.Total), due.Add(e.Financials.Outstanding)
			}
		}
		out.TotalBilled, out.Outstanding = &billed, &due
	}
	if a.Can("payments.view") {
		ids := make([]uuid.UUID, len(events))
		for i := range events {
			ids[i] = events[i].ID
		}
		if out.Payments, err = paymentViews(db, "p.event_id IN ?", append(ids, uuid.Nil)); err != nil {
			return nil, err
		}
	}
	return &out, nil
}

func (s *App) SaveCustomer(ctx context.Context, a *Actor, id *uuid.UUID, in CustomerInput) (*models.Customer, error) {
	if err := a.Require("customers.manage"); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, Invalid("Name is required")
	}
	if in.TaxID != nil {
		no, err := cleanGSTIN(*in.TaxID)
		if err != nil {
			return nil, err
		}
		in.TaxID = &no
	}
	var c models.Customer
	err := s.tx(ctx, func(tx *gorm.DB) error {
		action, before := "create", any(nil)
		if id != nil {
			if err := forUpdate(tx).First(&c, "id = ?", *id).Error; err != nil {
				return orNotFound(err, "Customer")
			}
			action, before = "update", c
		}
		c.Name, c.Phone, c.Email = in.Name, cleanPhone(in.Phone), strings.TrimSpace(in.Email)
		c.Address, c.Notes = strings.TrimSpace(in.Address), strings.TrimSpace(in.Notes)
		if in.TaxID != nil {
			c.TaxID = *in.TaxID
		}
		if err := tx.Save(&c).Error; err != nil {
			return orDuplicate(err, "A customer with that phone number already exists")
		}
		return audit(tx, a, Entry{Action: action, Type: "customer", ID: c.ID, Summary: "Saved customer " + c.Name, Before: before, After: c})
	})
	return &c, err
}

// cleanPhone drops spacing so the same number is recognised however it is typed.
func cleanPhone(p string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '(' || r == ')' || r == '.' {
			return -1
		}
		return r
	}, p)
}

// ── Catalog ─────────────────────────────────────────────────────────────────

type ItemInput struct {
	Name         string           `json:"name" binding:"required,max=120"`
	CategoryID   uuid.UUID        `json:"category_id" binding:"required"`
	UnitID       uuid.UUID        `json:"unit_id" binding:"required"`
	Description  string           `json:"description" binding:"max=1000"`
	SellingPrice decimal.Decimal  `json:"selling_price"`
	CostPrice    *decimal.Decimal `json:"cost_price"`
	IsActive     *bool            `json:"is_active"`
}

type ItemFilter struct {
	Page
	Search     string `form:"search"`
	CategoryID string `form:"category_id"`
	Inactive   bool   `form:"inactive"`
}

func (s *App) Items(ctx context.Context, a *Actor, f ItemFilter) (*List[models.CatalogItem], error) {
	if err := a.Require("items.view"); err != nil {
		return nil, err
	}
	q := s.db(ctx).Model(&models.CatalogItem{})
	if !f.Inactive {
		q = q.Where("is_active")
	}
	if f.Search != "" {
		q = q.Where("name ILIKE ?", like(f.Search))
	}
	if f.CategoryID != "" {
		id, err := uuid.Parse(f.CategoryID)
		if err != nil {
			return nil, Invalid("Bad category")
		}
		q = q.Where("category_id = ?", id)
	}
	out := List[models.CatalogItem]{Data: []models.CatalogItem{}}
	if err := q.Count(&out.Total).Error; err != nil {
		return nil, err
	}
	if err := f.apply(q.Order("lower(name), id")).Preload("Category").Preload("Unit").Find(&out.Data).Error; err != nil {
		return nil, err
	}
	if !a.Can("items.update") { // what things cost the business is not for everyone
		for i := range out.Data {
			out.Data[i].CostPrice = nil
		}
	}
	return &out, nil
}

func (s *App) SaveItem(ctx context.Context, a *Actor, id *uuid.UUID, in ItemInput) (*models.CatalogItem, error) {
	perm := "items.create"
	if id != nil {
		perm = "items.update"
	}
	if err := a.Require(perm); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, Invalid("Name is required")
	}
	if err := money("Selling price", in.SellingPrice, true); err != nil {
		return nil, err
	}
	if in.CostPrice != nil {
		if err := money("Cost price", *in.CostPrice, true); err != nil {
			return nil, err
		}
	}
	var it models.CatalogItem
	err := s.tx(ctx, func(tx *gorm.DB) error {
		action, before := "create", any(nil)
		it.IsActive = true
		if id != nil {
			if err := forUpdate(tx).First(&it, "id = ?", *id).Error; err != nil {
				return orNotFound(err, "Item")
			}
			action, before = "update", it
		}
		if in.IsActive != nil && *in.IsActive != it.IsActive {
			if err := a.Require("items.delete"); err != nil {
				return err
			}
			it.IsActive = *in.IsActive
		}
		var cat models.ItemCategory
		var unit models.Unit
		if err := tx.First(&cat, "id = ?", in.CategoryID).Error; err != nil {
			return orNotFound(err, "Category")
		}
		if err := tx.First(&unit, "id = ?", in.UnitID).Error; err != nil {
			return orNotFound(err, "Unit")
		}
		it.Name, it.CategoryID, it.UnitID, it.Description = in.Name, in.CategoryID, in.UnitID, strings.TrimSpace(in.Description)
		it.SellingPrice, it.CostPrice = in.SellingPrice, in.CostPrice
		if err := tx.Omit("Category", "Unit").Save(&it).Error; err != nil {
			return orDuplicate(err, "An item with that name already exists")
		}
		it.Category, it.Unit = &cat, &unit
		return audit(tx, a, Entry{Action: action, Type: "catalog_item", ID: it.ID, Summary: "Saved catalog item " + it.Name, Before: before, After: it})
	})
	return &it, err
}

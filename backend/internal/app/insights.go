package app

import (
	"context"
	"slices"
	"strings"

	"cateringapp/internal/finance"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Insights breaks the same events the report counts down by customer, kind of
// event, guest and item. Overheads belong to no single event, so profit here is
// before them.
type Insights struct {
	Report    *Report     `json:"report"`
	Average   *PerGuest   `json:"average"` // across events with a guest count
	PerGuest  []PerGuest  `json:"per_guest"`
	Types     []EventPart `json:"types"`
	Customers []EventPart `json:"customers"`
	Items     []ItemSales `json:"items"`
}

type EventPart struct {
	Name     string           `json:"name"`
	Events   int              `json:"events"`
	Revenue  decimal.Decimal  `json:"revenue"`
	Expenses decimal.Decimal  `json:"expenses"`
	Profit   decimal.Decimal  `json:"profit"`
	Margin   *decimal.Decimal `json:"margin"`
}

type PerGuest struct {
	ID     *uuid.UUID      `json:"id,omitempty"`
	Name   string          `json:"name"`
	Guests int             `json:"guests"`
	Price  decimal.Decimal `json:"price"`
	Cost   decimal.Decimal `json:"cost"`
	Profit decimal.Decimal `json:"profit"`
}

type ItemSales struct {
	ID       uuid.UUID        `json:"id"`
	Name     string           `json:"name"`
	Unit     string           `json:"unit"`
	Events   int              `json:"events"`
	Quantity decimal.Decimal  `json:"quantity"`
	Revenue  decimal.Decimal  `json:"revenue"`
	Average  decimal.Decimal  `json:"average"` // price actually charged
	Lowest   decimal.Decimal  `json:"lowest"`
	Highest  decimal.Decimal  `json:"highest"`
	Price    decimal.Decimal  `json:"price"` // in the catalog today
	Cost     *decimal.Decimal `json:"cost"`
	Margin   *decimal.Decimal `json:"margin"` // of the average price over the cost
}

func perGuest(name string, guests int, revenue, cost decimal.Decimal) PerGuest {
	n := decimal.NewFromInt(int64(guests))
	p := PerGuest{Name: name, Guests: guests, Price: revenue.DivRound(n, 2), Cost: cost.DivRound(n, 2)}
	p.Profit = p.Price.Sub(p.Cost)
	return p
}

func (s *App) Insights(ctx context.Context, a *Actor, q ReportQuery) (*Insights, error) {
	q.Basis = BasisEvent
	r, err := s.Report(ctx, a, q)
	if err != nil {
		return nil, err
	}
	out := &Insights{Report: r, PerGuest: []PerGuest{}, Types: []EventPart{}, Customers: []EventPart{}, Items: []ItemSales{}}
	var counted []ReportEvent
	var ids []uuid.UUID
	for _, e := range r.Events {
		if e.Counted {
			counted, ids = append(counted, e), append(ids, e.ID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	db := s.db(ctx)
	var rows []struct {
		ID         uuid.UUID
		CustomerID uuid.UUID
		EventType  string
		Guests     int
	}
	if err := db.Raw(`SELECT id, customer_id, event_type, guests FROM events WHERE id IN ?`, ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	types, customers := map[string]*EventPart{}, map[string]*EventPart{}
	put := func(m map[string]*EventPart, key, name string, e ReportEvent) {
		p := m[key]
		if p == nil {
			p = &EventPart{Name: name}
			m[key] = p
		}
		p.Events++
		p.Revenue, p.Expenses, p.Profit = p.Revenue.Add(e.NetRevenue), p.Expenses.Add(e.Expenses), p.Profit.Add(e.Profit)
	}
	guests, revenue, cost := 0, decimal.Zero, decimal.Zero
	for _, e := range counted {
		for _, x := range rows {
			if x.ID != e.ID {
				continue
			}
			kind := strings.TrimSpace(x.EventType)
			if kind == "" {
				kind = "Not set"
			}
			put(types, strings.ToLower(kind), kind, e)
			put(customers, x.CustomerID.String(), e.Customer, e)
			if x.Guests > 0 && e.Status != finance.Cancelled {
				p := perGuest(e.Name, x.Guests, e.NetRevenue, e.Expenses)
				p.ID = &e.ID
				out.PerGuest = append(out.PerGuest, p)
				guests, revenue, cost = guests+x.Guests, revenue.Add(e.NetRevenue), cost.Add(e.Expenses)
			}
		}
	}
	if guests > 0 {
		p := perGuest("Average", guests, revenue, cost)
		out.Average = &p
	}
	list := func(m map[string]*EventPart) (v []EventPart) {
		for _, p := range m {
			p.Margin = finance.Margin(p.Profit, p.Revenue)
			v = append(v, *p)
		}
		slices.SortFunc(v, func(x, y EventPart) int {
			if c := y.Profit.Cmp(x.Profit); c != 0 {
				return c
			}
			return strings.Compare(x.Name, y.Name)
		})
		return v
	}
	out.Types, out.Customers = list(types), list(customers)

	// Only events priced by their items: a package price can't be split fairly.
	if err := db.Raw(`SELECT c.id, c.name, u.name AS unit, count(DISTINCT i.event_id) AS events, sum(i.quantity) AS quantity, sum(i.total) AS revenue,
		round(sum(i.total) / sum(i.quantity), 2) AS average, min(i.unit_price) AS lowest, max(i.unit_price) AS highest, c.selling_price AS price, c.cost_price AS cost
		FROM event_items i JOIN events e ON e.id = i.event_id JOIN catalog_items c ON c.id = i.catalog_item_id JOIN units u ON u.id = c.unit_id
		WHERE i.event_id IN ? AND e.agreed_amount IS NULL AND e.status <> 'cancelled'
		GROUP BY c.id, u.name ORDER BY sum(i.total) DESC, c.name LIMIT 50`, ids).Scan(&out.Items).Error; err != nil {
		return nil, err
	}
	see := a.Can("items.update") // same rule as the catalog
	for i := range out.Items {
		x := &out.Items[i]
		if !see {
			x.Cost = nil
		}
		if x.Cost != nil {
			x.Margin = finance.Margin(x.Average.Sub(*x.Cost), x.Average)
		}
	}
	return out, nil
}

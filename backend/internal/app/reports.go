package app

import (
	"context"
	"sort"
	"time"

	"cateringapp/internal/finance"
	"cateringapp/internal/models"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Two ways of looking at the same business, never mixed:
//
//	event       - what each event earned and cost, filed under the EVENT's date,
//	              plus overheads by the date they were incurred. Answers "did we profit?"
//	transaction - money that actually moved in and out, filed under the date it
//	              MOVED. Answers "where did the cash go?"
const (
	BasisEvent       = "event"
	BasisTransaction = "transaction"
)

type ReportQuery struct {
	Preset          string `form:"preset"`
	From            string `form:"from"`
	To              string `form:"to"`
	Basis           string `form:"basis"`
	IncludeUpcoming bool   `form:"include_upcoming"` // event basis: add estimates for unfinished events
}

type Totals struct {
	Income           decimal.Decimal  `json:"income"`
	EventExpenses    decimal.Decimal  `json:"event_expenses"`
	GrossProfit      decimal.Decimal  `json:"gross_profit"`
	BusinessExpenses decimal.Decimal  `json:"business_expenses"`
	TotalExpenses    decimal.Decimal  `json:"total_expenses"`
	Net              decimal.Decimal  `json:"net"`
	Margin           *decimal.Decimal `json:"margin"`
}

func (t *Totals) finish() {
	t.GrossProfit = t.Income.Sub(t.EventExpenses)
	t.TotalExpenses = t.EventExpenses.Add(t.BusinessExpenses)
	t.Net = t.Income.Sub(t.TotalExpenses)
	t.Margin = finance.Margin(t.Net, t.Income)
}

type CategoryTotal struct {
	Name   string          `json:"name"`
	Group  string          `json:"group"`
	Amount decimal.Decimal `json:"amount"`
	Share  decimal.Decimal `json:"share"` // percent of total expenses
}
type GroupTotal struct {
	Group  string          `json:"group"`
	Amount decimal.Decimal `json:"amount"`
}
type TrendPoint struct {
	Label    string          `json:"label"`
	From     models.Date     `json:"from"`
	To       models.Date     `json:"to"`
	Income   decimal.Decimal `json:"income"`
	Expenses decimal.Decimal `json:"expenses"`
	Net      decimal.Decimal `json:"net"`
}
type ReportEvent struct {
	ID       uuid.UUID   `json:"id"`
	Name     string      `json:"name"`
	Customer string      `json:"customer"`
	Date     models.Date `json:"date"`
	Status   string      `json:"status"`
	finance.EventSummary
	Counted bool `json:"counted"` // included in the totals above
}
type ReportExpense struct {
	ID        uuid.UUID       `json:"id"`
	EventID   *uuid.UUID      `json:"event_id"`
	EventName string          `json:"event_name"`
	Title     string          `json:"title"`
	Category  string          `json:"category"`
	Grp       string          `json:"-"`
	Date      models.Date     `json:"date"`
	Amount    decimal.Decimal `json:"amount"`
}
type EventCounts struct {
	Total           int `json:"total"`
	Enquiries       int `json:"enquiries"`
	Confirmed       int `json:"confirmed"`
	InProgress      int `json:"in_progress"`
	Completed       int `json:"completed"`
	Cancelled       int `json:"cancelled"`
	Upcoming        int `json:"upcoming"`
	Profitable      int `json:"profitable"`
	LossMaking      int `json:"loss_making"`
	FullyPaid       int `json:"fully_paid"`
	PartiallyPaid   int `json:"partially_paid"`
	Unpaid          int `json:"unpaid"`
	NeedsCompletion int `json:"needs_completion"` // date passed but still open, so not in actual profit yet
}

// Money received, by the date it was received, whatever the basis.
type PaymentTotals struct {
	Advances  decimal.Decimal `json:"advances"`
	Payments  decimal.Decimal `json:"payments"`
	Refunds   decimal.Decimal `json:"refunds"`
	Collected decimal.Decimal `json:"collected"`
}

type Report struct {
	Basis           string            `json:"basis"`
	IncludeUpcoming bool              `json:"include_upcoming"`
	Preset          string            `json:"preset"`
	From            models.Date       `json:"from"`
	To              models.Date       `json:"to"`
	Labels          map[string]string `json:"labels"`
	Totals          Totals            `json:"totals"`
	Estimate        *Totals           `json:"estimate"` // event basis: including unfinished events
	Previous        Totals            `json:"previous"`
	PreviousFrom    models.Date       `json:"previous_from"`
	PreviousTo      models.Date       `json:"previous_to"`
	Discounts       decimal.Decimal   `json:"discounts"`
	Additional      decimal.Decimal   `json:"additional_charges"`
	Payments        PaymentTotals     `json:"payments"`
	EventsCollected decimal.Decimal   `json:"events_collected"`   // paid so far for events in the period
	EventsDue       decimal.Decimal   `json:"events_outstanding"` // still owed for events in the period
	RefundsDue      decimal.Decimal   `json:"refunds_due"`
	ReceivableNow   decimal.Decimal   `json:"receivable_now"` // owed today across all events, any date
	UnpaidExpenses  decimal.Decimal   `json:"unpaid_expenses"`
	Groups          []GroupTotal      `json:"expense_groups"`
	Categories      []CategoryTotal   `json:"expense_categories"`
	LargestExpenses []ReportExpense   `json:"largest_expenses"`
	Counts          EventCounts       `json:"counts"`
	Events          []ReportEvent     `json:"events"`
	Trend           []TrendPoint      `json:"trend"`
	Monthly         []TrendPoint      `json:"monthly_trend"` // the 6 months ending with this period
	GST             *GSTReport        `json:"gst"`           // null when there is none
	used            []ReportExpense
}

var reportLabels = map[string]map[string]string{
	BasisEvent:       {"basis": "By event date", "income": "Revenue", "expenses": "Expenses", "net": "Net profit"},
	BasisTransaction: {"basis": "By payment date", "income": "Money in", "expenses": "Money out", "net": "Net cash flow"},
}

// ledger is everything that falls in a period on one basis.
type ledger struct {
	events   []ReportEvent   // event basis only
	income   []dated         // transaction basis only
	expenses []ReportExpense // Date is the accounting date for the basis
}
type dated struct {
	Date   models.Date
	Amount decimal.Decimal
}

func (s *App) loadLedger(tx *gorm.DB, p finance.Period, basis string) (*ledger, error) {
	from, to := models.NewDate(p.From), models.NewDate(p.To)
	const expenseCols = `SELECT x.id, x.event_id, coalesce(e.name,'') AS event_name, x.title, c.name AS category, c.report_group AS grp, x.amount, `
	const expenseFrom = ` AS date FROM expenses x JOIN expense_categories c ON c.id = x.category_id
		LEFT JOIN events e ON e.id = x.event_id WHERE x.deleted_at IS NULL AND `
	l := &ledger{}
	if basis == BasisTransaction {
		if err := tx.Raw(`SELECT payment_date AS date, sum(signed) AS amount FROM payments WHERE payment_date BETWEEN ? AND ? GROUP BY 1`, from, to).Scan(&l.income).Error; err != nil {
			return nil, err
		}
		return l, tx.Raw(expenseCols+`x.paid_date`+expenseFrom+`x.paid_date BETWEEN ? AND ?`, from, to).Scan(&l.expenses).Error
	}
	var rows []models.Event
	if err := tx.Preload("Customer", func(q *gorm.DB) *gorm.DB { return q.Unscoped() }).
		Where("event_date BETWEEN ? AND ?", from, to).Order("event_date, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	inputs, err := loadInputs(tx, rows)
	if err != nil {
		return nil, err
	}
	for _, e := range rows {
		re := ReportEvent{ID: e.ID, Name: e.Name, Date: e.EventDate, Status: e.Status, EventSummary: finance.Event(inputs[e.ID])}
		if e.Customer != nil {
			re.Customer = e.Customer.Name
		}
		l.events = append(l.events, re)
	}
	// An event's costs follow the event's date even if they were paid months later;
	// overheads follow their own. Each expense matches exactly one side of the OR.
	return l, tx.Raw(expenseCols+`coalesce(e.event_date, x.expense_date)`+expenseFrom+
		`((x.event_id IS NULL AND x.expense_date BETWEEN ? AND ?) OR (e.deleted_at IS NULL AND e.event_date BETWEEN ? AND ?))`,
		from, to, from, to).Scan(&l.expenses).Error
}

// counts says whether an event's money belongs in the totals.
func counts(status string, upcoming bool) bool {
	return finance.Recognized(status) || (upcoming && finance.Committed(status))
}

// slice filters the ledger to p and to what counts, returning totals and the
// expenses behind them, so totals and breakdowns always agree.
func (l *ledger) slice(p finance.Period, basis string, upcoming bool) (Totals, []ReportExpense) {
	var t Totals
	counted := map[uuid.UUID]bool{}
	for _, e := range l.events {
		// Costs on an enquiry are real spending, so an estimate includes them too.
		counted[e.ID] = finance.Recognized(e.Status) || upcoming
		if p.Contains(e.Date.Time) && counts(e.Status, upcoming) {
			t.Income = t.Income.Add(e.NetRevenue)
		}
	}
	for _, d := range l.income {
		if p.Contains(d.Date.Time) {
			t.Income = t.Income.Add(d.Amount)
		}
	}
	var used []ReportExpense
	for _, x := range l.expenses {
		if !p.Contains(x.Date.Time) || (basis == BasisEvent && x.EventID != nil && !counted[*x.EventID]) {
			continue
		}
		// GST was never counted as income, so handing it over is not a cost. It
		// is still money that left, so the cash view shows it.
		if basis == BasisEvent && x.Grp == groupGST {
			continue
		}
		used = append(used, x)
		if x.EventID == nil {
			t.BusinessExpenses = t.BusinessExpenses.Add(x.Amount)
		} else {
			t.EventExpenses = t.EventExpenses.Add(x.Amount)
		}
	}
	t.finish()
	return t, used
}

func (l *ledger) trend(p finance.Period, basis string, upcoming bool, buckets []finance.Bucket) []TrendPoint {
	out := make([]TrendPoint, len(buckets))
	for i, b := range buckets {
		t, _ := l.slice(b.Period, basis, upcoming)
		out[i] = TrendPoint{b.Label, models.NewDate(b.From), models.NewDate(b.To), t.Income, t.TotalExpenses, t.Net}
	}
	return out
}

func (s *App) Report(ctx context.Context, a *Actor, q ReportQuery) (*Report, error) {
	if err := a.Require("reports.view", "events.view_all", "events.view_financials"); err != nil {
		return nil, err
	}
	if q.Basis == "" {
		q.Basis = BasisEvent
	}
	if err := oneOf("Basis", q.Basis, BasisEvent, BasisTransaction); err != nil {
		return nil, err
	}
	if q.Basis == BasisTransaction {
		q.IncludeUpcoming = false
	}
	var r *Report
	// One snapshot, so every figure on the page describes the same moment.
	err := s.db(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY").Error; err != nil {
			return err
		}
		today, st, err := s.today(tx)
		if err != nil {
			return err
		}
		p, err := resolvePeriod(&q, today, time.Weekday(st.WeekStartsOn))
		if err != nil {
			return err
		}
		r, err = s.buildReport(tx, q, p, today, time.Weekday(st.WeekStartsOn))
		return err
	})
	return r, err
}

func resolvePeriod(q *ReportQuery, today time.Time, week time.Weekday) (finance.Period, error) {
	if q.Preset != "custom" && q.From == "" && q.To == "" {
		if q.Preset == "" {
			q.Preset = "this_month"
		}
		p, err := finance.Preset(q.Preset, today, week)
		if err != nil {
			return p, Invalid(err.Error())
		}
		return p, nil
	}
	q.Preset = "custom"
	from, err := models.ParseDate(q.From)
	if err != nil {
		return finance.Period{}, Invalid("Choose a start date")
	}
	to, err := models.ParseDate(q.To)
	if err != nil {
		return finance.Period{}, Invalid("Choose an end date")
	}
	p := finance.Period{From: from.Time, To: to.Time}
	if to.Before(from.Time) {
		return p, Invalid("The end date is before the start date")
	}
	if p.Days() > 3660 {
		return p, Invalid("Choose a range of at most 10 years")
	}
	return p, nil
}

func (s *App) buildReport(tx *gorm.DB, q ReportQuery, p finance.Period, today time.Time, week time.Weekday) (*Report, error) {
	prev := p.Previous()
	r := &Report{Basis: q.Basis, IncludeUpcoming: q.IncludeUpcoming, Preset: q.Preset, From: models.NewDate(p.From), To: models.NewDate(p.To),
		PreviousFrom: models.NewDate(prev.From), PreviousTo: models.NewDate(prev.To), Labels: reportLabels[q.Basis],
		Groups: []GroupTotal{}, Categories: []CategoryTotal{}, LargestExpenses: []ReportExpense{}, Events: []ReportEvent{}}

	cur, err := s.loadLedger(tx, p, q.Basis)
	if err != nil {
		return nil, err
	}
	var used []ReportExpense
	r.Totals, used = cur.slice(p, q.Basis, q.IncludeUpcoming)
	r.Trend = cur.trend(p, q.Basis, q.IncludeUpcoming, p.Buckets(week))
	if q.Basis == BasisEvent {
		est, _ := cur.slice(p, q.Basis, true)
		r.Estimate = &est
	}
	old, err := s.loadLedger(tx, prev, q.Basis)
	if err != nil {
		return nil, err
	}
	r.Previous, _ = old.slice(prev, q.Basis, q.IncludeUpcoming)

	y, m, _ := p.To.Date()
	six := finance.Period{From: finance.Day(y, m-5, 1), To: finance.Day(y, m+1, 0)}
	half, err := s.loadLedger(tx, six, q.Basis)
	if err != nil {
		return nil, err
	}
	var months []finance.Bucket
	for i := -5; i <= 0; i++ {
		f := finance.Day(y, m+time.Month(i), 1)
		months = append(months, finance.Bucket{Label: f.Format("Jan"), Period: finance.Period{From: f, To: finance.Day(y, m+time.Month(i)+1, 0)}})
	}
	r.Monthly = half.trend(six, q.Basis, q.IncludeUpcoming, months)

	breakdown(r, used)

	// Events held in the period. The transaction view lists them too, for context.
	evs := cur.events
	if q.Basis == BasisTransaction {
		l, err := s.loadLedger(tx, p, BasisEvent)
		if err != nil {
			return nil, err
		}
		evs = l.events
	}
	summariseEvents(r, evs, today)

	if err := tx.Raw(`SELECT coalesce(sum(p.signed) FILTER (WHERE coalesce(o.kind, p.kind) = 'advance'), 0),
		coalesce(sum(p.signed) FILTER (WHERE coalesce(o.kind, p.kind) = 'payment'), 0),
		-coalesce(sum(p.signed) FILTER (WHERE coalesce(o.kind, p.kind) = 'refund'), 0), coalesce(sum(p.signed), 0)
		FROM payments p LEFT JOIN payments o ON o.id = p.reverses_id WHERE p.payment_date BETWEEN ? AND ?`, r.From, r.To).Row().
		Scan(&r.Payments.Advances, &r.Payments.Payments, &r.Payments.Refunds, &r.Payments.Collected); err != nil {
		return nil, err
	}
	if err := tx.Raw(`SELECT coalesce(sum(x.amount), 0) FROM expenses x LEFT JOIN events e ON e.id = x.event_id
		WHERE x.deleted_at IS NULL AND e.deleted_at IS NULL AND x.paid_date IS NULL AND x.expense_date <= ?`, r.To).Row().Scan(&r.UnpaidExpenses); err != nil {
		return nil, err
	}
	if r.GST, err = gstReport(tx, r); err != nil {
		return nil, err
	}
	r.ReceivableNow, err = receivable(tx)
	return r, err
}

func receivable(tx *gorm.DB) (decimal.Decimal, error) {
	total := decimal.Zero
	var open []models.Event
	if err := tx.Where("status IN ('confirmed','in_progress','completed','cancelled')").Find(&open).Error; err != nil {
		return total, err
	}
	in, err := loadInputs(tx, open)
	if err != nil {
		return total, err
	}
	for _, e := range open {
		total = total.Add(finance.Event(in[e.ID]).Outstanding)
	}
	return total, nil
}

func breakdown(r *Report, used []ReportExpense) {
	cats, groups := map[string]*CategoryTotal{}, map[string]decimal.Decimal{}
	for _, x := range used {
		c := cats[x.Category]
		if c == nil {
			c = &CategoryTotal{Name: x.Category, Group: x.Grp}
			cats[x.Category] = c
		}
		c.Amount = c.Amount.Add(x.Amount)
		groups[x.Grp] = groups[x.Grp].Add(x.Amount)
	}
	for _, c := range cats {
		c.Share = c.Amount.Mul(decimal.NewFromInt(100)).DivRound(r.Totals.TotalExpenses, 1)
		r.Categories = append(r.Categories, *c)
	}
	sort.Slice(r.Categories, func(i, j int) bool {
		a, b := r.Categories[i], r.Categories[j]
		if a.Amount.Equal(b.Amount) {
			return a.Name < b.Name
		}
		return a.Amount.GreaterThan(b.Amount)
	})
	for g, v := range groups {
		r.Groups = append(r.Groups, GroupTotal{g, v})
	}
	sort.Slice(r.Groups, func(i, j int) bool { return r.Groups[i].Amount.GreaterThan(r.Groups[j].Amount) })
	sort.SliceStable(used, func(i, j int) bool { return used[i].Amount.GreaterThan(used[j].Amount) })
	r.used = used
	r.LargestExpenses = append(r.LargestExpenses, used[:min(len(used), 5)]...)
}

func summariseEvents(r *Report, evs []ReportEvent, today time.Time) {
	c := &r.Counts
	for _, e := range evs {
		e.Counted = r.Basis == BasisEvent && counts(e.Status, r.IncludeUpcoming)
		r.Events = append(r.Events, e)
		c.Total++
		switch e.Status {
		case finance.Confirmed:
			c.Confirmed++
		case finance.InProgress:
			c.InProgress++
		case finance.Completed:
			c.Completed++
		case finance.Cancelled:
			c.Cancelled++
		default:
			c.Enquiries++
		}
		if e.Counted {
			r.Discounts, r.Additional = r.Discounts.Add(e.Discount), r.Additional.Add(e.AdditionalCharges)
		}
		if !finance.Committed(e.Status) {
			continue
		}
		if !finance.Recognized(e.Status) {
			if e.Date.Before(today) {
				c.NeedsCompletion++
			} else {
				c.Upcoming++
			}
		}
		if e.Status == finance.Completed {
			if e.Profit.IsNegative() {
				c.LossMaking++
			} else if e.Profit.IsPositive() {
				c.Profitable++
			}
		}
		r.EventsCollected = r.EventsCollected.Add(e.Collected)
		r.EventsDue = r.EventsDue.Add(e.Outstanding)
		r.RefundsDue = r.RefundsDue.Add(e.RefundDue)
		switch e.PaymentStatus {
		case "fully_paid":
			c.FullyPaid++
		case "partially_paid":
			c.PartiallyPaid++
		case "unpaid":
			c.Unpaid++
		}
	}
}

// ReportExpenses lists the exact expenses behind a report's figures, largest
// first, so tapping a category always adds up to the number that was tapped.
func (s *App) ReportExpenses(ctx context.Context, a *Actor, q ReportQuery, category string) ([]ReportExpense, error) {
	r, err := s.Report(ctx, a, q)
	if err != nil {
		return nil, err
	}
	out := []ReportExpense{}
	for _, x := range r.used {
		if category == "" || x.Category == category {
			out = append(out, x)
		}
	}
	return out, nil
}

// RequireExport gates PDF and CSV downloads on top of Report's own checks.
func (a *Actor) RequireExport() error { return a.Require("reports.export") }

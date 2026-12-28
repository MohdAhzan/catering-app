// Package finance holds every money formula in the system. It is pure: no
// database, no clock. Anything that shows a total must get it from here.
package finance

import "github.com/shopspring/decimal"

type D = decimal.Decimal

var hundred = decimal.NewFromInt(100)

const (
	Inquiry    = "inquiry"
	Quotation  = "quotation_pending"
	Confirmed  = "confirmed"
	InProgress = "in_progress"
	Completed  = "completed"
	Cancelled  = "cancelled"
)

// Recognized: the event's result is final, so it counts as actual revenue.
func Recognized(status string) bool { return status == Completed || status == Cancelled }

// Committed: the customer owes us money for it.
func Committed(status string) bool {
	return status == Confirmed || status == InProgress || Recognized(status)
}

// EventInput is the raw data recorded against one event.
type EventInput struct {
	Status          string
	Agreed          *D // nil = price comes from the item list
	ItemsTotal      D
	Discount        D
	Additional      D
	CancellationFee D
	Expenses        D
	Collected       D // advances + payments - refunds, net of corrections
	Refunded        D
	GST             *GST // nil = no GST on this event
}

type EventSummary struct {
	PriceSource       string `json:"price_source"` // "agreed" or "items"
	ItemsTotal        D      `json:"items_total"`
	BaseAmount        D      `json:"base_amount"`
	AdditionalCharges D      `json:"additional_charges"`
	Discount          D      `json:"discount"`
	NetRevenue        D      `json:"net_revenue"` // never includes GST
	GSTRate           *D     `json:"gst_rate"`    // null = no GST
	GSTInclusive      bool   `json:"gst_inclusive"`
	CGST              D      `json:"cgst"`
	SGST              D      `json:"sgst"`
	IGST              D      `json:"igst"`
	GST               D      `json:"gst"`
	Total             D      `json:"total"` // what the customer owes: revenue + GST
	Expenses          D      `json:"expenses"`
	Profit            D      `json:"profit"`
	Margin            *D     `json:"margin"` // percent; null when there is no revenue
	Collected         D      `json:"collected"`
	Outstanding       D      `json:"outstanding"`
	RefundDue         D      `json:"refund_due"`
	PaymentStatus     string `json:"payment_status"`
	IsActual          bool   `json:"is_actual"` // false = estimate, event not finished
}

// ItemTotal = quantity x unit price, rounded to paise.
func ItemTotal(qty, price D) D { return qty.Mul(price).Round(2) }

func Margin(profit, revenue D) *D {
	if !revenue.IsPositive() {
		return nil
	}
	m := profit.Mul(hundred).DivRound(revenue, 1)
	return &m
}

func Event(in EventInput) EventSummary {
	s := EventSummary{
		PriceSource: "items", ItemsTotal: in.ItemsTotal, BaseAmount: in.ItemsTotal,
		AdditionalCharges: in.Additional, Discount: in.Discount,
		Expenses: in.Expenses, Collected: in.Collected, IsActual: Recognized(in.Status),
	}
	if in.Agreed != nil {
		s.PriceSource, s.BaseAmount = "agreed", *in.Agreed
	}
	s.NetRevenue = s.BaseAmount.Add(in.Additional).Sub(in.Discount)
	if in.Status == Cancelled {
		// A cancelled event earns only what the business keeps.
		s.AdditionalCharges, s.Discount = decimal.Zero, decimal.Zero
		s.BaseAmount, s.NetRevenue = in.CancellationFee, in.CancellationFee
	}
	s.Total = s.NetRevenue
	if in.GST != nil {
		// What is kept on a cancelled event is a round sum with the tax inside it.
		s.GSTRate, s.GSTInclusive = &in.GST.Rate, in.GST.Inclusive || in.Status == Cancelled
		t := in.GST.Split(s.NetRevenue, s.GSTInclusive)
		s.NetRevenue, s.CGST, s.SGST, s.IGST, s.GST = t.Taxable, t.CGST, t.SGST, t.IGST, t.Total
		s.Total = t.Taxable.Add(t.Total)
	}
	s.Profit = s.NetRevenue.Sub(in.Expenses)
	s.Margin = Margin(s.Profit, s.NetRevenue)

	balance := s.Total.Sub(in.Collected)
	if balance.IsPositive() {
		s.Outstanding = balance
	} else {
		s.RefundDue = balance.Neg()
	}
	switch {
	case !in.Collected.IsPositive() && in.Refunded.IsPositive():
		s.PaymentStatus = "refunded"
	case !s.Total.IsPositive() && in.Collected.IsZero():
		s.PaymentStatus = "nothing_due"
	case !in.Collected.IsPositive():
		s.PaymentStatus = "unpaid"
	case balance.IsPositive():
		s.PaymentStatus = "partially_paid"
	default:
		s.PaymentStatus = "fully_paid"
	}
	return s
}

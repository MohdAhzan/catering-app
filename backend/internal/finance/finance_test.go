package finance

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func d(s string) D  { return decimal.RequireFromString(s) }
func p(s string) *D { v := d(s); return &v }
func eq(t *testing.T, name string, got D, want string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Errorf("%s = %s, want %s", name, got, want)
	}
}

// The worked example in the specification.
func TestSpecExample(t *testing.T) {
	s := Event(EventInput{Status: Completed, Agreed: p("50000"), Additional: d("2000"), Discount: d("2000"),
		Expenses: d("25000"), Collected: d("20000")})
	eq(t, "net revenue", s.NetRevenue, "50000")
	eq(t, "outstanding", s.Outstanding, "30000")
	eq(t, "profit", s.Profit, "25000")
	eq(t, "margin", *s.Margin, "50")
	if s.PaymentStatus != "partially_paid" || !s.IsActual {
		t.Errorf("status %s actual %v", s.PaymentStatus, s.IsActual)
	}
}

func TestItemPricedEventAndExactness(t *testing.T) {
	eq(t, "0.1x3", ItemTotal(d("3"), d("0.10")), "0.30")
	eq(t, "half up", ItemTotal(d("1.5"), d("0.35")), "0.53")
	s := Event(EventInput{Status: Confirmed, ItemsTotal: d("1000.10"), Discount: d("0.10")})
	eq(t, "net", s.NetRevenue, "1000")
	if s.IsActual || s.PriceSource != "items" || s.PaymentStatus != "unpaid" {
		t.Errorf("%+v", s)
	}
}

func TestCancelledEarnsOnlyTheFee(t *testing.T) {
	s := Event(EventInput{Status: Cancelled, Agreed: p("50000"), Additional: d("500"), CancellationFee: d("5000"),
		Expenses: d("1200"), Collected: d("20000")})
	eq(t, "net", s.NetRevenue, "5000")
	eq(t, "profit", s.Profit, "3800")
	eq(t, "refund due", s.RefundDue, "15000")
	eq(t, "outstanding", s.Outstanding, "0")
}

func TestPaymentStatus(t *testing.T) {
	for _, c := range []struct{ collected, refunded, want string }{
		{"0", "0", "unpaid"}, {"1", "0", "partially_paid"}, {"100", "0", "fully_paid"},
		{"120", "0", "fully_paid"}, {"0", "100", "refunded"},
	} {
		s := Event(EventInput{Status: Confirmed, Agreed: p("100"), Collected: d(c.collected), Refunded: d(c.refunded)})
		if s.PaymentStatus != c.want {
			t.Errorf("collected %s refunded %s: %s, want %s", c.collected, c.refunded, s.PaymentStatus, c.want)
		}
	}
	if Event(EventInput{Status: Inquiry}).Margin != nil {
		t.Error("margin without revenue must be null, not zero or a crash")
	}
}

func TestPresets(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	// 20:00 UTC on 31 Jan is already 1 Feb in India.
	today := Today(time.Date(2026, 1, 31, 20, 0, 0, 0, time.UTC), ist)
	for name, want := range map[string]string{
		"today": "2026-02-01 2026-02-01", "yesterday": "2026-01-31 2026-01-31",
		"this_week": "2026-01-26 2026-02-01", "last_week": "2026-01-19 2026-01-25",
		"this_month": "2026-02-01 2026-02-28", "last_month": "2026-01-01 2026-01-31",
		"this_year": "2026-01-01 2026-12-31", "last_year": "2025-01-01 2025-12-31",
	} {
		r, err := Preset(name, today, time.Monday)
		got := r.From.Format("2006-01-02") + " " + r.To.Format("2006-01-02")
		if err != nil || got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
	if _, err := Preset("nope", today, time.Monday); err == nil {
		t.Error("unknown preset accepted")
	}
}

func TestPrevious(t *testing.T) {
	r := Period{Day(2026, 3, 1), Day(2026, 3, 31)}.Previous()
	if !r.From.Equal(Day(2026, 2, 1)) || !r.To.Equal(Day(2026, 2, 28)) {
		t.Errorf("month: %v", r)
	}
	r = Period{Day(2026, 3, 10), Day(2026, 3, 14)}.Previous()
	if !r.From.Equal(Day(2026, 3, 5)) || !r.To.Equal(Day(2026, 3, 9)) {
		t.Errorf("custom: %v", r)
	}
}

// Every day must land in exactly one bucket, or a chart would lose or double money.
func TestBucketsCoverEveryDayOnce(t *testing.T) {
	for _, pr := range []Period{
		{Day(2026, 2, 1), Day(2026, 2, 28)}, {Day(2026, 1, 1), Day(2026, 12, 31)},
		{Day(2026, 5, 6), Day(2026, 5, 9)}, {Day(2025, 11, 17), Day(2027, 2, 3)},
	} {
		n := 0
		bs := pr.Buckets(time.Monday)
		for i, b := range bs {
			n += b.Days()
			if i > 0 && !b.From.Equal(bs[i-1].To.AddDate(0, 0, 1)) {
				t.Errorf("gap or overlap at %v", b.From)
			}
		}
		if n != pr.Days() {
			t.Errorf("covered %d of %d days", n, pr.Days())
		}
	}
}

package finance

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestGSTAddedOnTop(t *testing.T) {
	s := Event(EventInput{Status: Completed, Agreed: p("50000"), Additional: d("2000"), Discount: d("2000"), Expenses: d("30000"), Collected: d("20000"), GST: &GST{Rate: d("5")}})
	eq(t, "revenue", s.NetRevenue, "50000")
	eq(t, "profit", s.Profit, "20000")
	eq(t, "cgst", s.CGST, "1250")
	eq(t, "sgst", s.SGST, "1250")
	eq(t, "igst", s.IGST, "0")
	eq(t, "customer owes", s.Total, "52500")
	eq(t, "outstanding", s.Outstanding, "32500")
}

func TestGSTInsideThePrice(t *testing.T) {
	s := Event(EventInput{Status: Completed, Agreed: p("52500"), Expenses: d("30000"), Collected: d("52500"), GST: &GST{Rate: d("5"), Inclusive: true, Interstate: true}})
	eq(t, "revenue", s.NetRevenue, "50000")
	eq(t, "igst", s.IGST, "2500")
	eq(t, "cgst", s.CGST, "0")
	eq(t, "customer owes", s.Total, "52500")
	eq(t, "profit", s.Profit, "20000")
	if s.PaymentStatus != "fully_paid" {
		t.Error(s.PaymentStatus)
	}
}

// Whatever the amount, the parts add up and the halves are equal.
func TestGSTAlwaysAddsUp(t *testing.T) {
	for _, rate := range []string{"5", "12", "18", "0.25", "28"} {
		for i := range int64(3000) {
			amount := decimal.New(i*37, -2)
			for _, inter := range []bool{false, true} {
				for _, incl := range []bool{false, true} {
					x := GST{Rate: d(rate), Interstate: inter}.Split(amount, incl)
					if !x.CGST.Equal(x.SGST) || !x.CGST.Add(x.SGST).Add(x.IGST).Equal(x.Total) || !x.Total.Equal(x.Total.Round(2)) || !x.Taxable.Equal(x.Taxable.Round(2)) {
						t.Fatalf("%s at %s%%: %+v", amount, rate, x)
					}
					if incl && !x.Taxable.Add(x.Total).Equal(amount) {
						t.Fatalf("inclusive %s changed: %+v", amount, x)
					}
				}
			}
		}
	}
}

// The amount kept is the amount kept; the tax comes out of it.
func TestGSTOnCancellationFee(t *testing.T) {
	s := Event(EventInput{Status: Cancelled, Agreed: p("50000"), CancellationFee: d("10500"), Collected: d("20000"), GST: &GST{Rate: d("5")}})
	eq(t, "customer owes", s.Total, "10500")
	eq(t, "revenue", s.NetRevenue, "10000")
	eq(t, "refund due", s.RefundDue, "9500")
}

func TestGSTIN(t *testing.T) {
	for v, ok := range map[string]bool{"27AAPFU0939F1ZV": true, "27AAPFU0939F1ZW": false, "27AAPFU0993F1ZV": false, "99AAPFU0939F1ZV": false, "": false, "27aapfu0939f1zv": false} {
		if ValidGSTIN(v) != ok {
			t.Errorf("%q: want %v", v, ok)
		}
	}
	if len(States) != 36 {
		t.Errorf("%d states and territories", len(States))
	}
}

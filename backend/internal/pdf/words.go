package pdf

import (
	"strings"

	"github.com/shopspring/decimal"
)

var ones = strings.Fields("Zero One Two Three Four Five Six Seven Eight Nine Ten Eleven Twelve Thirteen Fourteen Fifteen Sixteen Seventeen Eighteen Nineteen")
var tens = strings.Fields("- - Twenty Thirty Forty Fifty Sixty Seventy Eighty Ninety")

func words(n int64) string {
	switch {
	case n < 20:
		return ones[n]
	case n < 100:
		if n%10 == 0 {
			return tens[n/10]
		}
		return tens[n/10] + " " + ones[n%10]
	}
	for _, u := range []struct {
		size int64
		name string
	}{{1e7, "Crore"}, {1e5, "Lakh"}, {1e3, "Thousand"}, {100, "Hundred"}} {
		if n >= u.size {
			s := words(n/u.size) + " " + u.name
			if n%u.size > 0 {
				s += " " + words(n%u.size)
			}
			return s
		}
	}
	return ""
}

// InWords writes an amount the way Indian invoices do.
func InWords(v decimal.Decimal) string {
	v = v.Abs().Round(2)
	rupees := v.IntPart()
	paise := v.Sub(decimal.NewFromInt(rupees)).Shift(2).IntPart()
	s := "Rupees " + words(rupees)
	if paise > 0 {
		s += " and " + words(paise) + " Paise"
	}
	return s + " Only"
}

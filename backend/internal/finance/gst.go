package finance

import (
	"regexp"
	"strings"
)

// GST as it applies to one event.
type GST struct {
	Rate       D // percent
	Inclusive  bool
	Interstate bool
}

type Tax struct {
	Taxable D `json:"taxable"`
	CGST    D `json:"cgst"`
	SGST    D `json:"sgst"`
	IGST    D `json:"igst"`
	Total   D `json:"gst"`
}

var twoHundred = hundred.Add(hundred)

// Split works out the tax on an amount. With inclusive prices the amount stays
// what the customer pays; otherwise it is the taxable value. The parts always
// add up to the paisa.
func (g GST) Split(amount D, inclusive bool) Tax {
	base := amount
	if inclusive {
		base = amount.Mul(hundred).DivRound(hundred.Add(g.Rate), 10)
	}
	var t Tax
	if g.Interstate {
		t.IGST = base.Mul(g.Rate).DivRound(hundred, 2)
	} else {
		t.CGST = base.Mul(g.Rate).DivRound(twoHundred, 2)
		t.SGST = t.CGST
	}
	t.Total = t.CGST.Add(t.SGST).Add(t.IGST)
	t.Taxable = amount
	if inclusive {
		t.Taxable = amount.Sub(t.Total)
	}
	return t
}

type State struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// States as numbered by GST; the first two digits of every GSTIN.
var States = []State{
	{"35", "Andaman and Nicobar Islands"}, {"37", "Andhra Pradesh"}, {"12", "Arunachal Pradesh"}, {"18", "Assam"}, {"10", "Bihar"},
	{"04", "Chandigarh"}, {"22", "Chhattisgarh"}, {"26", "Dadra and Nagar Haveli and Daman and Diu"}, {"07", "Delhi"}, {"30", "Goa"},
	{"24", "Gujarat"}, {"06", "Haryana"}, {"02", "Himachal Pradesh"}, {"01", "Jammu and Kashmir"}, {"20", "Jharkhand"}, {"29", "Karnataka"},
	{"32", "Kerala"}, {"38", "Ladakh"}, {"31", "Lakshadweep"}, {"23", "Madhya Pradesh"}, {"27", "Maharashtra"}, {"14", "Manipur"},
	{"17", "Meghalaya"}, {"15", "Mizoram"}, {"13", "Nagaland"}, {"21", "Odisha"}, {"34", "Puducherry"}, {"03", "Punjab"}, {"08", "Rajasthan"},
	{"11", "Sikkim"}, {"33", "Tamil Nadu"}, {"36", "Telangana"}, {"16", "Tripura"}, {"09", "Uttar Pradesh"}, {"05", "Uttarakhand"}, {"19", "West Bengal"},
}

func StateName(code string) string {
	for _, s := range States {
		if s.Code == code {
			return s.Name
		}
	}
	return ""
}

// StateTax names the state's half: territories without a legislature charge UTGST.
func StateTax(code string) string {
	switch code {
	case "04", "26", "31", "35", "38":
		return "UTGST"
	}
	return "SGST"
}

var gstin = regexp.MustCompile(`^\d{2}[A-Z]{5}\d{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)

// ValidGSTIN checks the pattern, the state and the check digit, which catches
// almost every typing mistake.
func ValidGSTIN(v string) bool {
	if !gstin.MatchString(v) || StateName(v[:2]) == "" {
		return false
	}
	const digits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	sum := 0
	for i := range 14 {
		n := strings.IndexByte(digits, v[i]) * (1 + i%2)
		sum += n/36 + n%36
	}
	return digits[(36-sum%36)%36] == v[14]
}

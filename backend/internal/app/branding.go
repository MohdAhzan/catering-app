package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io"
	"slices"
	"strings"
	"time"

	"cateringapp/internal/finance"
	"cateringapp/internal/models"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// InvoiceLayouts are the looks an invoice can be shown or printed in. The
// figures and wording that matter are the same in all of them.
var InvoiceLayouts = []string{"modern", "classic", "detailed", "minimal"}

// Look is how to draw an invoice, as opposed to what it says.
type Look struct {
	Layout string
	Logo   []byte // PNG, or nil
}

// InvoiceLook fills in the business's default layout when none is asked for.
func (s *App) InvoiceLook(ctx context.Context, layout string) (Look, error) {
	db := s.db(ctx)
	if layout == "" {
		st, err := s.Settings(ctx)
		if err != nil {
			return Look{}, err
		}
		layout = st.InvoiceLayout
	}
	if !slices.Contains(InvoiceLayouts, layout) {
		return Look{}, Invalid("Unknown invoice layout")
	}
	l := Look{Layout: layout}
	err := db.Raw(`SELECT data FROM business_logo`).Row().Scan(&l.Logo)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return l, err
}

const (
	maxLogoFile = 5 << 20
	maxLogoSide = 3000 // decoding needs 4 bytes a pixel and the server is small
	logoSide    = 480
)

type businessLogo struct {
	ID        int
	Data      []byte
	UpdatedAt time.Time
}

func (businessLogo) TableName() string { return "business_logo" }

// SaveLogo makes a small clean PNG of the picture; nil removes the logo.
func (s *App) SaveLogo(ctx context.Context, a *Actor, r io.Reader) error {
	if err := a.Require("settings.manage"); err != nil {
		return err
	}
	var logo []byte
	if r != nil {
		data, err := io.ReadAll(io.LimitReader(r, maxLogoFile+1))
		if err != nil {
			return Invalid("The upload was interrupted")
		}
		if len(data) > maxLogoFile {
			return Invalid("The logo can be at most 5 MB")
		}
		if logo, err = shrinkLogo(data); err != nil {
			return err
		}
	}
	return s.tx(ctx, func(tx *gorm.DB) error {
		say := "Removed the logo"
		q := tx.Where("id = 1").Delete(&businessLogo{})
		if logo != nil {
			say = "Changed the logo"
			q = tx.Save(&businessLogo{ID: 1, Data: logo, UpdatedAt: s.Now()})
		}
		if q.Error != nil {
			return q.Error
		}
		return audit(tx, a, Entry{Action: "update", Type: "settings", ID: "1", Summary: say})
	})
}

func shrinkLogo(data []byte) ([]byte, error) {
	size, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, Invalid("Choose a PNG or JPG picture for the logo")
	}
	if size.Width > maxLogoSide || size.Height > maxLogoSide || size.Width < 16 || size.Height < 16 {
		return nil, Invalid("The logo should be between 16 and 3000 pixels wide and tall")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, Invalid("That picture is damaged. Try another one.")
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if m := max(w, h); m > logoSide {
		w, h = max(w*logoSide/m, 1), max(h*logoSide/m, 1)
	}
	// Each new pixel is the average of the old ones it covers.
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1 := b.Min.Y+y*b.Dy()/h, b.Min.Y+(y+1)*b.Dy()/h
		for x := range w {
			x0, x1 := b.Min.X+x*b.Dx()/w, b.Min.X+(x+1)*b.Dx()/w
			var r, g, bl, al, n uint64
			for j := y0; j < max(y1, y0+1); j++ {
				for i := x0; i < max(x1, x0+1); i++ {
					cr, cg, cb, ca := src.At(i, j).RGBA() // already multiplied by alpha
					r, g, bl, al, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), al+uint64(ca), n+1
				}
			}
			dst.Set(x, y, color.RGBA64{uint16(r / n), uint16(g / n), uint16(bl / n), uint16(al / n)})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// SampleInvoice shows a layout with the business's own details and made-up figures.
func (s *App) SampleInvoice(ctx context.Context, a *Actor) (*InvoiceDoc, error) {
	if err := a.Require("settings.manage"); err != nil {
		return nil, err
	}
	today, st, err := s.today(s.db(ctx))
	if err != nil {
		return nil, err
	}
	n := decimal.RequireFromString
	d := &InvoiceDoc{Number: st.InvoicePrefix + "-" + fiscalYear(today) + "-0012", InvoiceDate: models.NewDate(today),
		Business: InvoiceParty{st.BusinessName, st.Address, st.Phone, st.Email, st.TaxID},
		Customer: InvoiceParty{Name: "Sample Customer", Address: "Customer's address, Kerala", Phone: "90000 00000"},
		Event:    InvoiceEvent{"Wedding reception", models.NewDate(today.AddDate(0, 0, -1)), "Venue name and place", 300},
		Pricing:  "items", Advances: n("10000"), Terms: st.PaymentTerms, Footer: st.InvoiceFooter, PaymentDetails: text(st.PaymentDetails), Signatory: text(st.Signatory)}
	for _, l := range [][3]string{{"Counter Setting Table", "30", "70"}, {"Premium Counter", "13", "1500"}, {"Chair Cover", "150", "10"}, {"Transportation", "2", "1300"}} {
		x := InvoiceLine{Name: l[0], Unit: "piece", Quantity: n(l[1]), UnitPrice: n(l[2])}
		x.Total = x.Quantity.Mul(x.UnitPrice)
		d.Lines, d.Subtotal = append(d.Lines, x), d.Subtotal.Add(x.Total)
	}
	d.Total = d.Subtotal
	if st.GSTEnabled {
		e := models.Event{GSTState: st.TaxID[:2]}
		f := finance.Event(finance.EventInput{Status: finance.Confirmed, Agreed: &d.Subtotal, GST: &finance.GST{Rate: st.GSTRate, Inclusive: st.GSTInclusive}})
		d.GST, d.Total = invoiceGST(st, &e, f), f.Total
	}
	d.Balance = d.Total.Sub(d.Advances)
	return d, nil
}

// ── Items from the printed bill book ────────────────────────────────────────

// billItems are the 35 lines of the printed bill, with the rates written on the
// example. The others start at 0, to be filled in when known.
var billItems = [][3]string{ // name, category, rate
	{"Setting Charge", "Services", "600"}, {"Service Charge", "Services", "0"}, {"Service Charge (Ladies)", "Services", "0"},
	{"Executive Boys / Girls", "Labour", "0"}, {"Counter Setting Table", "Equipment", "70"}, {"Box Settings", "Equipment", "0"},
	{"Round Table Settings", "Equipment", "0"}, {"Stand Table Settings", "Equipment", "0"}, {"Premium Counter", "Equipment", "1500"},
	{"Canopy Settings", "Equipment", "0"}, {"Chair Cover", "Equipment", "10"}, {"Paper Roll / Colour Roll", "Equipment", "300"},
	{"Menu Stand", "Equipment", "0"}, {"Menu Card", "Equipment", "0"}, {"Plate Rack", "Equipment", "4"}, {"Plate Premium", "Equipment", "0"},
	{"Quarter Plate", "Equipment", "0"}, {"Plate Missing / Breakage", "Equipment", "0"}, {"Chafing Dish Gold", "Equipment", "200"},
	{"Chafing Dish", "Equipment", "0"}, {"Wax", "Equipment", "0"}, {"Cutlery + Spoons", "Equipment", "0"}, {"Washing Charge", "Services", "0"},
	{"Waste Stand", "Equipment", "50"}, {"Waste Cover", "Equipment", "0"}, {"Uniform Rent", "Services", "0"}, {"Juice Glass", "Equipment", "0"},
	{"Juice Glass Missing", "Equipment", "0"}, {"Travelling Expense (Service Boys)", "Transportation", "0"}, {"Soap Cup + Spoon", "Equipment", "0"},
	{"Salad Tray Premium", "Equipment", "0"}, {"Live Fresh Juice", "Services", "0"}, {"Live Tea", "Services", "0"},
	{"Live Salad Setting", "Services", "0"}, {"Transportation", "Transportation", "1300"},
}

// AddBillItems adds the ones that aren't in the catalog yet and changes nothing else.
func (s *App) AddBillItems(ctx context.Context, a *Actor) (int, error) {
	if err := a.Require("items.create"); err != nil {
		return 0, err
	}
	added := 0
	err := s.tx(ctx, func(tx *gorm.DB) error {
		// Two people tapping at once must not add everything twice.
		if err := tx.Exec(`LOCK TABLE catalog_items IN SHARE ROW EXCLUSIVE MODE`).Error; err != nil {
			return err
		}
		var have []string
		if err := tx.Raw(`SELECT lower(name) FROM catalog_items`).Scan(&have).Error; err != nil {
			return err
		}
		var cats []models.ItemCategory
		if err := tx.Order("sort").Find(&cats).Error; err != nil {
			return err
		}
		var units []models.Unit
		if err := tx.Order("sort").Find(&units).Error; err != nil {
			return err
		}
		if len(cats) == 0 || len(units) == 0 {
			return Invalid("Add at least one item category and one unit first")
		}
		// Someone may have renamed the starter lists; anything is better than failing.
		cat := func(name string) uuid.UUID {
			for _, c := range cats {
				if strings.EqualFold(c.Name, name) {
					return c.ID
				}
			}
			return cats[len(cats)-1].ID
		}
		unit := units[0].ID
		for _, u := range units {
			if strings.EqualFold(u.Name, "piece") {
				unit = u.ID
			}
		}
		for _, b := range billItems {
			if slices.Contains(have, strings.ToLower(b[0])) {
				continue
			}
			it := models.CatalogItem{Name: b[0], CategoryID: cat(b[1]), UnitID: unit, SellingPrice: decimal.RequireFromString(b[2]), IsActive: true}
			if err := tx.Create(&it).Error; err != nil {
				return err
			}
			if err := audit(tx, a, Entry{Action: "create", Type: "catalog_item", ID: it.ID, Summary: "Saved catalog item " + it.Name, After: it}); err != nil {
				return err
			}
			added++
		}
		return nil
	})
	return added, err
}

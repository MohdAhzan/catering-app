package pdf

import (
	"bytes"
	"strings"

	"github.com/go-pdf/fpdf"
)

// An invoice is laid out once, as a list of marks at exact places in
// millimetres. The PDF and the picture inside the app are both drawn from that
// list, so they can't differ.

const (
	pageW, pageH = 210.0, 297.0
	ptMM         = 25.4 / 72 // one point in millimetres
)

// Op is one mark. Text is placed by its baseline.
type Op struct {
	T string  `json:"t"` // text, rect, line, logo
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w,omitempty"`
	H float64 `json:"h,omitempty"`
	R float64 `json:"r,omitempty"` // corner radius
	// Text only: S = size in points, A = where X is: "" left, "r" right, "c" middle.
	S float64 `json:"s,omitempty"`
	B bool    `json:"b,omitempty"`
	A string  `json:"a,omitempty"`
	V string  `json:"v,omitempty"`
	// Colours as #rrggbb. A rect may have a fill, a border or both.
	C      string `json:"c,omitempty"`
	Stroke string `json:"k,omitempty"`
}

type Page struct {
	Ops []Op `json:"ops"`
}

// Sheet is a finished document, ready to be drawn anywhere.
type Sheet struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Pages  []Page  `json:"pages"`
	// The font has no Malayalam, Hindi or other Indian letters.
	Unprintable bool `json:"unprintable"`
	title       string
}

type canvas struct {
	*Sheet
	m      *fpdf.Fpdf // only for measuring
	y      float64
	bottom float64        // content stops here
	next   func(page int) // draws the top of every further page
	each   func(*canvas)  // draws on every page, under the content
	ink    string         // text colour when none is given
	logo   *fpdf.ImageInfoType
}

func newCanvas(title string, logo []byte) *canvas {
	c := &canvas{Sheet: &Sheet{Width: pageW, Height: pageH, title: title}, m: engine(), bottom: 277, ink: "#1b2426"}
	if logo != nil {
		c.logo = c.m.RegisterImageOptionsReader("logo", fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(logo))
		if c.m.Error() != nil { // a bad picture must not stop an invoice
			c.logo, c.m = nil, engine()
		}
	}
	return c
}

func engine() *fpdf.Fpdf {
	p := fpdf.New("P", "mm", "A4", "")
	p.AddUTF8FontFromBytes("d", "", regular)
	p.AddUTF8FontFromBytes("d", "B", bold)
	return p
}

func (c *canvas) add(o Op) {
	p := &c.Pages[len(c.Pages)-1]
	p.Ops = append(p.Ops, o)
}

func (c *canvas) page() {
	c.Pages = append(c.Pages, Page{Ops: []Op{}})
	if c.each != nil {
		c.each(c)
	}
	if len(c.Pages) > 1 && c.next != nil {
		c.next(len(c.Pages))
	}
}

// need starts a new page unless h more fits on this one.
func (c *canvas) need(h float64) bool {
	if c.y+h <= c.bottom {
		return false
	}
	c.page()
	return true
}

func (c *canvas) width(s string, size float64, b bool) float64 {
	style := ""
	if b {
		style = "B"
	}
	c.m.SetFont("d", style, size)
	return c.m.GetStringWidth(s)
}

type look struct {
	size  float64
	bold  bool
	color string
	align string
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func (c *canvas) text(x, y float64, s string, l look) {
	if s = clean(s); s == "" {
		return
	}
	for _, r := range s {
		if r >= 0x0900 && r <= 0x0DFF {
			c.Unprintable = true
		}
	}
	if l.color == "" {
		l.color = c.ink
	}
	c.add(Op{T: "text", X: x, Y: y, S: l.size, B: l.bold, A: l.align, V: s, C: l.color})
}

// fit is text on one line, shortened with an ellipsis if it is wider than w.
func (c *canvas) fit(x, y, w float64, s string, l look) {
	s = clean(s)
	if c.width(s, l.size, l.bold) > w {
		r := []rune(s)
		for len(r) > 0 && c.width(string(r)+"…", l.size, l.bold) > w {
			r = r[:len(r)-1]
		}
		s = strings.TrimSpace(string(r)) + "…"
	}
	c.text(x, y, s, l)
}

// shrink is text on one line, made smaller if needed: amounts are never cut.
func (c *canvas) shrink(x, y, w float64, s string, l look) {
	for l.size > 5 && c.width(s, l.size, l.bold) > w {
		l.size -= 0.25
	}
	c.text(x, y, s, l)
}

// wrap breaks text into lines no wider than w, keeping the line breaks typed.
func (c *canvas) wrap(s string, w float64, l look) (out []string) {
	for para := range strings.SplitSeq(strings.ReplaceAll(s, "\r", ""), "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			for c.width(word, l.size, l.bold) > w { // one very long word
				r := []rune(word)
				n := len(r) - 1
				for n > 1 && c.width(string(r[:n]), l.size, l.bold) > w {
					n--
				}
				if n < 1 {
					break
				}
				if line != "" {
					out, line = append(out, line), ""
				}
				out, word = append(out, string(r[:n])), string(r[n:])
			}
			if t := strings.TrimSpace(line + " " + word); c.width(t, l.size, l.bold) <= w {
				line = t
			} else {
				out, line = append(out, line), word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// lead is the distance between lines of text of this size.
func lead(size float64) float64 { return size * ptMM * 1.38 }

// para writes wrapped text whose first line has its top at y; returns where it ends.
func (c *canvas) para(x, y, w float64, s string, l look) float64 {
	for _, t := range c.wrap(s, w, l) {
		c.text(x, y+l.size*ptMM, t, l)
		y += lead(l.size)
	}
	return y
}

func (c *canvas) box(x, y, w, h, r float64, fill, stroke string) {
	c.add(Op{T: "rect", X: x, Y: y, W: w, H: h, R: r, C: fill, Stroke: stroke})
}

// line is horizontal or vertical: W or H is zero.
func (c *canvas) line(x, y, w, h float64, color string) {
	c.add(Op{T: "line", X: x, Y: y, W: w, H: h, C: color})
}

// logoIn draws the logo as large as fits in a box, against its left (0),
// middle (0.5) or right (1) edge. Returns the width used.
func (c *canvas) logoIn(x, y, w, h, side float64) float64 {
	if c.logo == nil {
		return 0
	}
	iw, ih := c.logo.Extent()
	k := min(w/iw, h/ih)
	iw, ih = iw*k, ih*k
	c.add(Op{T: "logo", X: x + (w-iw)*side, Y: y + (h-ih)/2, W: iw, H: ih})
	return iw
}

func rgb(s string) (int, int, int) {
	if len(s) != 7 {
		return 0, 0, 0
	}
	hex := func(i int) int {
		n := 0
		for _, ch := range s[i : i+2] {
			n = n*16 + strings.IndexRune("0123456789abcdef", ch)
		}
		return n
	}
	return hex(1), hex(3), hex(5)
}

// PDF draws the sheet as a PDF.
func (s *Sheet) PDF(logo []byte) ([]byte, error) {
	p := engine()
	p.SetTitle(s.title, true)
	p.SetAutoPageBreak(false, 0)
	p.SetLineWidth(0.2)
	if logo != nil {
		p.RegisterImageOptionsReader("logo", fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(logo))
		if p.Error() != nil {
			return s.PDF(nil)
		}
	}
	for _, pg := range s.Pages {
		p.AddPage()
		for _, o := range pg.Ops {
			switch o.T {
			case "text":
				style := ""
				if o.B {
					style = "B"
				}
				p.SetFont("d", style, o.S)
				p.SetTextColor(rgb(o.C))
				x := o.X
				switch o.A {
				case "r":
					x -= p.GetStringWidth(o.V)
				case "c":
					x -= p.GetStringWidth(o.V) / 2
				}
				p.Text(x, o.Y, o.V)
			case "rect":
				how := ""
				if o.C != "" {
					p.SetFillColor(rgb(o.C))
					how = "F"
				}
				if o.Stroke != "" {
					p.SetDrawColor(rgb(o.Stroke))
					how += "D"
				}
				if o.R > 0 {
					p.RoundedRect(o.X, o.Y, o.W, o.H, o.R, "1234", how)
				} else {
					p.Rect(o.X, o.Y, o.W, o.H, how)
				}
			case "line":
				p.SetDrawColor(rgb(o.C))
				p.Line(o.X, o.Y, o.X+o.W, o.Y+o.H)
			case "logo":
				if logo != nil {
					p.ImageOptions("logo", o.X, o.Y, o.W, o.H, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
				}
			}
		}
	}
	var b bytes.Buffer
	err := p.Output(&b)
	return b.Bytes(), err
}

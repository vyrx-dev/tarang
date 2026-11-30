package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// PrintOption configures a [Print] effect.
type PrintOption func(*printConfig)

type printConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	head     rune
}

// WithPrintDuration sets how long the line-by-line print takes.
//
// Non-positive durations are ignored, keeping the 1400ms default.
func WithPrintDuration(d time.Duration) PrintOption {
	return func(c *printConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithPrintGradient sets the color ramp applied to printed glyphs.
//
// An empty gradient renders printed glyphs unstyled.
func WithPrintGradient(g tarang.Gradient) PrintOption {
	return func(c *printConfig) {
		c.gradient = g
	}
}

// WithPrintHead sets the rune drawn at the moving print head.
//
// A zero rune hides the print head.
func WithPrintHead(r rune) PrintOption {
	return func(c *printConfig) {
		c.head = r
	}
}

// Print types text line by line like a dot-matrix printer.
//
// Each row is typed behind a bright print head that then sweeps back to the
// left margin before the next row starts.
func Print(opts ...PrintOption) tarang.Effect {
	cfg := printConfig{
		duration: 1400 * time.Millisecond,
		gradient: defaultGradient(),
		head:     '█',
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &printer{
		duration: cfg.duration,
		gradient: cfg.gradient,
		head:     cfg.head,
	}
}

type printer struct {
	duration time.Duration
	gradient tarang.Gradient
	head     rune
	target   tarang.Target
	elapsed  time.Duration
	cleared  bool
}

// printTypingFrac is the share of each row's slot spent typing before the head
// returns to the left margin.
const printTypingFrac = 0.78

// Init prepares the effect for target and rewinds the print.
func (p *printer) Init(target tarang.Target, _ uint64) {
	p.target = target
	p.Reset()
}

// Reset rewinds the print, keeping the target and options.
func (p *printer) Reset() {
	p.elapsed = 0
	p.cleared = false
}

// Step advances the print by dt and draws the current frame.
func (p *printer) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(p.target.Glyphs) == 0 {
		if p.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		p.cleared = true
		return true, true
	}

	if dt > 0 {
		p.elapsed += dt
	}
	done := p.elapsed >= p.duration
	dst.Clear(tarang.Style{})

	if done {
		p.drawFinal(dst)
		return true, true
	}

	progress := clamp01(float64(p.elapsed) / float64(p.duration))
	rows := max(1, p.target.Height)
	rowF := progress * float64(rows)
	active := min(rows-1, int(rowF))
	local := clamp01(rowF - float64(active))
	headX, headVisible := p.headPosition(local)

	for _, g := range p.target.Glyphs {
		switch {
		case g.Y < active:
			dst.SetGlyph(g.X, g.Y, g, p.glyphStyle(g))
		case g.Y > active:
			continue
		case local >= printTypingFrac || g.X < headX:
			dst.SetGlyph(g.X, g.Y, g, p.glyphStyle(g))
		}
	}
	if !headVisible || p.head == 0 {
		return true, false
	}

	dst.SetRune(headX, active, p.head, p.headStyle())
	trail := headX - 1
	if local >= printTypingFrac {
		trail = headX + 1
	}
	if trail >= 0 && trail < p.target.Width {
		dst.SetRune(trail, active, '▓', p.trailStyle())
	}
	return true, false
}

func (p *printer) drawFinal(dst *tarang.Frame) {
	for _, g := range p.target.Glyphs {
		dst.SetGlyph(g.X, g.Y, g, p.glyphStyle(g))
	}
}

func (p *printer) glyphStyle(g tarang.Glyph) tarang.Style {
	return tarang.Style{
		FG: finalColor(p.gradient, g.X, g.Y, p.target.Width, p.target.Height, LeftToRight),
	}
}

func (p *printer) headPosition(local float64) (int, bool) {
	width := max(1, p.target.Width)
	if local < printTypingFrac {
		t := clamp01(local / printTypingFrac)
		x := int(math.Round(t * float64(width)))
		return x, x < width
	}
	t := clamp01((local - printTypingFrac) / (1 - printTypingFrac))
	x := int(math.Round((1 - t) * float64(width-1)))
	return x, true
}

func (p *printer) headStyle() tarang.Style {
	if len(p.gradient.Stops) == 0 {
		return tarang.Style{}
	}
	return tarang.Style{FG: tarang.RGB(255, 255, 255), Attr: tarang.AttrBold}
}

func (p *printer) trailStyle() tarang.Style {
	if len(p.gradient.Stops) == 0 {
		return tarang.Style{}
	}
	return tarang.Style{FG: tarang.RGB(200, 220, 255), Attr: tarang.AttrDim}
}

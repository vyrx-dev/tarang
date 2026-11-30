package tarang

import (
	"testing"
	"time"
)

type stubEffect struct {
	ch     rune
	x      int
	steps  int
	target int
}

func (s *stubEffect) Init(Target, uint64) { s.steps = 0 }
func (s *stubEffect) Reset()              { s.steps = 0 }
func (s *stubEffect) Step(dt time.Duration, dst *Frame) (bool, bool) {
	if dt > 0 {
		s.steps++
	}
	dst.Clear(Style{})
	dst.SetRune(s.x, 0, s.ch, Style{})
	return true, s.steps >= s.target
}

func TestSequenceAndParallel(t *testing.T) {
	tg := ParseTarget("ab", 2, 1)
	f := NewFrame(2, 1)

	seq := Sequence(nil, &stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 1})
	seq.Init(tg, 1)
	if ch, dn := seq.Step(0, f); !ch || dn || f.PlainString() != "A " {
		t.Fatalf("seq step0 = (%v,%v) %q", ch, dn, f.PlainString())
	}
	if ch, dn := seq.Step(time.Millisecond, f); !ch || dn || f.PlainString() != " B" {
		t.Fatalf("seq step1 transition = (%v,%v) %q", ch, dn, f.PlainString())
	}
	if ch, dn := seq.Step(time.Millisecond, f); !ch || !dn || f.PlainString() != " B" {
		t.Fatalf("seq step2 done = (%v,%v) %q", ch, dn, f.PlainString())
	}

	par := Parallel(&stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 2})
	par.Init(tg, 1)
	if ch, dn := par.Step(time.Millisecond, f); !ch || dn || f.PlainString() != "AB" {
		t.Fatalf("par step1 = (%v,%v) %q", ch, dn, f.PlainString())
	}
	if ch, dn := par.Step(time.Millisecond, f); !ch || !dn || f.PlainString() != "AB" {
		t.Fatalf("par step2 = (%v,%v) %q", ch, dn, f.PlainString())
	}
	// Zero allocs in Parallel.Step steady state
	par.Reset()
	allocs := testing.AllocsPerRun(20, func() {
		par.Reset()
		par.Step(time.Millisecond, f)
	})
	if allocs != 0 {
		t.Fatalf("Parallel.Step allocs = %v, want 0", allocs)
	}
}

type seedEffect struct {
	seed uint64
}

func (s *seedEffect) Init(_ Target, seed uint64)              { s.seed = seed }
func (s *seedEffect) Step(time.Duration, *Frame) (bool, bool) { return false, true }
func (s *seedEffect) Reset()                                  {}

func TestCombinatorNilFilteringAndSeeds(t *testing.T) {
	tg := ParseTarget("ab", 2, 1)

	a, b := &seedEffect{}, &seedEffect{}
	Sequence(nil, a, nil, b).Init(tg, 7)
	if a.seed != 7 || b.seed != 8 {
		t.Fatalf("Sequence seeds = %d, %d, want 7, 8", a.seed, b.seed)
	}

	a, b = &seedEffect{}, &seedEffect{}
	Parallel(nil, a, b, nil).Init(tg, 100)
	if a.seed != 100 || b.seed != 101 {
		t.Fatalf("Parallel seeds = %d, %d, want 100, 101", a.seed, b.seed)
	}
}

func TestEmptyCombinators(t *testing.T) {
	cases := []struct {
		name string
		fx   Effect
	}{
		{"sequence", Sequence()},
		{"sequence-nil", Sequence(nil, nil)},
		{"parallel", Parallel()},
		{"parallel-nil", Parallel(nil, nil)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFrame(2, 1)
			f.SetRune(0, 0, 'Z', Style{})

			tc.fx.Init(ParseTarget("ab", 2, 1), 1)
			tc.fx.Reset()
			if ch, dn := tc.fx.Step(time.Millisecond, f); ch || !dn {
				t.Fatalf("Step = (%v,%v), want (false,true)", ch, dn)
			}
			if got := f.PlainString(); got != "Z " {
				t.Fatalf("empty combinator touched frame: %q", got)
			}
		})
	}
}

func TestSequenceStepping(t *testing.T) {
	tg := ParseTarget("ab", 2, 1)
	f := NewFrame(2, 1)
	first := &stubEffect{ch: 'A', x: 0, target: 1}
	second := &stubEffect{ch: 'B', x: 1, target: 1}
	seq := Sequence(first, second)
	seq.Init(tg, 1)

	seq.Step(0, f)
	if ch, dn := seq.Step(time.Millisecond, f); !ch || dn {
		t.Fatalf("transition = (%v,%v), want (true,false)", ch, dn)
	}
	if first.steps != 1 || second.steps != 0 {
		t.Fatalf("steps after transition = %d, %d, want 1, 0", first.steps, second.steps)
	}
	if ch, dn := seq.Step(time.Millisecond, f); !ch || !dn {
		t.Fatalf("final step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := seq.Step(time.Millisecond, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestSequenceReset(t *testing.T) {
	tg := ParseTarget("ab", 2, 1)
	f := NewFrame(2, 1)
	seq := Sequence(&stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 1})
	seq.Init(tg, 1)

	seq.Step(0, f)
	seq.Step(time.Millisecond, f)
	seq.Step(time.Millisecond, f)
	seq.Reset()

	if ch, dn := seq.Step(0, f); !ch || dn || f.PlainString() != "A " {
		t.Fatalf("after reset = (%v,%v) %q", ch, dn, f.PlainString())
	}
}

func TestParallelKeepsDoneChildren(t *testing.T) {
	tg := ParseTarget("ab", 2, 1)
	f := NewFrame(2, 1)
	par := Parallel(&stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 2})
	par.Init(tg, 1)

	par.Step(time.Millisecond, f)
	if ch, dn := par.Step(time.Millisecond, f); !ch || !dn || f.PlainString() != "AB" {
		t.Fatalf("final = (%v,%v) %q, want (true,true) \"AB\"", ch, dn, f.PlainString())
	}

	// A done parallel is inert and must not clear the caller's frame.
	f.SetRune(0, 0, 'Z', Style{})
	if ch, dn := par.Step(time.Millisecond, f); ch || !dn || f.PlainString() != "ZB" {
		t.Fatalf("post-done = (%v,%v) %q, want (false,true) \"ZB\"", ch, dn, f.PlainString())
	}
}

type cellEffect struct {
	cell   Cell
	x, y   int
	steps  int
	target int
}

func (e *cellEffect) Init(Target, uint64) { e.steps = 0 }
func (e *cellEffect) Reset()              { e.steps = 0 }
func (e *cellEffect) Step(dt time.Duration, dst *Frame) (bool, bool) {
	if dt > 0 {
		e.steps++
	}
	dst.Clear(Style{})
	dst.Set(e.x, e.y, e.cell)
	return true, e.steps >= e.target
}

func TestParallelWideCellCompositing(t *testing.T) {
	wide := Cell{Rune: '中', Width: 2}
	narrow := Cell{Rune: 'X', Width: 1}

	t.Run("narrow overwrites wide lead", func(t *testing.T) {
		f := NewFrame(3, 1)
		par := Parallel(
			&cellEffect{cell: wide, x: 0, target: 1},
			&cellEffect{cell: narrow, x: 1, target: 1},
		)
		par.Init(ParseTarget("中X", 3, 1), 1)
		par.Step(time.Millisecond, f)

		if got := f.PlainString(); got != " X " {
			t.Fatalf("plain = %q, want \" X \"", got)
		}
		if c := f.At(0, 0); c.Width != 1 || c.Rune != ' ' {
			t.Fatalf("orphan wide lead at 0 = %+v", c)
		}
	})

	t.Run("wide overwrites narrow", func(t *testing.T) {
		f := NewFrame(3, 1)
		par := Parallel(
			&cellEffect{cell: narrow, x: 0, target: 1},
			&cellEffect{cell: narrow, x: 1, target: 1},
			&cellEffect{cell: wide, x: 0, target: 1},
		)
		par.Init(ParseTarget("中X", 3, 1), 1)
		par.Step(time.Millisecond, f)

		if got := f.PlainString(); got != "中 " {
			t.Fatalf("plain = %q, want \"中 \"", got)
		}
		if c := f.At(1, 0); c.Width != 0 {
			t.Fatalf("cell at 1 = %+v, want wide continuation", c)
		}
	})
}

func TestParallelTransparentBlank(t *testing.T) {
	f := NewFrame(2, 1)
	under := Cell{Rune: 'U', Width: 1}
	blank := Cell{Rune: ' ', Width: 1, Style: Style{}.WithAttr(AttrBold)}

	par := Parallel(
		&cellEffect{cell: under, x: 0, target: 1},
		&cellEffect{cell: blank, x: 1, target: 1},
	)
	par.Init(ParseTarget("U ", 2, 1), 1)
	par.Step(time.Millisecond, f)

	if got := f.PlainString(); got != "U " {
		t.Fatalf("plain = %q, want \"U \"", got)
	}
	if c := f.At(1, 0); c.Style.Attr != AttrBold {
		t.Fatalf("styled blank not composited: %+v", c)
	}
}

func TestSequenceZeroAllocs(t *testing.T) {
	f := NewFrame(2, 1)
	seq := Sequence(&stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 1})
	seq.Init(ParseTarget("ab", 2, 1), 1)

	allocs := testing.AllocsPerRun(20, func() {
		seq.Reset()
		seq.Step(0, f)
		seq.Step(time.Millisecond, f)
		seq.Step(time.Millisecond, f)
	})
	if allocs != 0 {
		t.Fatalf("Sequence.Step allocs = %v, want 0", allocs)
	}
}

func BenchmarkSequenceStep(b *testing.B) {
	f := NewFrame(2, 1)
	seq := Sequence(&stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 1})
	seq.Init(ParseTarget("ab", 2, 1), 1)

	b.ReportAllocs()
	for b.Loop() {
		seq.Reset()
		seq.Step(0, f)
		seq.Step(time.Millisecond, f)
		seq.Step(time.Millisecond, f)
	}
}

func BenchmarkParallelStep(b *testing.B) {
	f := NewFrame(2, 1)
	par := Parallel(&stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 2})
	par.Init(ParseTarget("ab", 2, 1), 1)

	b.ReportAllocs()
	for b.Loop() {
		par.Reset()
		par.Step(time.Millisecond, f)
	}
}

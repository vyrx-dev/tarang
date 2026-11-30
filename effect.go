package tarang

import "time"

// Effect animates a [Target] over time by drawing into frames.
//
// An Effect is a single-goroutine state machine. Init prepares it for a target
// and seed, Step advances it by dt, and Reset rewinds it to its post-Init state
// without reallocating.
type Effect interface {
	// Init prepares the effect for target with a deterministic seed.
	Init(target Target, seed uint64)
	// Step advances the effect by dt and draws into dst, reporting whether the
	// frame changed and whether the effect has finished.
	Step(dt time.Duration, dst *Frame) (changed, done bool)
	// Reset rewinds the effect to its post-Init state.
	Reset()
}

// Sequence returns an effect that plays effects one after another.
//
// Each child is initialized with the parent seed plus its index. A finished
// child immediately hands over to the next one, which renders its starting
// state in the same step. Nil effects are ignored.
func Sequence(effects ...Effect) Effect {
	return &sequence{children: compactEffects(effects)}
}

// Parallel returns an effect that advances effects concurrently and composites
// their frames in argument order.
//
// Each child draws into a reusable scratch frame, so steady-state steps do not
// allocate. Cells that are empty or styled as blank are transparent, letting
// later children draw over earlier ones. Nil effects are ignored.
func Parallel(effects ...Effect) Effect {
	children := compactEffects(effects)
	return &parallel{
		children:  children,
		scratch:   make([]*Frame, len(children)),
		childDone: make([]bool, len(children)),
	}
}

func compactEffects(effects []Effect) []Effect {
	children := make([]Effect, 0, len(effects))
	for _, fx := range effects {
		if fx != nil {
			children = append(children, fx)
		}
	}
	return children
}

type sequence struct {
	children []Effect
	active   int
}

func (s *sequence) Init(target Target, seed uint64) {
	for i, child := range s.children {
		child.Init(target, seed+uint64(i))
	}
	s.active = 0
}

func (s *sequence) Step(dt time.Duration, dst *Frame) (bool, bool) {
	if s.active >= len(s.children) {
		return false, true
	}

	changed, done := s.children[s.active].Step(dt, dst)
	if !done {
		return changed, false
	}
	if s.active+1 >= len(s.children) {
		s.active = len(s.children)
		return changed, true
	}

	s.active++
	s.children[s.active].Step(0, dst)
	return true, false
}

func (s *sequence) Reset() {
	for _, child := range s.children {
		child.Reset()
	}
	s.active = 0
}

type parallel struct {
	children  []Effect
	scratch   []*Frame
	childDone []bool
}

func (p *parallel) Init(target Target, seed uint64) {
	for i, child := range p.children {
		child.Init(target, seed+uint64(i))
		if p.scratch[i] == nil {
			p.scratch[i] = NewFrame(target.Width, target.Height)
		} else {
			p.scratch[i].Resize(target.Width, target.Height)
		}
		p.childDone[i] = false
	}
}

func (p *parallel) Step(dt time.Duration, dst *Frame) (bool, bool) {
	changed := false
	for i, child := range p.children {
		if p.childDone[i] {
			continue
		}
		childChanged, done := child.Step(dt, p.scratch[i])
		p.childDone[i] = done
		changed = changed || childChanged
	}

	allDone := true
	for _, done := range p.childDone {
		if !done {
			allDone = false
			break
		}
	}

	if changed {
		p.composite(dst)
	}
	return changed, allDone
}

func (p *parallel) composite(dst *Frame) {
	dst.Clear(Style{})
	for _, scratch := range p.scratch {
		for y := range scratch.height {
			row := scratch.cells[y*scratch.width : (y+1)*scratch.width]
			for x, c := range row {
				// A blank unstyled cell is transparent, so children below it
				// show through. Wide continuations are redrawn by their lead.
				if c.Width == 0 || (c.Extra == "" && c.Rune == ' ' && c.Style.IsZero()) {
					continue
				}
				dst.Set(x, y, c)
			}
		}
	}
}

func (p *parallel) Reset() {
	for i, child := range p.children {
		child.Reset()
		p.childDone[i] = false
		if p.scratch[i] != nil {
			p.scratch[i].Clear(Style{})
		}
	}
}

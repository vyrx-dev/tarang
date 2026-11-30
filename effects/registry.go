package effects

import (
	"strings"

	"github.com/vyrx-dev/tarang"
)

// effectNames lists every built-in effect by its canonical lowercase name in
// sorted order. It is the source of truth for [Names] and [ByName].
var effectNames = []string{
	"beams",
	"binarypath",
	"blackhole",
	"bouncyballs",
	"bubbles",
	"burn",
	"colorshift",
	"crumble",
	"decrypt",
	"errorcorrect",
	"expand",
	"fireworks",
	"highlight",
	"laseretch",
	"matrix",
	"middleout",
	"orbitingvolley",
	"overflow",
	"pour",
	"print",
	"rain",
	"randomsequence",
	"rings",
	"scattered",
	"slice",
	"slide",
	"smoke",
	"spotlights",
	"spray",
	"swarm",
	"sweep",
	"synthgrid",
	"thunderstorm",
	"typewriter",
	"unstable",
	"vhstape",
	"waves",
	"wipe",
}

// effectFactories maps a canonical name to a constructor that returns a fresh
// default instance.
var effectFactories = map[string]func() tarang.Effect{
	"beams":          func() tarang.Effect { return Beams() },
	"binarypath":     func() tarang.Effect { return BinaryPath() },
	"blackhole":      func() tarang.Effect { return Blackhole() },
	"bouncyballs":    func() tarang.Effect { return BouncyBalls() },
	"bubbles":        func() tarang.Effect { return Bubbles() },
	"burn":           func() tarang.Effect { return Burn() },
	"colorshift":     func() tarang.Effect { return ColorShift() },
	"crumble":        func() tarang.Effect { return Crumble() },
	"decrypt":        func() tarang.Effect { return Decrypt() },
	"errorcorrect":   func() tarang.Effect { return ErrorCorrect() },
	"expand":         func() tarang.Effect { return Expand() },
	"fireworks":      func() tarang.Effect { return Fireworks() },
	"highlight":      func() tarang.Effect { return Highlight() },
	"laseretch":      func() tarang.Effect { return LaserEtch() },
	"matrix":         func() tarang.Effect { return Matrix() },
	"middleout":      func() tarang.Effect { return MiddleOut() },
	"orbitingvolley": func() tarang.Effect { return OrbitingVolley() },
	"overflow":       func() tarang.Effect { return Overflow() },
	"pour":           func() tarang.Effect { return Pour() },
	"print":          func() tarang.Effect { return Print() },
	"rain":           func() tarang.Effect { return Rain() },
	"randomsequence": func() tarang.Effect { return RandomSequence() },
	"rings":          func() tarang.Effect { return Rings() },
	"scattered":      func() tarang.Effect { return Scattered() },
	"slice":          func() tarang.Effect { return Slice() },
	"slide":          func() tarang.Effect { return Slide() },
	"smoke":          func() tarang.Effect { return Smoke() },
	"spotlights":     func() tarang.Effect { return Spotlights() },
	"spray":          func() tarang.Effect { return Spray() },
	"swarm":          func() tarang.Effect { return Swarm() },
	"sweep":          func() tarang.Effect { return Sweep() },
	"synthgrid":      func() tarang.Effect { return SynthGrid() },
	"thunderstorm":   func() tarang.Effect { return Thunderstorm() },
	"typewriter":     func() tarang.Effect { return Typewriter() },
	"unstable":       func() tarang.Effect { return Unstable() },
	"vhstape":        func() tarang.Effect { return VHSTape() },
	"waves":          func() tarang.Effect { return Waves() },
	"wipe":           func() tarang.Effect { return Wipe() },
}

// Names returns a fresh sorted copy of every built-in effect's canonical
// lowercase name. Mutating the result does not affect internal state.
func Names() []string {
	out := make([]string, len(effectNames))
	copy(out, effectNames)
	return out
}

// ByName resolves name to a fresh default effect instance. It trims
// surrounding whitespace and lowercases the input; only canonical names are
// accepted. Unknown names return (nil, false).
func ByName(name string) (tarang.Effect, bool) {
	factory, ok := effectFactories[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil, false
	}
	return factory(), true
}

package tarang

import (
	"os"
	"strings"
)

// EnvOptions translates environment degradation hints into [Option]s.
//
// A non-empty NO_COLOR disables color, a REDUCED_MOTION value other than "0"
// or "false" skips animation, and TERM=dumb disables both. The returned options
// apply in that order, so options appended after them take precedence.
func EnvOptions(lookup func(string) (string, bool)) []Option {
	if lookup == nil {
		return nil
	}

	opts := make([]Option, 0, 4)
	if v, ok := lookup("NO_COLOR"); ok && v != "" {
		opts = append(opts, WithColorProfile(ProfileNone))
	}
	if v, ok := lookup("REDUCED_MOTION"); ok && v != "" && !motionDisabled(v) {
		opts = append(opts, WithReducedMotion(true))
	}
	if v, ok := lookup("TERM"); ok && v == "dumb" {
		opts = append(opts, WithColorProfile(ProfileNone), WithReducedMotion(true))
	}
	return opts
}

// FromEnv returns an [Option] that applies [EnvOptions] using the process
// environment.
//
// Place it first so explicit options that follow still win.
func FromEnv() Option {
	return func(c *playerConfig) {
		for _, opt := range EnvOptions(os.LookupEnv) {
			opt(c)
		}
	}
}

// motionDisabled reports whether v explicitly turns reduced motion off.
func motionDisabled(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "0", "false":
		return true
	default:
		return false
	}
}

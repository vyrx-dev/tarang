package tarang

import "testing"

func TestEnvOptionsAndOverride(t *testing.T) {
	env := map[string]string{"NO_COLOR": "1", "REDUCED_MOTION": "true"}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	opts := append(EnvOptions(lookup), WithColorProfile(ProfileANSI256))
	p := New("amit", nil, opts...)
	if !p.Done() {
		t.Fatal("expected reduced motion -> Done() == true")
	}
	if p.profile != ProfileANSI256 {
		t.Fatalf("explicit option must override NO_COLOR: got %v", p.profile)
	}

	env2 := map[string]string{"TERM": "dumb"}
	p2 := New("amit", nil, EnvOptions(func(k string) (string, bool) { v, ok := env2[k]; return v, ok })...)
	if !p2.Done() || p2.profile != ProfileNone {
		t.Fatalf("TERM=dumb expected Done=true and ProfileNone, got done=%v profile=%v", p2.Done(), p2.profile)
	}
}

func TestEnvOptionsReducedMotionValues(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{"one", "1", true},
		{"true", "true", true},
		{"mixed-case", "TRUE", true},
		{"padded", " yes ", true},
		{"zero", "0", false},
		{"false", "false", false},
		{"mixed-case-false", " False ", false},
		{"empty", "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(k string) (string, bool) {
				if k == "REDUCED_MOTION" {
					return tc.value, true
				}
				return "", false
			}
			p := New("hi", &stubEffect{ch: 'X', target: 1}, EnvOptions(lookup)...)
			if p.Done() != tc.want {
				t.Fatalf("REDUCED_MOTION=%q Done() = %v, want %v", tc.value, p.Done(), tc.want)
			}
		})
	}
}

func TestEnvOptionsNoColorEmptyIsIgnored(t *testing.T) {
	lookup := func(k string) (string, bool) {
		if k == "NO_COLOR" {
			return "", true
		}
		return "", false
	}
	p := New("hi", nil, EnvOptions(lookup)...)
	if p.profile != ProfileTrueColor {
		t.Fatalf("empty NO_COLOR profile = %v, want ProfileTrueColor", p.profile)
	}
}

func TestEnvOptionsNilLookup(t *testing.T) {
	if opts := EnvOptions(nil); len(opts) != 0 {
		t.Fatalf("EnvOptions(nil) returned %d options, want 0", len(opts))
	}
	p := New("hi", nil, EnvOptions(nil)...)
	if p.profile != ProfileTrueColor || !p.Done() {
		t.Fatalf("nil lookup player = profile %v done %v, want TrueColor and done", p.profile, p.Done())
	}
}

func TestEnvOptionsTermDumbProfileSurvivesExplicitMotion(t *testing.T) {
	lookup := func(k string) (string, bool) {
		if k == "TERM" {
			return "dumb", true
		}
		return "", false
	}
	p := New("hi", &stubEffect{ch: 'X', target: 1}, append(EnvOptions(lookup), WithReducedMotion(false))...)
	if p.profile != ProfileNone {
		t.Fatalf("profile = %v, want ProfileNone", p.profile)
	}
	if p.Done() {
		t.Fatal("explicit WithReducedMotion(false) must override TERM=dumb")
	}
}

func TestFromEnv(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("REDUCED_MOTION", "")
	t.Setenv("TERM", "xterm-256color")

	p := New("hi", &stubEffect{ch: 'X', target: 2}, FromEnv())
	if p.profile != ProfileNone {
		t.Fatalf("profile = %v, want ProfileNone", p.profile)
	}
	if p.Done() {
		t.Fatal("empty REDUCED_MOTION must keep the animation running")
	}

	override := New("hi", &stubEffect{ch: 'X', target: 2}, FromEnv(), WithColorProfile(ProfileANSI16))
	if override.profile != ProfileANSI16 {
		t.Fatalf("explicit profile = %v, want ProfileANSI16", override.profile)
	}
}

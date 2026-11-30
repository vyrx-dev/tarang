package effects

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestNamesCatalog(t *testing.T) {
	names := Names()
	if len(names) != 38 {
		t.Fatalf("len(Names()) = %d, want 38", len(names))
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("Names() not sorted: %v", names)
	}
}

func TestNamesImmutable(t *testing.T) {
	first := Names()
	first[0] = "mutated"
	if second := Names(); second[0] == "mutated" {
		t.Fatal("mutating Names() result affected internal state")
	}
}

func TestByNameResolvesEveryName(t *testing.T) {
	for _, name := range Names() {
		fx, ok := ByName(name)
		if !ok || fx == nil {
			t.Fatalf("ByName(%q) = (%v, %v), want non-nil effect", name, fx, ok)
		}
		mixed := "  " + strings.ToUpper(name) + "  "
		fx, ok = ByName(mixed)
		if !ok || fx == nil {
			t.Fatalf("ByName(%q) = (%v, %v), want non-nil effect", mixed, fx, ok)
		}
	}
}

func TestByNameUnknown(t *testing.T) {
	for _, name := range []string{"", "   ", "nope", "random_sequence", "orbittingvolley", "beams extra"} {
		fx, ok := ByName(name)
		if ok || fx != nil {
			t.Fatalf("ByName(%q) = (%v, %v), want (nil, false)", name, fx, ok)
		}
	}
}

func TestByNameFreshInstance(t *testing.T) {
	for _, name := range Names() {
		a, ok := ByName(name)
		if !ok {
			t.Fatalf("ByName(%q) = false", name)
		}
		b, ok := ByName(name)
		if !ok {
			t.Fatalf("ByName(%q) second call = false", name)
		}
		if reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer() {
			t.Fatalf("ByName(%q) returned a shared instance", name)
		}
	}
}

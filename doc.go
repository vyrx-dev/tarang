// Package tarang animates text inside terminal user interfaces.
//
// Core types are pure, deterministic, and host-agnostic: advance time via
// [Player.Advance] and render into any TUI loop with [Player.View],
// [Player.AppendANSI], or [Player.Frame].
package tarang

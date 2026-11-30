# Tarang Architecture Contract

Single source of truth for packages, types, signatures, and invariants. Refer to `docs/decisions/` for rationale and `docs/API.md` for user-facing usage.

## 1. Package Tree and Dependency Rules

```text
github.com/vyrx-dev/tarang                  # root module; sole external dep: github.com/rivo/uniseg v0.4.7
├── doc.go                                  # package tarang overview
├── color.go                                # Color, ColorProfile, Gradient, ANSI256/16 downgrade
├── style.go                                # Attr, Style
├── target.go                               # Glyph, Target, ParseTarget (uniseg)
├── frame.go                                # Cell, Frame, SGR emitter
├── effect.go                               # Effect interface, Sequence, Parallel
├── player.go                               # Player, Option, New, lifecycle methods
├── env.go                                  # EnvOptions, FromEnv
├── ease/                                   # stdlib-only math; imports nothing in tarang
│   └── ease.go
├── effects/                                # imports tarang, tarang/ease, stdlib only
│   ├── common.go
│   ├── typewriter.go
│   ├── wipe.go
│   ├── slide.go
│   ├── decrypt.go
│   ├── rain.go
│   ├── waves.go
│   └── colorshift.go
├── examples/
│   └── standalone/main.go
└── adapters/
    └── bubbletea/                          # independent Go module: github.com/vyrx-dev/tarang/adapters/bubbletea
        ├── go.mod                          # deps: tarang + charm.land/bubbletea/v2 v2.2.0
        ├── model.go
        └── examples/basic/main.go
```

Dependency rules:
- Root package `tarang` imports only Go stdlib and `github.com/rivo/uniseg v0.4.7`.
- `ease` imports only Go stdlib (`math`).
- `effects` imports only `tarang`, `tarang/ease`, and Go stdlib.
- `adapters/bubbletea` is an independent Go module; root packages never import `adapters/*`.
- No package in root performs terminal I/O, reads `time.Now()`, or spawns goroutines. `FromEnv()` is the sole helper reading `os.LookupEnv`.

## 2. Core Types and Signatures

### 2.1 Color, Gradient, and Style (`color.go`, `style.go`)

```go
package tarang

type Color struct {
	R, G, B uint8
	Set     bool
}

func RGB(r, g, b uint8) Color
func Hex(s string) (Color, bool) // accepts "#RRGGBB" or "RRGGBB", case-insensitive
func MustHex(s string) Color     // panics if Hex returns false
func (c Color) Lerp(to Color, t float64) Color
func (c Color) ToANSI256() uint8
func (c Color) ToANSI16() uint8

type ColorProfile uint8

const (
	ProfileTrueColor ColorProfile = iota // 0: 24-bit SGR (default)
	ProfileANSI256                       // 8-bit SGR (38;5;n / 48;5;n)
	ProfileANSI16                        // 4-bit SGR (30-37, 90-97 / 40-47, 100-107)
	ProfileNone                          // suppress colors; keep Attr per no-color.org
)

type Gradient struct {
	Stops []Color
}

func NewGradient(stops ...Color) Gradient
func (g Gradient) At(t float64) Color

type Attr uint8

const (
	AttrBold Attr = 1 << iota
	AttrDim
	AttrItalic
	AttrUnderline
	AttrReverse
)

type Style struct {
	FG, BG Color
	Attr   Attr
}

func (s Style) WithFG(c Color) Style
func (s Style) WithBG(c Color) Style
func (s Style) WithAttr(a Attr) Style
func (s Style) IsZero() bool
```

Canonical color conversion rules:
- `Lerp(to, t)`: clamp `t` to `[0, 1]`. If `!c.Set && !to.Set`, return `Color{}`. If one side is unset, treat the unset side as `(0, 0, 0)`. Interpolate each channel linearly with `uint8(math.Round(float64(a) + (float64(b)-float64(a))*t))`, returning `Set: true`.
- `ToANSI256()`: compute nearest color in the XTerm 6×6×6 RGB cube (`levels = [6]uint8{0, 95, 135, 175, 215, 255}`, index `16 + 36*ri + 6*gi + bi`) and nearest gray in the 24-step grayscale ramp (`g = 8 + 10*i` for `i = 0..23`, index `232 + i`) using squared Euclidean distance `(dr*dr + dg*dg + db*db)`; pick the smaller distance (cube wins ties).
- `ToANSI16()`: nearest index `0..15` by squared Euclidean distance against the standard XTerm 16-color RGB palette:
  - `0:(0,0,0)`, `1:(128,0,0)`, `2:(0,128,0)`, `3:(128,128,0)`, `4:(0,0,128)`, `5:(128,0,128)`, `6:(0,128,128)`, `7:(192,192,192)`,
  - `8:(128,128,128)`, `9:(255,0,0)`, `10:(0,255,0)`, `11:(255,255,0)`, `12:(0,0,255)`, `13:(255,0,255)`, `14:(0,255,255)`, `15:(255,255,255)`.

### 2.2 Target Parsing (`target.go`)

```go
package tarang

type Glyph struct {
	X, Y  int
	Rune  rune   // non-zero for single-rune grapheme clusters
	Extra string // non-empty only for multi-rune grapheme clusters (Rune == 0)
	Width uint8  // 1 (narrow) or 2 (wide)
	Index int    // 0-based reading-order index among visible glyphs
}

type Target struct {
	Width, Height int
	Glyphs        []Glyph
	Text          string // original raw input passed to ParseTarget
}

func ParseTarget(text string, width, height int) Target
```

Target parsing rules:
1. Normalize `\r\n` and `\r` to `\n`.
2. Expand `\t` to 4 ASCII spaces.
3. Drop C0 control runes (`r < 0x20 && r != '\n' && r != '\t'`) and DEL (`0x7f`).
4. Segment each line into extended grapheme clusters using `uniseg.FirstGraphemeClusterInString`, obtaining cluster string and display width `w`.
5. Skip clusters with `w == 0` (stray zero-width marks). Clamp `w > 2` to `2`.
6. Compute natural dimensions: for empty string `""`, `natW = 0, natH = 0`; otherwise `natH = lineCount`, `natW = maxLineWidth`.
7. Final bounds: `target.Width = width` if `width > 0` else `natW`; `target.Height = height` if `height > 0` else `natH`.
8. Emit a `Glyph` for each cluster where `cluster != " "` and `x >= 0 && x+w <= target.Width && y < target.Height`. Store single-rune clusters in `Rune` (`Extra == ""`) and multi-rune clusters in `Extra` (`Rune == 0`).

### 2.3 Frame Buffer and SGR Emission (`frame.go`)

```go
package tarang

type Cell struct {
	Rune  rune
	Extra string
	Width uint8 // 0 = wide continuation, 1 = narrow, 2 = wide
	Style Style
}

type Frame struct {
	width, height int
	cells         []Cell
	scratch       []byte
}

func NewFrame(width, height int) *Frame
func (f *Frame) Width() int
func (f *Frame) Height() int
func (f *Frame) Clear(style Style)
func (f *Frame) Resize(width, height int)
func (f *Frame) At(x, y int) Cell
func (f *Frame) Set(x, y int, c Cell)
func (f *Frame) SetRune(x, y int, r rune, style Style)
func (f *Frame) SetGlyph(x, y int, g Glyph, style Style)
func (f *Frame) AppendANSI(dst []byte, profile ColorProfile) []byte
func (f *Frame) WriteANSI(w io.Writer, profile ColorProfile) (int, error)
func (f *Frame) String(profile ColorProfile) string
func (f *Frame) PlainString() string
```

Frame & wide-cell invariants (`Frame.Set`, `At`, `SetRune`, `String`, `PlainString`):
- `At(x, y)` returns `Cell{}` when out of bounds. `SetRune(x, y, r, style)` writes `Cell{Rune: r, Width: 1, Style: style}` (use `SetGlyph`/`Set` for wide or multi-rune clusters).
- `Set`: out-of-bounds `(x, y)` or `c.Width == 0` is a no-op; clamp `c.Width > 2` to `2`. If `c.Width == 2 && x+1 >= f.width`, no-op (never clip half a wide glyph).
- Partner cleanup in `Set`: cleared partners become `Cell{Rune: ' ', Width: 1}`. If existing `(x, y).Width == 0` and `x > 0`, clear `(x-1, y)`; if existing `(x, y).Width == 2` and `x+1 < f.width`, clear `(x+1, y)`. When writing `c.Width == 2`, if existing `(x+1, y).Width == 2` and `x+2 < f.width`, clear `(x+2, y)`, then set `(x+1, y) = Cell{Width: 0}`.
- `String(profile)` reuses `f.scratch = f.AppendANSI(f.scratch[:0], profile)` and returns `string(f.scratch)`. `PlainString()` emits plain cell text separated by `\n` (no trailing `\n`, skips `Width == 0`, empty cell emits `' '`).

Canonical SGR emission rules (`AppendANSI`):
- Lines are separated by `'\n'` with no trailing `'\n'`. Empty frames (`width == 0 || height == 0`) append nothing.
- Continuation cells (`Width == 0`) are skipped.
- Normalize each cell's `Style` for `profile`: under `ProfileNone`, clear `FG` and `BG` while preserving `Attr`. Under `ProfileANSI256`/`ProfileANSI16`, deduplicate FG/BG on the downgraded palette index (and `Set` flag), not raw RGB.
- Track `cur` rendered style per line (starts zero). Before `'\n'` and at end of frame, if `!cur.IsZero()`, append `\x1b[0m` and reset `cur` to zero.
- When rendered `next != cur`:
  1. If `next.IsZero()`, append `\x1b[0m`.
  2. Otherwise, if `(cur.Attr &^ next.Attr) != 0`, append `\x1b[0m` and reset `cur` to zero.
  3. Emit one combined `\x1b[...m` listing changed parameters separated by `;` in fixed order:
     - Newly set attrs (`next.Attr &^ cur.Attr`): `1` (Bold), `2` (Dim), `3` (Italic), `4` (Underline), `7` (Reverse).
     - FG if effective FG changed: `39` if unset; else `38;2;r;g;b` (TrueColor), `38;5;n` (ANSI256), or `30+i`/`90+(i-8)` (ANSI16).
     - BG if effective BG changed: `49` if unset; else `48;2;r;g;b` (TrueColor), `48;5;n` (ANSI256), or `40+i`/`100+(i-8)` (ANSI16).
  4. Set `cur = next`.

### 2.4 Effect Interface and Combinators (`effect.go`)

```go
package tarang

type Effect interface {
	Init(target Target, seed uint64)
	Step(dt time.Duration, dst *Frame) (changed bool, done bool)
	Reset()
}

func Sequence(effects ...Effect) Effect
func Parallel(effects ...Effect) Effect
```

Combinator rules:
- Filter out `nil` entries. Empty `Sequence()` / `Parallel()` immediately returns `(changed: false, done: true)`.
- `Sequence`: initializes child `i` with `seed + uint64(i)`. Runs child `active`; when child `active` returns `done == true` and `active+1 < len`, increments `active`, steps the new child with `dt = 0` onto `dst`, and returns `(changed: true, done: false)`. `Reset()` resets all children and sets `active = 0`.
- `Parallel`: initializes each child `i` with `seed + uint64(i)` and allocates/resizes one reusable scratch `*Frame` per child in `Init` (zero allocations in `Step`). Each `Step`, advances non-done children into their scratch frame, clears `dst`, and composites children in order: a scratch cell overwrites `dst` if `cell.Width > 0 && (cell.Extra != "" || cell.Rune != ' ' || !cell.Style.IsZero())`. Done when all children report `done == true`.

### 2.5 Player and Options (`player.go`, `env.go`)

```go
package tarang

type Option func(*playerConfig)

func WithSize(width, height int) Option
func WithColorProfile(p ColorProfile) Option
func WithSeed(seed uint64) Option
func WithReducedMotion(on bool) Option
func WithMaxStep(dt time.Duration) Option
func WithBaseStyle(s Style) Option
func EnvOptions(lookup func(string) (string, bool)) []Option
func FromEnv() Option

type Player struct { /* unexported fields */ }

func New(text string, fx Effect, opts ...Option) *Player
func (p *Player) Advance(dt time.Duration) bool
func (p *Player) View() string
func (p *Player) AppendANSI(dst []byte) []byte
func (p *Player) WriteANSI(w io.Writer) (int, error)
func (p *Player) Frame() *Frame
func (p *Player) Done() bool
func (p *Player) Paused() bool
func (p *Player) Pause()
func (p *Player) Resume()
func (p *Player) Reset()
func (p *Player) Resize(width, height int)
func (p *Player) SetText(text string)
func (p *Player) Elapsed() time.Duration
func (p *Player) Size() (width, height int)
```

### 2.6 Easing (`ease/ease.go`) and Effects (`effects/*.go`)

```go
package ease

type Func func(t float64) float64 // clamps t to [0, 1]

func Linear(t float64) float64
func InQuad(t float64) float64
func OutQuad(t float64) float64
func InOutQuad(t float64) float64
func InCubic(t float64) float64
func OutCubic(t float64) float64
func InOutCubic(t float64) float64
func InOutSine(t float64) float64
func OutBack(t float64) float64
func OutBounce(t float64) float64
```

```go
package effects

type Direction uint8

const (
	LeftToRight Direction = iota
	RightToLeft
	TopToBottom
	BottomToTop
	Diagonal
)

func Typewriter(opts ...TypewriterOption) tarang.Effect
func Wipe(opts ...WipeOption) tarang.Effect
func Slide(opts ...SlideOption) tarang.Effect
func Decrypt(opts ...DecryptOption) tarang.Effect
func Rain(opts ...RainOption) tarang.Effect
func Waves(opts ...WavesOption) tarang.Effect
func ColorShift(opts ...ColorShiftOption) tarang.Effect
```

Each effect's option list is defined in `docs/API.md` and its task spec (`T05`–`T09`).

### 2.7 Bubble Tea v2 Adapter (`adapters/bubbletea/model.go`)

```go
package bubbletea

type TickMsg struct {
	ID   int
	Tag  int
	Time time.Time
}

type DoneMsg struct {
	ID int
}

type Option func(*modelConfig)

func WithFPS(fps int) Option
func WithAutoResize(on bool) Option
func WithAutoEnv() Option
func WithClock(now func() time.Time) Option
func WithPlayerOptions(opts ...tarang.Option) Option

type Model struct { /* unexported fields */ }

func New(text string, fx tarang.Effect, opts ...Option) Model
func (m Model) Init() tea.Cmd
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd)
func (m Model) View() string
func (m Model) ID() int
func (m Model) Done() bool
func (m Model) Paused() bool
func (m *Model) Pause()
func (m *Model) Resume() tea.Cmd
func (m *Model) Reset() tea.Cmd
func (m *Model) SetText(text string) tea.Cmd
func (m *Model) SetSize(width, height int)
func (m Model) Player() *tarang.Player
```

## 3. Per-Frame Data Flow

1. Host computes elapsed `dt` (or receives `TickMsg` in `adapters/bubbletea`) and calls `p.Advance(dt)`.
2. `Player.Advance` returns `false` immediately if `paused || done || dt <= 0`.
3. `Player.Advance` clamps `dt` to `maxStep` (default `100ms`), adds `dt` to `elapsed`, and calls `fx.Step(dt, p.frame)`.
4. If `changed` is `true`, `Player` sets `viewDirty = true`. If `done` is `true`, `Player` sets `p.done = true`.
5. Host calls `p.View()` (or `AppendANSI` / `WriteANSI` / `Frame().At`). If `viewDirty` is `true`, `Player` rebuilds `cachedView` from `p.frame.AppendANSI` and sets `viewDirty = false`; otherwise it returns `cachedView` in O(1) with 0 allocations.

## 4. Lifecycle State Machine

```text
Create (New) ─▶ [reducedMotion or fx==nil?] ─yes─▶ Finished (Done=true, static text drawn)
      │ no
      ▼
   Running ──Pause()──▶ Paused ──Resume()──▶ Running
      │                   │
   fx done             Reset()/SetText()
      ▼                   │
   Finished ◀─────────────┴─────────────────────────┐
      │                                             │
   Reset() / SetText() ──▶ re-init (Running unless reducedMotion)
```

- `Resize(w, h)`: updates explicit size (`w, h`; `<= 0` restores natural sizing), re-parses `Target`, resizes `Frame`, and marks `viewDirty = true`. If `done || reducedMotion || fx == nil`, redraws static target glyphs at new bounds and keeps `done = true`; otherwise re-initializes `fx` with `(target, seed)`, resets `elapsed = 0`, and calls `fx.Step(0, frame)` (preserving `paused`).
- `SetText(text)`: updates `text`, re-parses `Target`, resizes `Frame`, resets `elapsed = 0`, re-initializes `fx`, sets `done = false` (or `true` if `reducedMotion`).
- `Reset()`: sets `elapsed = 0`, `done = false`, calls `fx.Reset()` and `fx.Step(0, frame)` (or static draw if `reducedMotion`), marks `viewDirty = true`.

## 5. Buffer Ownership, Concurrency, and Errors

- **Buffer ownership**: `Player` owns its `Frame` and internal ANSI scratch slice. `Frame()` returns a pointer valid until the next mutating call (`Advance`, `Resize`, `Reset`, `SetText`). `AppendANSI(dst)` appends to caller-owned memory with zero aliasing.
- **Concurrency**: `Player`, `Frame`, and `Effect` are single-goroutine mutable state machines (no internal mutexes). Callers sharing across goroutines must synchronize externally. `adapters/bubbletea.Model` uses `atomic.AddInt64` solely for assigning unique instance IDs in `New`.
- **Error model**: Animation math and rendering clamp invalid inputs (`dt <= 0`, negative dimensions, out-of-bounds coordinates) instead of returning errors. Only `WriteANSI(w io.Writer)` returns `(int, error)` from the underlying writer; `Hex` uses the comma-ok idiom `(Color, bool)`.

## 6. Degradation Behavior

- `EnvOptions(lookup)` inspects:
  1. `NO_COLOR`: non-empty -> `WithColorProfile(ProfileNone)`.
  2. `REDUCED_MOTION`: non-empty and lowercased value not `"0"` and not `"false"` -> `WithReducedMotion(true)`.
  3. `TERM`: equal to `"dumb"` -> `WithColorProfile(ProfileNone)` and `WithReducedMotion(true)`.
- Options apply left-to-right; placing `FromEnv()` first allows explicit caller options (`WithColorProfile`, `WithReducedMotion`) to override environment defaults.

## 7. How to Add a New Effect

1. Create `effects/<name>.go` and `effects/<name>_test.go`.
2. Define `<Name>Option func(*<name>Config)` and constructor `func <Name>(opts ...<Name>Option) tarang.Effect` with zero-config defaults.
3. Preallocate all per-glyph state slices in `Init(target, seed)` reusing backing capacity when `cap >= len`. Seed local `math/rand/v2.PCG` from `seed`.
4. Implement `Step(dt, dst)` in O(N) with zero allocations: clear `dst`, render cells via `dst.SetRune` / `dst.SetGlyph`, return `(changed, done)`. Once `done` is `true`, final frame must show all `target.Glyphs` at `(g.X, g.Y)`.
5. Implement `Reset()` to rewind timers and RNG state without reallocating slices.
6. Add deterministic golden tests, edge-case tests (empty text, 1 rune, CJK/emoji, tiny bounds, post-done steps), and an allocation test (`testing.AllocsPerRun == 0`).
7. Register the effect in `docs/API.md` and `docs/PERF-BUDGETS.md` benchmarks.

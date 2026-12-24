# ed-clone (`edc`)

A small Unix `ed`-style line editor written in Go and styled with [Lip Gloss](https://github.com/charmbracelet/lipgloss), featuring an IBM 3279-inspired phosphor color palette, optional 300-baud teletype output throttling, and IBM 80-column EBCDIC/Hollerith punched-card rendering.

## Build, Run & Test

Requires Go 1.23+.

```sh
go build -o edc .
go test ./...
go vet ./...
```

### CLI Flags

```text
Usage: edc [options] [file]
  -baud int
        simulate teletype output speed in baud (8N1); 300 = 30 chars/sec, 0 = instant
  -card
        card display for printed lines: -card (ascii grid) or -card=graphic (UTF-8 slot grid)
  -punch
        punch mode for entered lines: -punch (ascii grid) or -punch=graphic; prints a card immediately after each line entered
  -seq
        put IBM 360 sequence numbers in card columns 73-80 (line x 10)
  -teletype
        shorthand for -baud 300
```

Both `-card` and `-punch` are off by default. Pass them bare (or `=ascii`) for the ASCII `O` / `.` grid, or `=graphic` for the UTF-8 rounded-box slot grid (`▪` / `▫`). They can be set independently:

```sh
./edc -card -punch=graphic -seq file.txt
./edc -teletype file.txt
```

## Interactive Commands

| Command | Description |
| --- | --- |
| `<addr>p` | Print addressed line(s) |
| `<addr>n` | Print addressed line(s) with zero-filled line numbers |
| `<addr>a` | Enter input mode: append after addressed line |
| `<addr>i` | Enter input mode: insert before addressed line |
| `<addr>c` | Enter input mode: change addressed line(s) |
| `<addr>d` | Delete addressed line(s) |
| `j` / `k` | Move down / up one line and print it (clamped; accepts an address) |
| `<addr>s/old/new/[g]` | Regexp substitute on addressed line(s) |
| `/re/` / `?re?` | Search forward / backward (wraps) and print match |
| `//` / `??` | Repeat last search pattern |
| `?` / `h` | Show last error detail |
| `e <file>` | Edit/load file |
| `w [file]` | Write buffer (or range) to file |
| `wq [file]` | Write and quit |
| `q` / `Q` | Quit (`q` warns once on unsaved changes; `Q` forces) |
| `=` | Show current line number |
| `card` | Toggle IBM 80-column punched-card display for printed lines |
| `help` | Show in-editor help and EBCDIC/Hollerith encoding reference |

In input mode (pink `> ` prompt), finish entering lines with a line containing only `.`. Pressing Enter on a blank line in command mode advances to and prints the next line.

---

## Function Reference

### `main.go` — CLI entry point and teletype writer

- `(*teletypeWriter).Write(p []byte) (int, error)` — Writes output to `w`, sleeping `delay` before each visible UTF-8 rune when `delay > 0`. ANSI CSI escape sequences (`ESC [ ... final`) are written immediately so Lip Gloss styling does not slow down simulated baud rates.
- `(*cardStyleFlag).String() string` — Formats the active `cardStyle` (`"off"`, `"ascii"`, or `"graphic"`) for Go's `flag` package.
- `(*cardStyleFlag).Set(s string) error` — Parses `-card` and `-punch` values: `""`, `"true"` (bare flag), or `"ascii"` selects `cardASCII`; `"graphic"` selects `cardGraphic`; any other value returns an error.
- `(*cardStyleFlag).IsBoolFlag() bool` — Always returns `true`, allowing bare `-card` and `-punch` without an explicit `=value`.
- `main()` — Parses CLI flags, configures the optional 8N1 `teletypeWriter` (delay = `10s / baud`, so 300 baud ≈ 33.3 ms/rune), initializes `Editor`, optionally loads a starting file, and runs the stdin loop switching between command mode (`: ` prompt) and input mode (`> ` prompt). On EOF during input mode, it commits pending lines with `endInput()`.

### `editor.go` — Buffer state, commands, search, substitute, and help

#### Lifecycle, formatting, and buffer helpers

- `NewEditor() *Editor` — Creates an `Editor` in `modeCommand`.
- `(*Editor).Load(name string) error` — Reads a file, normalizes `\r\n` to `\n`, trims a single trailing newline, splits into `e.lines`, sets `dot` to the last line (or `0` when empty), and clears `dirty` and `quitWarned`.
- `(*Editor).writeFile(name string) (string, error)` — Helper that writes the entire buffer to `name` (or `e.filename`), updates `filename`, and clears `dirty`/`quitWarned`.
- `(*Editor).formatLine(n int, text string, numbered bool) string` — Formats a line for display. When `e.card` is true, delegates to `renderCard`; otherwise, when `numbered` is true, prefixes the line with a zero-padded line number styled with `styleLineNum` followed by an unstyled `\t` (so Lip Gloss does not expand the tab to spaces).
- `(*Editor).lineNumWidth() int` — Returns the digit width needed for `e.lineCount()` (minimum `1`), used to zero-fill line numbers so text columns align.
- `(*Editor).lineCount() int` — Returns `len(e.lines)`.
- `(*Editor).inRange(n int) bool` — Reports whether 1-based line number `n` is within `1..len(e.lines)`.
- `(*Editor).insertAt(after int, lines []string)` — Inserts `lines` after 0-based offset `after`, clamping `after` to `0..len(e.lines)`, sets `dot` to the last inserted line, marks `dirty`, and resets `quitWarned`.
- `(*Editor).deleteRange(start, end int)` — Removes inclusive 1-based range `start..end`, marks `dirty`, resets `quitWarned`, and updates `dot` to `start` (or the new last line / `0` if empty).
- `countLines(data string) int` — Counts newline-terminated lines in written file data.

#### Input mode (`a`, `i`, `c`)

- `(*Editor).cmdInput(a addrRange, arg string, kind inputKind) (bool, string, error)` — Validates the target address (allowing `0` on an empty buffer or `0a` at top of buffer) and transitions into `modeInput`, recording `inputKind`, `inputTarget`, and `changeEnd`.
- `(*Editor).nextInputLineNumber() int` — Computes the 1-based buffer line number the next line entered in input mode will receive once committed (used to display live `-seq` numbers in TTY `-punch` mode).
- `(*Editor).pendingLineNumber() int` — Computes the 1-based buffer line number that the most recently appended line in `e.pendingInput` will receive when committed (`nextInputLineNumber() - 1`).
- `(*Editor).inputLine(line string) string` — Appends `line` to `e.pendingInput`. When `e.punchStyle != cardOff`, immediately returns a rendered punched card for `line` using `e.punchStyle`.
- `(*Editor).endInput()` — Commits `e.pendingInput` according to `inputKind` (append after target, insert before target, or delete `inputTarget..changeEnd` then insert for change), clears `pendingInput`, and returns to `modeCommand`.

#### Command dispatch and execution

- `(*Editor).Exec(line string) (quit bool, msg string, err error)` — Main command entry point. Handles blank line (advance and print next line), whole-word `help` and `card` (toggle card display, defaulting style to ASCII when toggling on from off), bare address (move `dot` and print), `/.../` and `?...` searches, bare `?` (last error hint), single-letter commands (`p`, `n`, `d`, `j`, `k`, `a`, `i`, `c`, `w`, `q`, `Q`, `e`, `=`, `h`, `s`), and `wq`.
- `(*Editor).defaultRange(cmd rune) addrRange` — Helper returning whole buffer for `w`/`W` or `dot..dot` otherwise.
- `(*Editor).normalizeRange(a addrRange, allowZero bool) (addrRange, error)` — Validates that `a` is non-negative, ordered (`start <= end`), and within buffer bounds (optionally allowing `0,0` when empty).
- `(*Editor).cmdPrint(a addrRange, arg string, numbered bool) (bool, string, error)` — Formats and joins addressed lines (defaulting to `dot`) with or without zero-filled line numbers, and sets `dot` to `a.end`.
- `(*Editor).cmdMove(a addrRange, cmd byte) (bool, string, error)` — Handles `j` (down one) and `k` (up one), starting from `a.end` when an address is given or `dot` otherwise, clamping to `1..len(e.lines)`, updating `dot`, and returning the formatted current line.
- `(*Editor).cmdDelete(a addrRange, arg string) (bool, string, error)` — Deletes the addressed range (default `dot`) via `deleteRange`.
- `(*Editor).cmdWrite(a addrRange, arg string, andQuit bool) (bool, string, error)` — Writes the addressed range (default whole buffer) to `arg` or `e.filename`. Marks the buffer clean only when writing the entire buffer to the current (or newly set) filename. Returns `quit = true` when `andQuit` is set (`wq`).
- `(*Editor).cmdQuit(arg string, force bool) (bool, string, error)` — Exits unless `dirty && !force && !quitWarned`, in which case it sets `quitWarned` and records a hint telling the user to run `q` again or `Q`.
- `(*Editor).cmdEdit(arg string) (bool, string, error)` — Loads `arg` (or reloads `e.filename`), warning once if the buffer is modified. On read failure, sets `filename` and resets buffer state like classic `ed`.
- `(*Editor).cmdLineNum(a addrRange) (bool, string, error)` — Returns the line number of `a.end` (or `dot`) styled with `styleInfo`.
- `(*Editor).cmdHelp() (bool, string, error)` — Implements `h` and bare `?`, returning `e.lastHint` (or `"no recent error"`).

#### Search, substitute, and help text

- `(*Editor).cmdSearch(addr addrRange, rest string) (bool, string, error)` — Runs `/re/` (forward) or `?re?` (backward) regexp search starting after/before `addr.end` (or `dot`), wrapping around the buffer. Empty patterns reuse `e.lastPattern`. On match, updates `dot` and returns the formatted line.
- `splitSearch(s string, delim byte) (string, string, bool)` — Extracts the search pattern up to the unescaped closing delimiter, preserving `\<delim>` and `\\` escapes, and returns the trailing text and whether a closing delimiter was found.
- `(*Editor).cmdSubst(a addrRange, rest string) (bool, string, error)` — Executes `s/pat/repl/[g]` across the addressed range (default `dot`) using any delimiter. Empty patterns reuse `e.lastPattern`; `g` replaces all matches per line instead of only the first. Updates `dot` to the last changed line, marks `dirty`, and returns the formatted line.
- `splitSubst(s string, delim byte) []string` — Splits substitution arguments on unescaped `delim` into `[pattern, replacement, flags]`, turning `\<delim>` into literal `delim`.
- `helpText(cardMode bool, cardS, punchS cardStyle, seq bool) string` — Builds the styled `help` output listing commands (including `j`/`k`), prompt colors, and the punched-card reference from `cardHelp`.

### `parse.go` — Address and range parsing

- `(*Editor).parseAddressRange(line string) (addrRange, string, error)` — Parses an optional leading address or range (`n`, `.`, `$`, `%`, `,`, `;`, `n,m`, `n,`, `,m`, `n;m`, `n;`) and returns the resolved `addrRange`, remaining command text, and any error.
- `(*Editor).parseSingleAddr(s string) (int, string, error)` — Parses one address atom (`.` for `dot`, `$` for `lineCount()`, or a decimal integer).
- `isAddrStart(b byte) bool` — Reports whether `b` can start an address or range (`.`, `$`, `,`, `;`, `%`, or digit `0`–`9`).
- `isAddrAtomStart(b byte) bool` — Reports whether `b` can start a single address atom (`.`, `$`, or digit `0`–`9`).

### `card.go` — EBCDIC CP037 / Hollerith encoding and card renderers

- `(cardStyle).String() string` — Returns `"off"`, `"ascii"`, or `"graphic"`.
- `asciiToCP037(b byte) byte` — Maps printable ASCII (`0x20..0x7e`) to IBM EBCDIC code page 037 via the `cp037` lookup table; other bytes map to EBCDIC `'?'` (`0x6f`).
- `ebcdicPunches(b byte) uint16` — Converts an EBCDIC byte to a 12-bit Hollerith punch mask where bit `i` maps to `cardRowLabels[i]` (`12`, `11`, `0`, `1`–`9`). Handles space, `&`, `-`, and `/` directly, then derives zone punches (high nibble) and digit punches (low nibble).
- `cardPunched(r rune, row int) bool` — Reports whether row `0..11` is punched for rune `r` (non-printable/non-ASCII runes are treated as `'?'`).
- `translateCardLine(line string, width int) string` — Truncates `line` to `width` runes and replaces characters outside ASCII `32..126` with `'?'`.
- `cardSequence(n int) string` — Formats an 8-digit zero-padded IBM 360 sequence number (`n * 10`) for columns 73–80.
- `cardRuler() string` — Builds the 80-column ruler marking every 10th column with `1`–`8`.
- `cardTicks() string` — Builds the 80-column tick border using `─` and `┬` at every 10th column.
- `cardCells(columns []rune, row int, holeGlyph, emptyGlyph string) string` — Renders one card row by grouping consecutive punched or unpunched cells into single Lip Gloss `Render` calls to reduce ANSI escape sequences.
- `renderASCIICard(numbered int, showNumber bool, columns []rune) string` — Renders the ASCII card layout: optional `line N` header, 80-column ruler, translated text, and 12 punch rows using yellow `O` (punched) and dim blue `.` (unpunched).
- `renderGraphicCard(numbered int, showNumber bool, columns []rune) string` — Renders the 86-column UTF-8 rounded-box card frame with ruler ticks, row-label gutter, translated text, and 12 punch rows using yellow `▪` and dim blue `▫`.
- `renderCard(line string, numbered int, showNumber, seq bool, style cardStyle) string` — Prepares the 80-column rune buffer (truncating data to 72 columns and filling columns 73–80 with `cardSequence(numbered)` when `seq` is true) and dispatches to `renderGraphicCard` or `renderASCIICard`.
- `cardHelp(cardOn bool, cardS, punchS cardStyle, seq bool) string` — Generates the in-editor help section explaining active `-card`/`-punch`/`-seq` settings, layout, glyph legends, and EBCDIC/Hollerith punch rules.

### `punch.go` — Live TTY keypunch input

- `punchGeometry(style cardStyle) (totalLines, textRow int)` — Returns the total row count and 0-based text row offset for ASCII (14 lines, row 1) or graphic (17 lines, row 3) cards without a `line N` header.
- `writePunchCard(out io.Writer, buf []rune, lineNum int, seq bool, style cardStyle, redraw bool) error` — Renders the card for `buf` with `\x1b[K` line clears (moving back up when `redraw` is true) and parks the cursor on the text row at column `5 + len(buf)`.
- `finishPunchCard(out io.Writer, style cardStyle) error` — Leaves the finished card on screen by moving from the text row down past the bottom border.
- `clearPunchCard(out io.Writer, style cardStyle) error` — Moves back to the top of the temporary card and clears it with `\x1b[J`.
- `consumeEscape(r *bufio.Reader) error` — Consumes ANSI CSI (`ESC [ ...`) and SS3 (`ESC O .`) sequences such as arrow keys so they do not punch stray characters onto the card.
- `readRuneFromReader(r *bufio.Reader) (rune, error)` — Reads one UTF-8 rune from the shared `bufio.Reader`.
- `readPunchLine(r *bufio.Reader, out io.Writer, lineNum int, seq bool, style cardStyle) (string, bool, error)` — Reads one line keystroke by keystroke, updating the rendered card live, capping input at 80 columns (72 with `-seq`), unpunching on Backspace, ignoring escape sequences, and clearing the temporary card on `.`, Ctrl-D (empty line), or Ctrl-C (`errPunchInterrupt`).
- `readPunchLineTTY(r *bufio.Reader, out io.Writer, lineNum int, seq bool, style cardStyle) (string, bool, error)` — Switches `os.Stdin` into raw mode via `github.com/charmbracelet/x/term` for one live-punched line and restores terminal state on return.

### `style.go` — IBM 3279 Lip Gloss styles

Defines shared package-level `lipgloss.Style` variables using muted IBM 3279 extended-color hex values (auto-degraded by Lip Gloss/termenv on 256/16-color terminals): `styleCmdPrompt` (turquoise `#40E0D0`), `styleInputPrompt` (pink `#FF69B4`), `styleErr` (red `#FF0000`), `styleHint` / `styleLineNum` (dim blue `#5F87AF`), `styleInfo` (green `#32CD32`), `styleHelpTitle` (underlined neutral white `#F5F5F5`), and `styleHelpCmd` (yellow `#FFD700`).

### Test files

- `editor_test.go` — Editing, range defaults, write/read/quit guard, zero-padded line numbers, `j`/`k` movement and output, and help text tests.
- `search_test.go` — Forward/backward search, wraparound, repeat (`//`/`??`), escaped delimiters, pattern reuse, and error tests.
- `teletype_test.go` — Zero-delay passthrough, ANSI escape preservation, and baud delay timing tests.
- `card_test.go` — Translation, CP037 mapping, Hollerith punches, sequence numbers, punch mode, `cardStyleFlag`, ASCII and UTF-8 graphical card rendering, and card help tests.

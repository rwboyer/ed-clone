package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type mode int

const (
	modeCommand mode = iota
	modeInput
)

type inputKind int

const (
	inputAppend inputKind = iota
	inputInsert
	inputChange
)

type Editor struct {
	lines    []string
	dot      int // 1-based; 0 means empty buffer
	filename string
	dirty    bool
	mode     mode

	// input mode state
	inputKind    inputKind
	inputTarget  int      // line address where input applies
	changeEnd    int      // for change: end of range to replace
	pendingInput []string // collected lines

	// display / search state
	card        bool      // render printed lines as 80-column punched cards
	cardStyle   cardStyle // ASCII O/. grid or UTF-8 graphical card
	cardSeq     bool      // reserve columns 73-80 for IBM 360 sequence numbers
	punchStyle  cardStyle // cardOff disables; otherwise print card for each line entered
	lastPattern string    // last regexp used by /, ?, or s

	// quit guard / error reporting
	quitWarned bool
	lastErr    string // hint for the most recent error (printed by main)
	lastHint   string // remembered detail for h / ?
}

func (e *Editor) formatLine(n int, text string, numbered bool) string {
	if e.card {
		return renderCard(text, n, numbered, e.cardSeq, e.cardStyle)
	}
	if numbered {
		w := e.lineNumWidth()
		return styleLineNum.Render(fmt.Sprintf("%0*d", w, n)) + "\t" + text
	}
	return text
}

// lineNumWidth returns the number of digits needed for the total line
// count, so zero-filled line numbers line up across the file.
func (e *Editor) lineNumWidth() int {
	n := e.lineCount()
	if n < 1 {
		return 1
	}
	return len(strconv.Itoa(n))
}

func NewEditor() *Editor {
	return &Editor{mode: modeCommand}
}

func (e *Editor) Load(name string) error {
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	text := string(b)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		e.lines = nil
		e.dot = 0
	} else {
		e.lines = strings.Split(text, "\n")
		e.dot = len(e.lines)
	}
	e.filename = name
	e.dirty = false
	e.quitWarned = false
	return nil
}

func (e *Editor) writeFile(name string) (string, error) {
	if name == "" {
		name = e.filename
	}
	if name == "" {
		return "", fmt.Errorf("no current filename")
	}
	data := ""
	if len(e.lines) > 0 {
		data = strings.Join(e.lines, "\n") + "\n"
	}
	if err := os.WriteFile(name, []byte(data), 0644); err != nil {
		return "", err
	}
	e.filename = name
	e.dirty = false
	e.quitWarned = false
	return fmt.Sprintf("%dL written to %s", len(e.lines), e.filename), nil
}

func (e *Editor) endInput() {
	entered := e.pendingInput
	switch e.inputKind {
	case inputAppend:
		e.insertAt(e.inputTarget, entered)
	case inputInsert:
		e.insertAt(e.inputTarget-1, entered)
	case inputChange:
		// delete range then insert at start-1
		start := e.inputTarget
		end := e.changeEnd
		if len(e.lines) > 0 {
			e.deleteRange(start, end)
			e.insertAt(start-1, entered)
		} else {
			e.insertAt(0, entered)
		}
	}
	e.pendingInput = nil
	e.mode = modeCommand
}

// nextInputLineNumber is the buffer line number the next line entered in
// input mode will receive once the pending input is committed.
func (e *Editor) nextInputLineNumber() int {
	n := len(e.pendingInput) + 1
	if e.inputKind == inputAppend {
		return e.inputTarget + n
	}
	if len(e.lines) == 0 {
		return n
	}
	return e.inputTarget - 1 + n
}

// pendingLineNumber is the buffer line number the most recently entered line
// will have once the pending input is committed.
func (e *Editor) pendingLineNumber() int {
	return e.nextInputLineNumber() - 1
}

func (e *Editor) inputLine(line string) string {
	e.pendingInput = append(e.pendingInput, line)
	if e.punchStyle == cardOff {
		return ""
	}
	return renderCard(line, e.pendingLineNumber(), false, e.cardSeq, e.punchStyle)
}

func (e *Editor) insertAt(after int, lines []string) {
	if len(lines) == 0 {
		return
	}
	if after < 0 {
		after = 0
	}
	if after > len(e.lines) {
		after = len(e.lines)
	}
	newLines := make([]string, 0, len(e.lines)+len(lines))
	newLines = append(newLines, e.lines[:after]...)
	newLines = append(newLines, lines...)
	newLines = append(newLines, e.lines[after:]...)
	e.lines = newLines
	e.dot = after + len(lines)
	e.dirty = true
	e.quitWarned = false
}

func (e *Editor) deleteRange(start, end int) {
	if len(e.lines) == 0 || start < 1 || end < start || end > len(e.lines) {
		return
	}
	newLines := make([]string, 0, len(e.lines)-(end-start+1))
	newLines = append(newLines, e.lines[:start-1]...)
	newLines = append(newLines, e.lines[end:]...)
	e.lines = newLines
	e.dirty = true
	e.quitWarned = false
	if len(e.lines) == 0 {
		e.dot = 0
	} else if start <= len(e.lines) {
		e.dot = start
	} else {
		e.dot = len(e.lines)
	}
}

func (e *Editor) lineCount() int { return len(e.lines) }

func (e *Editor) inRange(n int) bool { return n >= 1 && n <= len(e.lines) }

func (e *Editor) Exec(line string) (quit bool, msg string, err error) {
	e.lastErr = ""

	// empty line: print next line (classic ed nicety)
	if strings.TrimSpace(line) == "" {
		if !e.inRange(e.dot + 1) {
			return false, "", fmt.Errorf("invalid address")
		}
		e.dot++
		return false, e.formatLine(e.dot, e.lines[e.dot-1], false), nil
	}

	// help / card display toggle (whole-word commands)
	trimmed := strings.TrimSpace(line)
	if trimmed == "help" {
		return false, helpText(e.card, e.cardStyle, e.punchStyle, e.cardSeq), nil
	}
	if trimmed == "card" {
		e.card = !e.card
		if e.card && e.cardStyle == cardOff {
			e.cardStyle = cardASCII
		}
		state := "off"
		if e.card {
			state = "on"
		}
		return false, styleInfo.Render("card display " + state), nil
	}

	addr, rest, err := e.parseAddressRange(line)
	if err != nil {
		return false, "", err
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		// bare address -> print addressed line
		if addr.start < 0 {
			return false, "", fmt.Errorf("unknown command")
		}
		if !e.inRange(addr.end) {
			return false, "", fmt.Errorf("invalid address")
		}
		e.dot = addr.end
		return false, e.formatLine(e.dot, e.lines[e.dot-1], false), nil
	}

	cmd := rest[0]
	arg := strings.TrimSpace(rest[1:])

	// standard ed search commands: /re/, ?re?, and bare ? (last error)
	if cmd == '/' || cmd == '?' {
		if cmd == '?' && len(rest) == 1 {
			return e.cmdHelp()
		}
		return e.cmdSearch(addr, rest)
	}

	switch cmd {
	case 'p':
		return e.cmdPrint(addr, arg, false)
	case 'n':
		return e.cmdPrint(addr, arg, true)
	case 'd':
		return e.cmdDelete(addr, arg)
	case 'j', 'k':
		return e.cmdMove(addr, cmd)
	case 'a':
		return e.cmdInput(addr, arg, inputAppend)
	case 'i':
		return e.cmdInput(addr, arg, inputInsert)
	case 'c':
		return e.cmdInput(addr, arg, inputChange)
	case 'w':
		return e.cmdWrite(addr, arg, false)
	case 'q':
		return e.cmdQuit(arg, false)
	case 'Q':
		return e.cmdQuit(arg, true)
	case 'e':
		return e.cmdEdit(arg)
	case '=':
		return e.cmdLineNum(addr)
	case 'h':
		return e.cmdHelp()
	case 's':
		return e.cmdSubst(addr, rest) // pass rest to preserve delimiter/spacing
	default:
		// handle wq
		if strings.HasPrefix(rest, "wq") {
			return e.cmdWrite(addr, strings.TrimSpace(rest[2:]), true)
		}
		return false, "", fmt.Errorf("unknown command")
	}
}

type addrRange struct {
	start    int
	end      int
	explicit bool // whether an address was provided
}

func (e *Editor) defaultRange(cmd rune) addrRange {
	// sensible defaults
	switch cmd {
	case 'w', 'W':
		return addrRange{start: 1, end: e.lineCount(), explicit: false}
	default:
		d := e.dot
		if d == 0 {
			d = 0
		}
		return addrRange{start: d, end: d, explicit: false}
	}
}

func (e *Editor) normalizeRange(a addrRange, allowZero bool) (addrRange, error) {
	if a.start < 0 || a.end < 0 {
		return a, fmt.Errorf("invalid address")
	}
	if e.lineCount() == 0 {
		if allowZero && a.start == 0 && a.end == 0 {
			return a, nil
		}
		return a, fmt.Errorf("invalid address")
	}
	if a.start < 1 || a.end > e.lineCount() || a.start > a.end {
		return a, fmt.Errorf("invalid address")
	}
	return a, nil
}

func (e *Editor) cmdPrint(a addrRange, arg string, numbered bool) (bool, string, error) {
	if arg != "" {
		return false, "", fmt.Errorf("unexpected address")
	}
	if !a.explicit {
		a = addrRange{start: e.dot, end: e.dot, explicit: true}
	}
	var err error
	a, err = e.normalizeRange(a, false)
	if err != nil {
		return false, "", err
	}
	out := make([]string, 0, a.end-a.start+1)
	for i := a.start; i <= a.end; i++ {
		out = append(out, e.formatLine(i, e.lines[i-1], numbered))
	}
	e.dot = a.end
	return false, strings.Join(out, "\n"), nil
}

// cmdMove moves the current line down (j) or up (k) by one, like vim,
// and returns the formatted current line. An explicit address (or range)
// sets the base line; movement is clamped at the first and last line.
func (e *Editor) cmdMove(a addrRange, cmd byte) (bool, string, error) {
	if e.lineCount() == 0 {
		return false, "", fmt.Errorf("empty buffer")
	}
	base := e.dot
	if a.explicit {
		base = a.end
	}
	if base < 1 {
		base = 1
	}
	target := base
	if cmd == 'j' {
		target = base + 1
		if target > e.lineCount() {
			target = e.lineCount()
		}
	} else {
		target = base - 1
		if target < 1 {
			target = 1
		}
	}
	e.dot = target
	return false, e.formatLine(e.dot, e.lines[e.dot-1], false), nil
}

func (e *Editor) cmdDelete(a addrRange, arg string) (bool, string, error) {
	if arg != "" {
		return false, "", fmt.Errorf("unexpected address")
	}
	if !a.explicit {
		a = addrRange{start: e.dot, end: e.dot, explicit: true}
	}
	var err error
	a, err = e.normalizeRange(a, false)
	if err != nil {
		return false, "", err
	}
	e.deleteRange(a.start, a.end)
	return false, "", nil
}

func (e *Editor) cmdInput(a addrRange, arg string, kind inputKind) (bool, string, error) {
	if arg != "" {
		return false, "", fmt.Errorf("unexpected address")
	}
	if !a.explicit {
		a = addrRange{start: e.dot, end: e.dot, explicit: true}
	}

	if e.lineCount() == 0 {
		// empty buffer: allow append/insert/change at 0
		a.start, a.end = 0, 0
	} else {
		// allow 0a to append at top
		if kind == inputAppend && a.explicit && a.start == 0 && a.end == 0 {
			// ok
		} else {
			var err error
			a, err = e.normalizeRange(a, false)
			if err != nil {
				return false, "", err
			}
		}
	}

	e.mode = modeInput
	e.inputKind = kind
	switch kind {
	case inputAppend:
		e.inputTarget = a.end
		e.changeEnd = a.end
	case inputInsert:
		// insert before a.end; on empty buffer insert at 0
		e.inputTarget = a.end
		e.changeEnd = a.end
	case inputChange:
		e.inputTarget = a.start
		e.changeEnd = a.end
	}
	e.pendingInput = nil
	return false, "", nil
}

func (e *Editor) cmdWrite(a addrRange, arg string, andQuit bool) (bool, string, error) {
	name := strings.TrimSpace(arg)
	if name == "" {
		name = e.filename
	}
	// write respects explicit range; default whole file
	if !a.explicit {
		a = addrRange{start: 1, end: e.lineCount(), explicit: true}
	}
	if e.lineCount() == 0 {
		a.start, a.end = 0, 0
	} else {
		var err error
		a, err = e.normalizeRange(a, false)
		if err != nil {
			return false, "", err
		}
	}
	if name == "" {
		return false, "", fmt.Errorf("no current filename")
	}
	// if writing a range different from whole file, only write that range
	var data string
	if e.lineCount() == 0 {
		data = ""
	} else if a.start == 1 && a.end == e.lineCount() {
		data = strings.Join(e.lines, "\n") + "\n"
	} else if a.start == 0 && a.end == 0 {
		data = ""
	} else {
		data = strings.Join(e.lines[a.start-1:a.end], "\n") + "\n"
	}
	if err := os.WriteFile(name, []byte(data), 0644); err != nil {
		return false, "", err
	}
	// only mark clean if we wrote the whole buffer to the current filename
	if (a.start == 1 && a.end == e.lineCount()) || e.lineCount() == 0 {
		if name == e.filename || e.filename == "" {
			e.filename = name
			e.dirty = false
			e.quitWarned = false
		}
	}
	msg := styleInfo.Render(fmt.Sprintf("%dL written to %s", countLines(data), name))
	if andQuit {
		return true, msg, nil
	}
	return false, msg, nil
}

func countLines(data string) int {
	if data == "" {
		return 0
	}
	return strings.Count(data, "\n")
}

func (e *Editor) cmdQuit(arg string, force bool) (bool, string, error) {
	if arg != "" {
		return false, "", fmt.Errorf("unexpected address")
	}
	if !force && e.dirty && !e.quitWarned {
		e.quitWarned = true
		e.lastErr = "buffer has unsaved changes (use q again or Q to force)"
		e.lastHint = e.lastErr
		return false, "", fmt.Errorf("warning: buffer modified")
	}
	return true, "", nil
}

func (e *Editor) cmdEdit(arg string) (bool, string, error) {
	name := strings.TrimSpace(arg)
	if name == "" {
		name = e.filename
	}
	if name == "" {
		return false, "", fmt.Errorf("no current filename")
	}
	if e.dirty && !e.quitWarned {
		e.quitWarned = true
		e.lastErr = "buffer has unsaved changes (use e again or Q/q! equivalent not supported; use Q then e)"
		e.lastHint = e.lastErr
		return false, "", fmt.Errorf("warning: buffer modified")
	}
	// reset warning on confirmed edit
	e.quitWarned = false
	if err := e.Load(name); err != nil {
		// like ed: set filename, error
		e.filename = name
		e.lines = nil
		e.dot = 0
		e.dirty = false
		return false, "", err
	}
	return false, styleInfo.Render(fmt.Sprintf("%dL read from %s", len(e.lines), e.filename)), nil
}

func (e *Editor) cmdLineNum(a addrRange) (bool, string, error) {
	addr := e.dot
	if a.explicit {
		addr = a.end
	}
	if addr < 0 || addr > e.lineCount() {
		return false, "", fmt.Errorf("invalid address")
	}
	return false, styleInfo.Render(strconv.Itoa(addr)), nil
}

func (e *Editor) cmdHelp() (bool, string, error) {
	if e.lastHint == "" {
		return false, styleHint.Render("no recent error"), nil
	}
	return false, styleHint.Render(e.lastHint), nil
}

func (e *Editor) cmdSearch(addr addrRange, rest string) (bool, string, error) {
	delim := rest[0]
	forward := delim == '/'
	pat, trailing, ok := splitSearch(rest[1:], delim)
	if !ok {
		e.lastHint = "unterminated search pattern"
		return false, "", fmt.Errorf("invalid search pattern")
	}
	if strings.TrimSpace(trailing) != "" {
		e.lastHint = "unexpected text after search pattern"
		return false, "", fmt.Errorf("invalid search pattern")
	}
	if pat == "" {
		pat = e.lastPattern
		if pat == "" {
			e.lastHint = "no previous search pattern"
			return false, "", fmt.Errorf("no previous pattern")
		}
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		e.lastErr = err.Error()
		e.lastHint = err.Error()
		return false, "", fmt.Errorf("invalid pattern")
	}
	e.lastPattern = pat

	n := e.lineCount()
	if n == 0 {
		e.lastHint = "no match for /" + pat + "/"
		return false, "", fmt.Errorf("no match")
	}
	start := e.dot
	if addr.explicit && e.inRange(addr.end) {
		start = addr.end
	}
	for k := 1; k <= n; k++ {
		idx := start + k
		if forward {
			if idx > n {
				idx -= n
			}
		} else {
			idx = start - k
			if idx < 1 {
				idx += n
			}
		}
		if re.MatchString(e.lines[idx-1]) {
			e.dot = idx
			return false, e.formatLine(idx, e.lines[idx-1], false), nil
		}
	}
	e.lastHint = "no match for /" + pat + "/"
	return false, "", fmt.Errorf("no match")
}

func splitSearch(s string, delim byte) (string, string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == delim || s[i+1] == '\\') {
			b.WriteByte(s[i])
			b.WriteByte(s[i+1])
			i++
			continue
		}
		if s[i] == delim {
			return b.String(), s[i+1:], true
		}
		b.WriteByte(s[i])
	}
	return "", "", false
}

func (e *Editor) cmdSubst(a addrRange, rest string) (bool, string, error) {
	// rest starts with 's'
	if !a.explicit {
		a = addrRange{start: e.dot, end: e.dot, explicit: true}
	}
	var err error
	a, err = e.normalizeRange(a, false)
	if err != nil {
		return false, "", err
	}
	// parse s/pat/repl/flags
	if len(rest) < 2 {
		return false, "", fmt.Errorf("invalid substitution")
	}
	delim := rest[1]
	// split by delim, respecting that it's simple (no escapes except delim)
	parts := splitSubst(rest[2:], delim)
	if len(parts) < 2 {
		return false, "", fmt.Errorf("invalid substitution")
	}
	pat := parts[0]
	repl := parts[1]
	flags := ""
	if len(parts) >= 3 {
		flags = parts[2]
	}
	global := strings.Contains(flags, "g")
	if pat == "" {
		pat = e.lastPattern
		if pat == "" {
			e.lastHint = "no previous search pattern"
			return false, "", fmt.Errorf("no previous pattern")
		}
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		e.lastErr = err.Error()
		e.lastHint = err.Error()
		return false, "", fmt.Errorf("invalid pattern")
	}
	e.lastPattern = pat
	changed := 0
	for i := a.start - 1; i <= a.end-1; i++ {
		line := e.lines[i]
		var newline string
		if global {
			newline = re.ReplaceAllString(line, repl)
		} else {
			loc := re.FindStringIndex(line)
			if loc == nil {
				continue
			}
			newline = line[:loc[0]] + re.ReplaceAllString(line[loc[0]:loc[1]], repl) + line[loc[1]:]
		}
		if newline != line {
			e.lines[i] = newline
			changed++
			e.dot = i + 1
		}
	}
	if changed == 0 {
		return false, "", fmt.Errorf("no match")
	}
	e.dirty = true
	e.quitWarned = false
	return false, e.formatLine(e.dot, e.lines[e.dot-1], false), nil
}

func splitSubst(s string, delim byte) []string {
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == delim {
			parts = append(parts, cur.String())
			cur.Reset()
			if len(parts) == 2 {
				// rest is flags
				parts = append(parts, s[i+1:])
				return parts
			}
			continue
		}
		// allow escaping delim
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == delim {
			cur.WriteByte(delim)
			i++
			continue
		}
		cur.WriteByte(s[i])
	}
	parts = append(parts, cur.String())
	return parts
}

func helpText(cardMode bool, cardS, punchS cardStyle, seq bool) string {
	var b strings.Builder
	b.WriteString(styleHelpTitle.Render("edc - tiny ed clone") + "\n")
	b.WriteString(styleHint.Render("Addresses: n  .  $  %  ,  a,b   (default: current line)") + "\n\n")
	cmds := []struct{ cmd, desc string }{
		{"<addr>p", "print lines"},
		{"<addr>n", "print lines with numbers"},
		{"<addr>a", "enter input mode: append after addressed line"},
		{"<addr>i", "enter input mode: insert before addressed line"},
		{"<addr>c", "enter input mode: change addressed lines"},
		{"<addr>d", "delete lines"},
		{"j", "move down one line and print"},
		{"k", "move up one line and print"},
		{"<addr>s/old/new/[g]", "substitute (regexp) on addressed lines"},
		{"/re/", "search forward from current line (wraps); print match"},
		{"?re?", "search backward from current line (wraps); print match"},
		{"// / ??", "repeat last search pattern"},
		{"?", "show last error detail"},
		{"e <file>", "edit/load file"},
		{"w [file]", "write buffer (or range) to file"},
		{"wq [file]", "write and quit"},
		{"q / Q", "quit (Q forces; q warns on unsaved changes)"},
		{"=", "show current line number"},
		{"card", "toggle IBM 80-column EBCDIC punched card display"},
		{"h", "show last error detail"},
		{"help", "show this help"},
	}
	for _, c := range cmds {
		b.WriteString("  " + styleHelpCmd.Render(fmt.Sprintf("%-22s", c.cmd)) + c.desc + "\n")
	}
	b.WriteString("\n" + styleHint.Render("Modes: command prompt ':' (turquoise)  |  input prompt '>' (pink). End input with a line containing only '.'"))
	b.WriteString(cardHelp(cardMode, cardS, punchS, seq))
	return b.String()
}

package main

import (
	"strconv"
	"strings"
	"testing"
)

func TestTranslateCardLine(t *testing.T) {
	got := translateCardLine("Hi\x00é"+strings.Repeat("x", 90), cardWidth)
	if len([]rune(got)) != cardWidth {
		t.Fatalf("width=%d", len([]rune(got)))
	}
	if !strings.HasPrefix(got, "Hi??xxxx") {
		t.Fatalf("got=%q", got)
	}
	if got := translateCardLine(strings.Repeat("x", 90), cardDataWidth); len([]rune(got)) != cardDataWidth {
		t.Fatalf("data width=%d", len([]rune(got)))
	}
}

func TestASCIIToCP037(t *testing.T) {
	for _, tc := range []struct {
		ascii byte
		want  byte
	}{
		{' ', 0x40}, {'&', 0x50}, {'-', 0x60}, {'/', 0x61},
		{'0', 0xf0}, {'9', 0xf9}, {'A', 0xc1}, {'I', 0xc9},
		{'J', 0xd1}, {'R', 0xd9}, {'S', 0xe2}, {'Z', 0xe9},
		{'.', 0x4b}, {'!', 0x5a}, {':', 0x7a}, {'?', 0x6f},
		{'a', 0x81}, {'z', 0xa9}, {'=', 0x7e}, {'|', 0x4f},
		{0x00, 0x6f}, {0x7f, 0x6f}, {0xff, 0x6f},
	} {
		if got := asciiToCP037(tc.ascii); got != tc.want {
			t.Errorf("asciiToCP037(%#x)=%#x, want %#x", tc.ascii, got, tc.want)
		}
	}
}

// punchedRows returns the row numbers (12, 11, 0..9) punched for r.
func punchedRows(r rune) []int {
	var rows []int
	for i, label := range cardRowLabels {
		if cardPunched(r, i) {
			n, _ := strconv.Atoi(strings.TrimSpace(label))
			rows = append(rows, n)
		}
	}
	return rows
}

func TestCardPunched(t *testing.T) {
	for _, tc := range []struct {
		ch   rune
		want []int
	}{
		{'A', []int{12, 1}}, // EBCDIC 0xC1
		{'a', []int{12, 1}}, // lowercase shares uppercase punches on a 029
		{'I', []int{12, 9}},
		{'J', []int{11, 1}},
		{'R', []int{11, 9}},
		{'S', []int{0, 2}},
		{'Z', []int{0, 9}},
		{'0', []int{0}},
		{'1', []int{1}},
		{'9', []int{9}},
		{'.', []int{12, 3, 8}},
		{',', []int{0, 3, 8}},
		{'!', []int{11, 2, 8}},
		{':', []int{2, 8}},
		{'=', []int{6, 8}},
		{'?', []int{0, 7, 8}},
		{'&', []int{12}},
		{'-', []int{11}},
		{'/', []int{0, 1}},
		{' ', nil},
		{0x00, []int{0, 7, 8}}, // non-printable -> '?'
		{0xe9, []int{0, 7, 8}}, // non-ASCII -> '?'
	} {
		got := punchedRows(tc.ch)
		if strings.Join(itoa(got), ",") != strings.Join(itoa(tc.want), ",") {
			t.Errorf("punches for %q = %v, want %v", tc.ch, got, tc.want)
		}
	}
}

func itoa(nums []int) []string {
	out := make([]string, len(nums))
	for i, n := range nums {
		out[i] = strconv.Itoa(n)
	}
	return out
}

func TestRenderCardAndFormatLine(t *testing.T) {
	out := renderCard("A", 3, true, false, cardASCII)
	if !strings.Contains(out, "line 3") {
		t.Fatalf("missing line number:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	if len(lines) != 3+len(cardRowLabels) {
		t.Fatalf("got %d lines, want %d", len(lines), 3+len(cardRowLabels))
	}
	if !strings.HasPrefix(lines[2], "    A") {
		t.Fatalf("translated line=%q", lines[2])
	}
	for i, label := range cardRowLabels {
		if !strings.HasPrefix(lines[3+i], label+"  ") {
			t.Fatalf("row %d label=%q", i, lines[3+i])
		}
		// strip ANSI to count visible columns
		plain := stripANSI(lines[3+i])
		if len([]rune(plain)) != 4+cardWidth {
			t.Fatalf("row %d width=%d", i, len([]rune(plain)))
		}
	}
	// 'A' punches row 12 (index 0) and row 1 (index 3), first column (offset 4)
	if !strings.HasPrefix(stripANSI(lines[3])[4:], "O") || !strings.HasPrefix(stripANSI(lines[6])[4:], "O") {
		t.Fatalf("expected 'A' punches in rows 12 and 1:\n%s", stripANSI(out))
	}
}

func TestCardSequence(t *testing.T) {
	for _, tc := range []struct {
		n    int
		want string
	}{
		{1, "00000010"},
		{3, "00000030"},
		{42, "00000420"},
		{12345678, "23456780"},
	} {
		if got := cardSequence(tc.n); got != tc.want {
			t.Errorf("cardSequence(%d)=%q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestRenderCardWithSequence(t *testing.T) {
	out := renderCard(strings.Repeat("X", 80), 1, false, true, cardASCII)
	lines := strings.Split(out, "\n")
	if len(lines) != 2+len(cardRowLabels) {
		t.Fatalf("got %d lines, want %d", len(lines), 2+len(cardRowLabels))
	}
	text := stripANSI(lines[1])
	if !strings.HasPrefix(text, "    "+strings.Repeat("X", cardDataWidth)+"00000010") {
		t.Fatalf("card text=%q", text)
	}
	if len([]rune(text)) != 4+cardWidth {
		t.Fatalf("card text width=%d", len([]rune(text)))
	}
	// Sequence 00000010 in columns 73-80: only row 1 punched at column 79;
	// the other seven digits punch row 0, as do all 72 data 'X's.
	row0 := stripANSI(lines[4])  // label " 0"
	row1 := stripANSI(lines[5])  // label " 1"
	row7 := stripANSI(lines[11]) // label " 7"
	if got := row0[4:]; got != strings.Repeat("O", 78)+".O" {
		t.Fatalf("row 0=%q", got)
	}
	if got := row1[4:]; got != strings.Repeat(".", 78)+"O." {
		t.Fatalf("row 1=%q", got)
	}
	if got := row7[4:]; got != strings.Repeat("O", cardDataWidth)+strings.Repeat(".", cardSeqWidth) {
		t.Fatalf("row 7=%q", got)
	}
}

func TestCardSeqEditorAndHelp(t *testing.T) {
	e := NewEditor()
	e.card = true
	e.cardSeq = true
	e.lines = []string{"A"}
	e.dot = 1
	_, msg, err := e.Exec("p")
	if err != nil || !strings.Contains(msg, "00000010") {
		t.Fatalf("card print missing sequence: msg=%q err=%v", msg, err)
	}
	_, msg, err = e.Exec("help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Sequence numbers on (columns 73-80)",
		"with -seq",
		"columns 73-80 hold an 8-digit IBM 360 sequence number (line x 10)",
		"lines over 72 columns truncated",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("help missing %q", want)
		}
	}
}

func TestPunchModeInputAndListings(t *testing.T) {
	e := NewEditor()
	e.punchStyle = cardASCII
	e.lines = []string{"first"}
	e.dot = 1

	// Normal listings stay plain.
	if _, msg, err := e.Exec("1p"); err != nil || msg != "first" {
		t.Fatalf("plain listing: msg=%q err=%v", msg, err)
	}
	if _, _, err := e.Exec("a"); err != nil || e.mode != modeInput {
		t.Fatalf("append mode: err=%v", err)
	}
	cardA := e.inputLine("A")
	cardB := e.inputLine("B")
	if e.mode != modeInput {
		t.Fatal("cards should print before input ends")
	}
	for _, tc := range []struct{ ch, out string }{{"A", cardA}, {"B", cardB}} {
		lines := strings.Split(tc.out, "\n")
		if len(lines) != 2+len(cardRowLabels) {
			t.Fatalf("got %d lines, want one card", len(lines))
		}
		if plain := stripANSI(tc.out); !strings.Contains(plain, "    "+string(tc.ch)+"\n") {
			t.Fatalf("missing entered line in card output:\n%s", plain)
		}
	}
	// 'A' punches rows 12 and 1 in its card.
	plainA := stripANSI(cardA)
	if !strings.Contains(plainA, "12  O") || !strings.Contains(plainA, " 1  O") {
		t.Fatalf("missing punch holes in card output:\n%s", plainA)
	}
	e.endInput()
	if e.mode != modeCommand {
		t.Fatal("still in input mode")
	}
	if _, msg, err := e.Exec("2,3p"); err != nil || msg != "A\nB" {
		t.Fatalf("listing after punch: msg=%q err=%v", msg, err)
	}

	// Changing a line prints the card for the new line as it is entered.
	if _, _, err := e.Exec("1c"); err != nil {
		t.Fatal(err)
	}
	cardZ := stripANSI(e.inputLine("Z"))
	if !strings.Contains(cardZ, "    Z\n") || !strings.Contains(cardZ, " 0  O") || !strings.Contains(cardZ, " 9  O") {
		t.Fatalf("unexpected change card output:\n%s", cardZ)
	}
	e.endInput()
	if _, msg, err := e.Exec("1,3p"); err != nil || msg != "Z\nA\nB" {
		t.Fatalf("listing after change: msg=%q err=%v", msg, err)
	}

	// Empty input prints nothing.
	if _, _, err := e.Exec("i"); err != nil {
		t.Fatal(err)
	}
	e.endInput()
}

func TestPunchModeWithSequenceAndHelp(t *testing.T) {
	e := NewEditor()
	e.punchStyle = cardASCII
	e.cardSeq = true

	// Sequence number reflects the line number each entered line will have.
	if _, _, err := e.Exec("a"); err != nil {
		t.Fatal(err)
	}
	if got := stripANSI(e.inputLine("A")); !strings.Contains(got, "00000010") {
		t.Fatalf("first line sequence: %q", got)
	}
	if got := stripANSI(e.inputLine("B")); !strings.Contains(got, "00000020") {
		t.Fatalf("second line sequence: %q", got)
	}
	e.endInput()

	if _, _, err := e.Exec("1i"); err != nil {
		t.Fatal(err)
	}
	if got := stripANSI(e.inputLine("X")); !strings.Contains(got, "00000010") {
		t.Fatalf("insert sequence: %q", got)
	}
	e.endInput()

	if _, _, err := e.Exec("3c"); err != nil {
		t.Fatal(err)
	}
	if got := stripANSI(e.inputLine("Y")); !strings.Contains(got, "00000030") {
		t.Fatalf("change sequence: %q", got)
	}
	e.endInput()

	_, msg, err := e.Exec("help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Punch mode: -punch=ascii.",
		"-punch (ascii) or -punch=graphic: live keypunch card per keystroke on a TTY (per-line when piped) in a/i/c",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("help missing %q", want)
		}
	}
}

func TestCardStyleFlag(t *testing.T) {
	for _, flagName := range []string{"card", "punch"} {
		f := &cardStyleFlag{name: flagName}
		if !f.IsBoolFlag() || f.String() != "off" {
			t.Fatalf("initial flag %s: bool=%v style=%s", flagName, f.IsBoolFlag(), f.String())
		}
		for _, tc := range []struct {
			in    string
			style cardStyle
			ok    bool
		}{
			{"true", cardASCII, true}, // bare -card / -punch
			{"ascii", cardASCII, true},
			{"graphic", cardGraphic, true},
			{"off", cardOff, false},
			{"false", cardOff, false},
			{"GRAPHIC", cardOff, false},
			{"utf8", cardOff, false},
		} {
			g := &cardStyleFlag{name: flagName}
			err := g.Set(tc.in)
			if (err == nil) != tc.ok || g.style != tc.style {
				t.Errorf("Set(%q) on -%s=(%v,%v), want (%v,ok=%v)", tc.in, flagName, g.style, err, tc.style, tc.ok)
			}
			if err != nil && !strings.Contains(err.Error(), "invalid -"+flagName) {
				t.Errorf("error %q missing -%s", err, flagName)
			}
		}
	}
}

func TestRenderGraphicCard(t *testing.T) {
	out := renderCard("A", 3, true, false, cardGraphic)
	lines := strings.Split(out, "\n")
	if len(lines) != 6+len(cardRowLabels) {
		t.Fatalf("got %d lines, want %d", len(lines), 6+len(cardRowLabels))
	}
	if lines[0] != "line 3" {
		t.Fatalf("header=%q", lines[0])
	}
	for i, line := range lines[1:] {
		plain := stripANSI(line)
		if len([]rune(plain)) != cardLineWidth {
			t.Fatalf("card line %d width=%d, want %d: %q", i, len([]rune(plain)), cardLineWidth, plain)
		}
	}
	top := "╭" + strings.Repeat("─", cardLineWidth-2) + "╮"
	bottom := "╰" + strings.Repeat("─", cardLineWidth-2) + "╯"
	if stripANSI(lines[1]) != top || stripANSI(lines[len(lines)-1]) != bottom {
		t.Fatalf("bad rounded border:\n%s", stripANSI(out))
	}
	ruler, ticks := stripANSI(lines[2]), stripANSI(lines[3])
	for k := 1; k <= 8; k++ {
		pos := 4 + k*10 // 1-based: 4-char prefix, then 10-column decades
		if []rune(ruler)[pos-1] != rune('0'+k) || []rune(ticks)[pos-1] != '┬' {
			t.Fatalf("ruler/tick mismatch at %d: %q / %q", pos, ruler, ticks)
		}
	}
	if !strings.HasPrefix(stripANSI(lines[4]), "│  │A") {
		t.Fatalf("text line=%q", stripANSI(lines[4]))
	}
	// 'A' punches rows 12 (index 0) and 1 (index 3) in column 1.
	row12 := stripANSI(lines[5])
	row11 := stripANSI(lines[6])
	row1 := stripANSI(lines[8])
	if !strings.HasPrefix(row12, "│12│"+cardHoleGlyph) || !strings.HasPrefix(row11, "│11│"+cardEmptyGlyph) || !strings.HasPrefix(row1, "│ 1│"+cardHoleGlyph) {
		t.Fatalf("unexpected holes:\n%s", stripANSI(out))
	}
}

func TestRenderGraphicCardWithSequence(t *testing.T) {
	out := renderCard(strings.Repeat("X", 80), 1, false, true, cardGraphic)
	lines := strings.Split(out, "\n")
	if len(lines) != 5+len(cardRowLabels) {
		t.Fatalf("got %d lines, want %d", len(lines), 5+len(cardRowLabels))
	}
	text := stripANSI(lines[3])
	if !strings.HasPrefix(text, "│  │"+strings.Repeat("X", cardDataWidth)+"00000010") {
		t.Fatalf("card text=%q", text)
	}
	// Sequence 00000010: row 0 punched at columns 1-78 and 80; row 1 at column 79.
	row0 := stripANSI(lines[6])  // label " 0"
	row1 := stripANSI(lines[7])  // label " 1"
	row7 := stripANSI(lines[13]) // label " 7"
	cells := func(row string) string { return string([]rune(row)[4:]) }
	if got := cells(row0); got != strings.Repeat(cardHoleGlyph, 78)+cardEmptyGlyph+cardHoleGlyph+" │" {
		t.Fatalf("row 0=%q", got)
	}
	if got := cells(row1); got != strings.Repeat(cardEmptyGlyph, 78)+cardHoleGlyph+cardEmptyGlyph+" │" {
		t.Fatalf("row 1=%q", got)
	}
	if got := cells(row7); got != strings.Repeat(cardHoleGlyph, cardDataWidth)+strings.Repeat(cardEmptyGlyph, cardSeqWidth)+" │" {
		t.Fatalf("row 7=%q", got)
	}
}

func TestGraphicStyleEditorHelpAndPunch(t *testing.T) {
	e := NewEditor()
	e.card = true
	e.cardStyle = cardGraphic
	e.cardSeq = true
	e.lines = []string{"A"}
	e.dot = 1
	_, msg, err := e.Exec("p")
	if err != nil || !strings.Contains(msg, "╭") || !strings.Contains(msg, cardHoleGlyph) || !strings.Contains(msg, "00000010") {
		t.Fatalf("card print missing graphical style: msg=%q err=%v", stripANSI(msg), err)
	}
	_, msg, err = e.Exec("help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Card display is on (-card=graphic)",
		"Punch mode: -punch=off.",
		"-card (ascii) or -card=graphic",
		"-punch (ascii) or -punch=graphic",
		cardHoleGlyph + " = punched (yellow), " + cardEmptyGlyph + " = unpunched (dim blue)",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("help missing %q", want)
		}
	}

	// Punch style is independent of the listing card style.
	e.card = false
	e.punchStyle = cardGraphic
	if _, _, err := e.Exec("0a"); err != nil {
		t.Fatal(err)
	}
	cardOut := stripANSI(e.inputLine("A"))
	if !strings.Contains(cardOut, "╭") || !strings.Contains(cardOut, cardHoleGlyph) || !strings.Contains(cardOut, "00000010") {
		t.Fatalf("punch mode ignored graphical style:\n%s", cardOut)
	}
	e.endInput()
	if _, msg, err := e.Exec("1p"); err != nil || msg != "A" {
		t.Fatalf("plain listing: msg=%q err=%v", msg, err)
	}

	e.punchStyle = cardASCII
	if _, _, err := e.Exec("1i"); err != nil {
		t.Fatal(err)
	}
	asciiOut := stripANSI(e.inputLine("B"))
	if !strings.Contains(asciiOut, "    B ") || !strings.Contains(asciiOut, "12  O") {
		t.Fatalf("punch ascii style ignored:\n%s", asciiOut)
	}
	e.endInput()

	e.punchStyle = cardOff
	if _, _, err := e.Exec("1a"); err != nil {
		t.Fatal(err)
	}
	if got := e.inputLine("C"); got != "" {
		t.Fatalf("punch off still printed: %q", got)
	}
	e.endInput()
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			if i < len(s) {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func TestCardModePrint(t *testing.T) {
	e := NewEditor()
	e.lines = []string{"A"}
	e.dot = 1
	if got := e.formatLine(1, e.lines[0], false); got != "A" {
		t.Fatalf("default format=%q", got)
	}
	if _, msg, err := e.Exec("card"); err != nil || !strings.Contains(msg, "card display on") || !e.card {
		t.Fatalf("toggle on: msg=%q card=%v err=%v", msg, e.card, err)
	}
	_, msg, err := e.Exec("p")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "    A") || !strings.Contains(msg, "12  ") {
		t.Fatalf("unexpected card output: %q", msg)
	}
	if _, msg, err := e.Exec("card"); err != nil || !strings.Contains(msg, "card display off") || e.card {
		t.Fatalf("toggle off: msg=%q card=%v err=%v", msg, e.card, err)
	}
	if _, msg, err := e.Exec("p"); err != nil || msg != "A" {
		t.Fatalf("plain print after toggle off: msg=%q err=%v", msg, err)
	}
}

func TestHelpExplainsCardLayout(t *testing.T) {
	e := NewEditor()
	_, msg, err := e.Exec("help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"IBM 80-column punched card display",
		"EBCDIC / Hollerith",
		"Card display is off",
		"ASCII -> EBCDIC (CP037)",
		"zone punches",
		"8 and 9 are extra EBCDIC zone punches",
		"A-I = 12 + 1..9",
		"J-R = 11 + 1..9",
		"S-Z = 0 + 2..9",
		"lowercase shares punches",
		"'&' = 12",
		"'-' = 11",
		"'/' = 0-1",
		"0xC1",
		"rows 12 and 1",
		"O = punched",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("help missing %q", want)
		}
	}
	if _, _, err := e.Exec("card"); err != nil {
		t.Fatal(err)
	}
	_, msg, err = e.Exec("help")
	if err != nil || !strings.Contains(msg, "Card display is on") {
		t.Fatalf("help did not reflect enabled card display: err=%v", err)
	}
}

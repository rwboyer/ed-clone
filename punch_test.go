package main

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestReadPunchLineKeystrokesAndBackspace(t *testing.T) {
	var out bytes.Buffer
	// Type 'A', 'B', backspace 'B', type '1', press Enter.
	in := bufio.NewReader(strings.NewReader("AB\x7f1\r"))
	line, eof, err := readPunchLine(in, &out, 1, false, cardGraphic)
	if err != nil || eof || line != "A1" {
		t.Fatalf("got (%q, eof=%v, err=%v), want (\"A1\", false, nil)", line, eof, err)
	}
	raw := out.String()
	// Verify initial draw + redraw cursor escapes are present.
	if !strings.Contains(raw, "\x1b[3A\r") {
		t.Fatalf("expected redraw cursor-up sequence for graphic card")
	}
	// Final card frame should contain "A1" and end by moving down 13 rows.
	if !strings.HasSuffix(raw, "\x1b[13B\r\n") {
		t.Fatalf("expected graphic finish sequence, tail=%q", raw[len(raw)-20:])
	}
	// Cursor moved to col 5 (blank), 6 ('A'), 7 ('B'), 6 (after backspace), 7 ('1').
	for _, want := range []string{"\x1b[13A\x1b[5G", "\x1b[13A\x1b[6G", "\x1b[13A\x1b[7G"} {
		if !strings.Contains(raw, want) {
			t.Errorf("missing cursor position %q", want)
		}
	}
	// Row 12 punch for 'A' and row 1 punch for 'A'/'1' should appear in final render.
	plain := stripANSI(raw)
	if !strings.Contains(plain, "│  │A1") {
		t.Fatalf("final graphic card missing A1 text row")
	}
	if !strings.Contains(plain, "│12│"+cardHoleGlyph+cardEmptyGlyph) {
		t.Fatalf("final graphic card missing row 12 punch for A")
	}
	// After backspacing 'B' and typing '1', row 2 must be unpunched (no hole in col 2).
	lastRow2Idx := strings.LastIndex(plain, "│ 2│")
	if lastRow2Idx < 0 {
		t.Fatal("missing row 2")
	}
	row2 := plain[lastRow2Idx : lastRow2Idx+len("│ 2│")+len(cardEmptyGlyph)*2]
	if strings.Contains(row2, cardHoleGlyph) {
		t.Fatalf("backspaced B left punch in row 2: %q", row2)
	}
}

func TestReadPunchLineASCIIGeometryAndCap(t *testing.T) {
	var out bytes.Buffer
	long := strings.Repeat("X", 90) + "\r"
	line, eof, err := readPunchLine(bufio.NewReader(strings.NewReader(long)), &out, 1, false, cardASCII)
	if err != nil || eof {
		t.Fatalf("unexpected eof=%v err=%v", eof, err)
	}
	if len(line) != cardWidth {
		t.Fatalf("len=%d, want %d", len(line), cardWidth)
	}
	raw := out.String()
	// ASCII redraw moves up 1 line (textRow=1), finish moves down 12 lines.
	if !strings.Contains(raw, "\x1b[1A\r") || !strings.HasSuffix(raw, "\x1b[12B\r\n") {
		t.Fatalf("bad ASCII cursor sequences")
	}
}

func TestReadPunchLineSeqCapAndLiveNumber(t *testing.T) {
	var out bytes.Buffer
	long := strings.Repeat("Y", 80) + "\r"
	line, eof, err := readPunchLine(bufio.NewReader(strings.NewReader(long)), &out, 3, true, cardASCII)
	if err != nil || eof {
		t.Fatalf("unexpected eof=%v err=%v", eof, err)
	}
	if len(line) != cardDataWidth {
		t.Fatalf("len=%d, want %d (72 with -seq)", len(line), cardDataWidth)
	}
	if !strings.Contains(stripANSI(out.String()), "00000030") {
		t.Fatalf("missing live sequence number 00000030")
	}
}

func TestReadPunchLineDotEOFInterruptAndEscapes(t *testing.T) {
	// '.' + Enter clears the temporary card.
	var out bytes.Buffer
	line, eof, err := readPunchLine(bufio.NewReader(strings.NewReader(".\r")), &out, 1, false, cardASCII)
	if err != nil || eof || line != "." {
		t.Fatalf("dot: got (%q, %v, %v)", line, eof, err)
	}
	if !strings.HasSuffix(out.String(), "\x1b[1A\r\x1b[J") {
		t.Fatalf("dot should clear temporary ASCII card, got tail=%q", out.String()[len(out.String())-16:])
	}

	// Ctrl-D on empty buffer signals EOF and clears card.
	out.Reset()
	line, eof, err = readPunchLine(bufio.NewReader(strings.NewReader("\x04")), &out, 1, false, cardGraphic)
	if err != nil || !eof || line != "" {
		t.Fatalf("ctrl-d: got (%q, %v, %v)", line, eof, err)
	}
	if !strings.HasSuffix(out.String(), "\x1b[3A\r\x1b[J") {
		t.Fatalf("ctrl-d should clear graphic card")
	}

	// Ctrl-C returns errPunchInterrupt and clears card.
	out.Reset()
	_, _, err = readPunchLine(bufio.NewReader(strings.NewReader("AB\x03")), &out, 1, false, cardASCII)
	if !errors.Is(err, errPunchInterrupt) {
		t.Fatalf("ctrl-c: err=%v, want errPunchInterrupt", err)
	}

	// Arrow-key CSI and SS3 sequences are ignored.
	out.Reset()
	line, eof, err = readPunchLine(bufio.NewReader(strings.NewReader("A\x1b[A\x1b[1;5D\x1bOBB\r")), &out, 1, false, cardASCII)
	if err != nil || eof || line != "AB" {
		t.Fatalf("escapes: got (%q, %v, %v), want \"AB\"", line, eof, err)
	}
}

func TestNextInputLineNumber(t *testing.T) {
	e := NewEditor()
	e.lines = []string{"one", "two", "three"}
	if _, _, err := e.Exec("2a"); err != nil {
		t.Fatal(err)
	}
	if got := e.nextInputLineNumber(); got != 3 {
		t.Fatalf("before line 1: got %d, want 3", got)
	}
	e.pendingInput = append(e.pendingInput, "x")
	if got := e.pendingLineNumber(); got != 3 {
		t.Fatalf("pending line 1: got %d, want 3", got)
	}
	if got := e.nextInputLineNumber(); got != 4 {
		t.Fatalf("before line 2: got %d, want 4", got)
	}
}

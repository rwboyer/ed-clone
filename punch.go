package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
)

// errPunchInterrupt is returned when the user presses Ctrl-C during live keypunch input.
var errPunchInterrupt = errors.New("input interrupted")

func punchGeometry(style cardStyle) (totalLines, textRow int) {
	if style == cardGraphic {
		// ╭, ruler, ├, text row, 12 punch rows, ╰
		return 5 + len(cardRowLabels), 3
	}
	// ruler, text row, 12 punch rows
	return 2 + len(cardRowLabels), 1
}

// writePunchCard renders the card for buf and leaves the cursor on the text
// row immediately after the last entered character.
func writePunchCard(out io.Writer, buf []rune, lineNum int, seq bool, style cardStyle, redraw bool) error {
	totalLines, textRow := punchGeometry(style)
	bottomRow := totalLines - 1
	lines := strings.Split(renderCard(string(buf), lineNum, false, seq, style), "\n")

	var b strings.Builder
	if redraw {
		fmt.Fprintf(&b, "\x1b[%dA\r", textRow)
	}
	for i, l := range lines {
		b.WriteString(l)
		b.WriteString("\x1b[K")
		if i < len(lines)-1 {
			b.WriteString("\r\n")
		}
	}
	col := 5 + len(buf) // 4-column gutter ("    " or "│  │") + 1-based cursor index
	fmt.Fprintf(&b, "\x1b[%dA\x1b[%dG", bottomRow-textRow, col)
	_, err := io.WriteString(out, b.String())
	return err
}

func finishPunchCard(out io.Writer, style cardStyle) error {
	totalLines, textRow := punchGeometry(style)
	_, err := fmt.Fprintf(out, "\x1b[%dB\r\n", totalLines-1-textRow)
	return err
}

func clearPunchCard(out io.Writer, style cardStyle) error {
	_, textRow := punchGeometry(style)
	_, err := fmt.Fprintf(out, "\x1b[%dA\r\x1b[J", textRow)
	return err
}

// consumeEscape discards ANSI CSI (ESC [ ...) and SS3 (ESC O .) sequences
// such as arrow keys so they do not punch stray characters onto the card.
func consumeEscape(r *bufio.Reader) error {
	next, err := r.ReadByte()
	if err != nil {
		return err
	}
	switch next {
	case '[':
		for {
			b, err := r.ReadByte()
			if err != nil {
				return err
			}
			if b >= 0x40 && b <= 0x7e {
				return nil
			}
		}
	case 'O':
		_, err := r.ReadByte()
		return err
	default:
		return nil
	}
}

func readRuneFromReader(r *bufio.Reader) (rune, error) {
	b, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	if b < utf8.RuneSelf {
		return rune(b), nil
	}
	if err := r.UnreadByte(); err != nil {
		return 0, err
	}
	rn, _, err := r.ReadRune()
	return rn, err
}

// readPunchLine interactively reads one line from r, updating the rendered
// punched card on out after every keystroke. Typing stops at 80 columns
// (72 when seq is true); backspace removes and unpunches the previous column.
func readPunchLine(r *bufio.Reader, out io.Writer, lineNum int, seq bool, style cardStyle) (string, bool, error) {
	maxCols := cardWidth
	if seq {
		maxCols = cardDataWidth
	}
	var buf []rune
	if err := writePunchCard(out, buf, lineNum, seq, style, false); err != nil {
		return "", false, err
	}

	for {
		ch, err := readRuneFromReader(r)
		if err != nil {
			if errors.Is(err, io.EOF) {
				if len(buf) == 0 {
					_ = clearPunchCard(out, style)
					return "", true, nil
				}
				_ = finishPunchCard(out, style)
				return string(buf), false, nil
			}
			return "", false, err
		}

		switch {
		case ch == 0x03: // Ctrl-C
			_ = clearPunchCard(out, style)
			return "", false, errPunchInterrupt
		case ch == 0x04: // Ctrl-D
			if len(buf) == 0 {
				_ = clearPunchCard(out, style)
				return "", true, nil
			}
		case ch == '\r' || ch == '\n':
			if ch == '\r' && r.Buffered() > 0 {
				if b, err := r.Peek(1); err == nil && b[0] == '\n' {
					_, _ = r.ReadByte()
				}
			}
			line := string(buf)
			if line == "." {
				if err := clearPunchCard(out, style); err != nil {
					return "", false, err
				}
				return ".", false, nil
			}
			if err := finishPunchCard(out, style); err != nil {
				return "", false, err
			}
			return line, false, nil
		case ch == 0x7f || ch == 0x08: // Backspace / DEL
			if len(buf) > 0 {
				buf = buf[:len(buf)-1]
				if err := writePunchCard(out, buf, lineNum, seq, style, true); err != nil {
					return "", false, err
				}
			}
		case ch == 0x1b: // Escape sequence (e.g. arrow keys)
			if err := consumeEscape(r); err != nil && !errors.Is(err, io.EOF) {
				return "", false, err
			}
		case unicode.IsPrint(ch):
			if len(buf) < maxCols {
				buf = append(buf, ch)
				if err := writePunchCard(out, buf, lineNum, seq, style, true); err != nil {
					return "", false, err
				}
			}
		}
	}
}

// readPunchLineTTY switches stdin into raw mode for the duration of a single
// live-punched line, writing directly to out without teletype throttling.
func readPunchLineTTY(r *bufio.Reader, out io.Writer, lineNum int, seq bool, style cardStyle) (string, bool, error) {
	fd := os.Stdin.Fd()
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = term.Restore(fd, oldState) }()
	return readPunchLine(r, out, lineNum, seq, style)
}

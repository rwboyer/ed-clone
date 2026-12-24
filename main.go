package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
)

type teletypeWriter struct {
	w     io.Writer
	delay time.Duration // per visible rune; ANSI escapes are written instantly
}

func (t *teletypeWriter) Write(p []byte) (int, error) {
	if t.delay <= 0 {
		return t.w.Write(p)
	}
	written := 0
	for i := 0; i < len(p); {
		// Lip Gloss ANSI CSI sequence: ESC '[' params/intermediates final(0x40-0x7e)
		if p[i] == 0x1b && i+1 < len(p) && p[i+1] == '[' {
			j := i + 2
			for j < len(p) && (p[j] < 0x40 || p[j] > 0x7e) {
				j++
			}
			if j < len(p) {
				j++
			}
			n, err := t.w.Write(p[i:j])
			written += n
			if err != nil {
				return written, err
			}
			i = j
			continue
		}
		_, size := utf8.DecodeRune(p[i:])
		time.Sleep(t.delay)
		n, err := t.w.Write(p[i : i+size])
		written += n
		if err != nil {
			return written, err
		}
		i += size
	}
	return written, nil
}

// cardStyleFlag lets -card and -punch work bare (ASCII) or with =graphic.
// The flags are off unless supplied.
type cardStyleFlag struct {
	name  string
	style cardStyle
}

func (f *cardStyleFlag) String() string {
	return f.style.String()
}

func (f *cardStyleFlag) Set(s string) error {
	switch s {
	case "", "true", "ascii":
		f.style = cardASCII
	case "graphic":
		f.style = cardGraphic
	default:
		return fmt.Errorf("invalid -%s value %q (want ascii or graphic)", f.name, s)
	}
	return nil
}

func (f *cardStyleFlag) IsBoolFlag() bool { return true }

func main() {
	baud := flag.Int("baud", 0, "simulate teletype output speed in baud (8N1); 300 = 30 chars/sec, 0 = instant")
	teletype := flag.Bool("teletype", false, "shorthand for -baud 300")
	cardFlag := &cardStyleFlag{name: "card"}
	punchFlag := &cardStyleFlag{name: "punch"}
	flag.Var(cardFlag, "card", "card display for printed lines: -card (ascii grid) or -card=graphic (UTF-8 slot grid)")
	flag.Var(punchFlag, "punch", "punch mode for entered lines: -punch (ascii grid) or -punch=graphic; live keypunch per keystroke on a TTY")
	seq := flag.Bool("seq", false, "put IBM 360 sequence numbers in card columns 73-80 (line x 10)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [options] [file]\n", os.Args[0])
		flag.PrintDefaults()
		fmt.Fprintln(flag.CommandLine.Output(), "\nCard display can also be toggled inside the editor with the 'card' command.")
		fmt.Fprintf(flag.CommandLine.Output(), "Example: %s -card -punch=graphic -seq\n", os.Args[0])
	}
	flag.Parse()
	if *teletype && *baud == 0 {
		*baud = 300
	}

	// Plain os.Stdout unless throttling is requested.
	var out io.Writer = os.Stdout
	if *baud > 0 {
		delay := time.Duration(float64(time.Second) * 10 / float64(*baud))
		out = &teletypeWriter{w: os.Stdout, delay: delay}
	}

	ed := NewEditor()
	ed.card = cardFlag.style != cardOff
	ed.cardStyle = cardFlag.style
	ed.cardSeq = *seq
	ed.punchStyle = punchFlag.style
	if flag.NArg() > 0 {
		name := flag.Arg(0)
		if err := ed.Load(name); err != nil {
			// ed prints ? on missing file but starts with name set; mimic gently
			fmt.Fprintln(os.Stderr, styleErr.Render("? "+err.Error()))
			ed.filename = name
		} else {
			fmt.Fprintln(out, styleInfo.Render(fmt.Sprintf("%dL read from %s", len(ed.lines), ed.filename)))
		}
	}

	reader := bufio.NewReader(os.Stdin)
	isTTY := term.IsTerminal(os.Stdin.Fd())

	for {
		if ed.mode == modeInput && ed.punchStyle != cardOff && isTTY {
			line, eof, err := readPunchLineTTY(reader, os.Stdout, ed.nextInputLineNumber(), ed.cardSeq, ed.punchStyle)
			if errors.Is(err, errPunchInterrupt) {
				ed.pendingInput = nil
				ed.mode = modeCommand
				continue
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, styleErr.Render("? "+err.Error()))
				os.Exit(1)
			}
			if eof {
				ed.endInput()
				continue
			}
			if line == "." {
				ed.endInput()
				continue
			}
			ed.pendingInput = append(ed.pendingInput, line)
			continue
		}

		prompt := styleCmdPrompt.Render(": ")
		if ed.mode == modeInput {
			prompt = styleInputPrompt.Render("> ")
		}
		fmt.Fprint(out, prompt)

		line, eof, err := readLine(reader)
		if err != nil {
			fmt.Fprintln(os.Stderr, styleErr.Render("? "+err.Error()))
			os.Exit(1)
		}
		if eof {
			// EOF: in input mode, treat as end of input; in command mode, quit like q
			if ed.mode == modeInput {
				ed.endInput()
				continue
			}
			fmt.Fprintln(out)
			break
		}

		if ed.mode == modeInput {
			if line == "." {
				ed.endInput()
				continue
			}
			if msg := ed.inputLine(line); msg != "" {
				fmt.Fprintln(out, msg)
			}
			continue
		}

		quit, msg, err := ed.Exec(line)
		if err != nil {
			fmt.Fprintln(out, styleErr.Render("? "+err.Error()))
			if ed.lastErr != "" {
				fmt.Fprintln(out, styleHint.Render("  "+ed.lastErr))
			}
			continue
		}
		if msg != "" {
			fmt.Fprintln(out, msg)
		}
		if quit {
			return
		}
	}
}

func readLine(r *bufio.Reader) (string, bool, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) {
			if line == "" {
				return "", true, nil
			}
			return strings.TrimRight(line, "\r\n"), false, nil
		}
		return "", false, err
	}
	return strings.TrimRight(line, "\r\n"), false, nil
}

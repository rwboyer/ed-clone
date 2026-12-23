package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	ed := NewEditor()
	if len(os.Args) > 1 {
		name := os.Args[1]
		if err := ed.Load(name); err != nil {
			// ed prints ? on missing file but starts with name set; mimic gently
			fmt.Fprintln(os.Stderr, styleErr.Render("? "+err.Error()))
			ed.filename = name
		} else {
			fmt.Fprintln(os.Stdout, styleInfo.Render(fmt.Sprintf("%dL read from %s", len(ed.lines), ed.filename)))
		}
	}

	scanner := bufio.NewScanner(os.Stdin)
	// allow reasonably long lines
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for {
		prompt := styleCmdPrompt.Render(": ")
		if ed.mode == modeInput {
			prompt = styleInputPrompt.Render("> ")
		}
		fmt.Fprint(os.Stdout, prompt)

		if !scanner.Scan() {
			// EOF: in input mode, treat as end of input; in command mode, quit like q
			if ed.mode == modeInput {
				ed.endInput()
				continue
			}
			fmt.Fprintln(os.Stdout)
			break
		}
		line := scanner.Text()

		if ed.mode == modeInput {
			if line == "." {
				ed.endInput()
				continue
			}
			ed.inputLine(line)
			continue
		}

		quit, msg, err := ed.Exec(line)
		if err != nil {
			fmt.Fprintln(os.Stdout, styleErr.Render("? "+err.Error()))
			if ed.lastErr != "" {
				fmt.Fprintln(os.Stdout, styleHint.Render("  "+ed.lastErr))
			}
			continue
		}
		if msg != "" {
			fmt.Fprintln(os.Stdout, msg)
		}
		if quit {
			return
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, styleErr.Render("? "+err.Error()))
		os.Exit(1)
	}
}

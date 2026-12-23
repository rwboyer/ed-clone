package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(ed *Editor, lines ...string) (string, error) {
	var out []string
	for _, l := range lines {
		quit, msg, err := ed.Exec(l)
		if err != nil {
			return strings.Join(out, "\n"), err
		}
		if msg != "" {
			// strip style by keeping it as-is for content checks where possible
			out = append(out, msg)
		}
		if quit {
			break
		}
	}
	return strings.Join(out, "\n"), nil
}

func TestAppendPrintAndNumber(t *testing.T) {
	ed := NewEditor()
	// simulate append
	_, _, err := ed.Exec("a")
	if err != nil {
		t.Fatal(err)
	}
	if ed.mode != modeInput {
		t.Fatalf("expected input mode")
	}
	ed.inputLine("hello")
	ed.inputLine("world")
	ed.endInput()

	if len(ed.lines) != 2 || ed.dot != 2 {
		t.Fatalf("got lines=%v dot=%d", ed.lines, ed.dot)
	}

	quit, msg, err := ed.Exec("1,2p")
	if err != nil || quit {
		t.Fatal(err)
	}
	if msg != "hello\nworld" {
		t.Fatalf("got %q", msg)
	}

	_, msg, err = ed.Exec("n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "2") || !strings.Contains(msg, "world") {
		t.Fatalf("unexpected n output: %q", msg)
	}
}

func TestDeleteAndInsert(t *testing.T) {
	ed := NewEditor()
	ed.lines = []string{"a", "b", "c"}
	ed.dot = 3

	if _, _, err := ed.Exec("2d"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(ed.lines, ",") != "a,c" {
		t.Fatalf("got %v", ed.lines)
	}
	if ed.dot != 2 {
		t.Fatalf("dot=%d", ed.dot)
	}

	// insert before line 1
	_, _, err := ed.Exec("1i")
	if err != nil {
		t.Fatal(err)
	}
	ed.inputLine("X")
	ed.endInput()
	if strings.Join(ed.lines, ",") != "X,a,c" {
		t.Fatalf("got %v", ed.lines)
	}
}

func TestSubstitute(t *testing.T) {
	ed := NewEditor()
	ed.lines = []string{"foo bar foo", "baz foo"}
	ed.dot = 1

	_, msg, err := ed.Exec("1s/foo/qux/g")
	if err != nil {
		t.Fatal(err)
	}
	if msg != "qux bar qux" {
		t.Fatalf("msg=%q", msg)
	}
	if ed.lines[0] != "qux bar qux" {
		t.Fatalf("line=%q", ed.lines[0])
	}

	// no match
	_, _, err = ed.Exec("2s/nomatch/x/")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestWriteReadAndQuitGuard(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "out.txt")

	ed := NewEditor()
	ed.lines = []string{"one", "two"}
	ed.dot = 2
	ed.dirty = true
	ed.filename = name

	// quit should warn
	_, _, err := ed.Exec("q")
	if err == nil {
		t.Fatalf("expected warning")
	}
	// second quit should succeed
	quit, _, err := ed.Exec("q")
	if err != nil || !quit {
		t.Fatalf("expected quit, err=%v quit=%v", err, quit)
	}

	// write
	ed2 := NewEditor()
	ed2.lines = []string{"one", "two"}
	ed2.dot = 2
	ed2.dirty = true
	_, msg, err := ed2.Exec("w " + name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "2L") {
		t.Fatalf("msg=%q", msg)
	}
	if ed2.dirty {
		t.Fatalf("expected clean after write")
	}

	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "one\ntwo\n" {
		t.Fatalf("file=%q", string(b))
	}

	// load
	ed3 := NewEditor()
	_, msg, err = ed3.Exec("e " + name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "2L") || len(ed3.lines) != 2 {
		t.Fatalf("msg=%q lines=%v", msg, ed3.lines)
	}
}

func TestRangeAndDefaults(t *testing.T) {
	ed := NewEditor()
	ed.lines = []string{"a", "b", "c", "d"}
	ed.dot = 2

	_, msg, err := ed.Exec(",p")
	if err != nil {
		t.Fatal(err)
	}
	if msg != "a\nb\nc\nd" {
		t.Fatalf("msg=%q", msg)
	}

	_, msg, err = ed.Exec("3")
	if err != nil {
		t.Fatal(err)
	}
	if msg != "c" || ed.dot != 3 {
		t.Fatalf("msg=%q dot=%d", msg, ed.dot)
	}
}

package main

import (
	"strings"
	"testing"
)

func searchEditor() *Editor {
	e := NewEditor()
	e.lines = []string{"alpha", "beta/1", "gamma", "beta/2", "delta"}
	e.dot = 1
	return e
}

func TestSearchForwardAndWrap(t *testing.T) {
	e := searchEditor()
	_, msg, err := e.Exec("/beta/")
	if err != nil || msg != "beta/1" || e.dot != 2 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
	_, msg, err = e.Exec("/beta/")
	if err != nil || msg != "beta/2" || e.dot != 4 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
	// wraps around from line 4 to line 2
	_, msg, err = e.Exec("/beta/")
	if err != nil || msg != "beta/1" || e.dot != 2 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
	// no match leaves dot unchanged
	_, _, err = e.Exec("/zzz/")
	if err == nil || e.dot != 2 {
		t.Fatalf("err=%v dot=%d", err, e.dot)
	}
}

func TestSearchBackwardAndRepeat(t *testing.T) {
	e := searchEditor()
	e.dot = 5
	_, msg, err := e.Exec("?beta?")
	if err != nil || msg != "beta/2" || e.dot != 4 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
	// ?? repeats backward
	_, msg, err = e.Exec("??")
	if err != nil || msg != "beta/1" || e.dot != 2 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
	// wrapping backward from line 2 finds line 4
	_, msg, err = e.Exec("?beta?")
	if err != nil || msg != "beta/2" || e.dot != 4 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
	// // repeats forward
	_, msg, err = e.Exec("//")
	if err != nil || msg != "beta/1" || e.dot != 2 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
}

func TestSearchEscapedDelimiterAndAddress(t *testing.T) {
	e := searchEditor()
	_, msg, err := e.Exec(`/\/1/`)
	if err != nil || msg != "beta/1" || e.dot != 2 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
	e.dot = 1
	_, msg, err = e.Exec("3/gamma/")
	if err != nil || msg != "gamma" || e.dot != 3 {
		t.Fatalf("msg=%q dot=%d err=%v", msg, e.dot, err)
	}
}

func TestSearchPatternReuseAndErrors(t *testing.T) {
	e := searchEditor()
	// no previous pattern
	if _, _, err := e.Exec("//"); err == nil {
		t.Fatal("expected error for empty pattern history")
	}
	if _, _, err := e.Exec("/[bad/"); err == nil {
		t.Fatal("expected invalid pattern error")
	}
	if e.lastHint == "" {
		t.Fatal("expected lastHint for invalid pattern")
	}
	_, msg, err := e.Exec("?")
	if err != nil || !strings.Contains(msg, "error parsing regexp") {
		t.Fatalf("? msg=%q err=%v", msg, err)
	}

	// search sets pattern reused by s//new/
	if _, _, err := e.Exec("/alpha/"); err != nil {
		t.Fatal(err)
	}
	if _, msg, err := e.Exec("s//FIRST/"); err != nil || msg != "FIRST" {
		t.Fatalf("s// msg=%q err=%v", msg, err)
	}
	if e.lines[0] != "FIRST" {
		t.Fatalf("line=%q", e.lines[0])
	}
}

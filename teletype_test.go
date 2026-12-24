package main

import (
	"bytes"
	"testing"
	"time"
)

func TestTeletypeWriterZeroDelayPassesThrough(t *testing.T) {
	var buf bytes.Buffer
	w := &teletypeWriter{w: &buf, delay: 0}
	s := styleCmdPrompt.Render(": ")
	n, err := w.Write([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	if n != len(s) || buf.String() != s {
		t.Fatalf("n=%d got=%q want=%q", n, buf.String(), s)
	}
}

func TestTeletypeWriterPreservesANSIAndText(t *testing.T) {
	var buf bytes.Buffer
	w := &teletypeWriter{w: &buf, delay: time.Microsecond}
	s := styleInputPrompt.Render("> hello") + "\n" + styleErr.Render("? bad")
	n, err := w.Write([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	if n != len(s) || buf.String() != s {
		t.Fatalf("n=%d got=%q want=%q", n, buf.String(), s)
	}
}

func TestBaudDelay(t *testing.T) {
	// 300 baud 8N1 = 30 chars/sec
	baud := 300
	delay := time.Duration(float64(time.Second) * 10 / float64(baud))
	if delay != time.Second/30 {
		t.Fatalf("delay=%v want=%v", delay, time.Second/30)
	}
}

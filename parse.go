package main

import (
	"fmt"
	"strconv"
	"strings"
)

// parseAddressRange parses an optional address or address range from the start of line.
// Returns the resolved range, the remaining command string, and any error.
// Supported: n, ., $, %, , (whole file), ; (current to end), ranges like 1,3 or 1,$ or .,+1 not supported (kept small).
func (e *Editor) parseAddressRange(line string) (addrRange, string, error) {
	s := strings.TrimLeft(line, " \t")
	if s == "" {
		return addrRange{start: e.dot, end: e.dot, explicit: false}, "", nil
	}

	// If it starts with a command letter that can also be ambiguous, handle carefully.
	// Commands we know: p n d a i c w q Q e h s =
	// '%' and ',' and ';' and digits and '.' and '$' are address starters.
	if !isAddrStart(s[0]) {
		return addrRange{start: e.dot, end: e.dot, explicit: false}, s, nil
	}

	// special case: "%" alone means whole file
	if s[0] == '%' {
		r := addrRange{start: 1, end: e.lineCount(), explicit: true}
		if e.lineCount() == 0 {
			r = addrRange{start: 0, end: 0, explicit: true}
		}
		return r, strings.TrimLeft(s[1:], " \t"), nil
	}

	// special case: "," alone means whole file
	if s[0] == ',' {
		// could be ",5" or "1," or ","
		// handle as range with default start=1 end=$
		left := addrRange{start: 1, end: 1, explicit: true}
		if e.lineCount() == 0 {
			left = addrRange{start: 0, end: 0, explicit: true}
		}
		// parse right side after comma
		rightStr := strings.TrimLeft(s[1:], " \t")
		if rightStr == "" || !isAddrStart(rightStr[0]) || rightStr[0] == ',' || rightStr[0] == '%' || rightStr[0] == ';' {
			// bare "," means whole file
			r := addrRange{start: 1, end: e.lineCount(), explicit: true}
			if e.lineCount() == 0 {
				r = addrRange{start: 0, end: 0, explicit: true}
			}
			return r, rightStr, nil
		}
		endAddr, rest, err := e.parseSingleAddr(rightStr)
		if err != nil {
			return addrRange{}, "", err
		}
		_ = left
		return addrRange{start: 1, end: endAddr, explicit: true}, rest, nil
	}

	// special case: ";" means current to end
	if s[0] == ';' {
		r := addrRange{start: e.dot, end: e.lineCount(), explicit: true}
		if e.lineCount() == 0 {
			r = addrRange{start: 0, end: 0, explicit: true}
		}
		return r, strings.TrimLeft(s[1:], " \t"), nil
	}

	start, rest, err := e.parseSingleAddr(s)
	if err != nil {
		return addrRange{}, "", err
	}
	rest = strings.TrimLeft(rest, " \t")
	if len(rest) > 0 && rest[0] == ',' {
		rest2 := strings.TrimLeft(rest[1:], " \t")
		if rest2 == "" || !isAddrAtomStart(rest2[0]) {
			// "n," means n,$
			return addrRange{start: start, end: e.lineCount(), explicit: true}, rest2, nil
		}
		end, rest3, err := e.parseSingleAddr(rest2)
		if err != nil {
			return addrRange{}, "", err
		}
		return addrRange{start: start, end: end, explicit: true}, rest3, nil
	}
	if len(rest) > 0 && rest[0] == ';' {
		rest2 := strings.TrimLeft(rest[1:], " \t")
		if rest2 == "" || !isAddrAtomStart(rest2[0]) {
			return addrRange{start: start, end: e.lineCount(), explicit: true}, rest2, nil
		}
		end, rest3, err := e.parseSingleAddr(rest2)
		if err != nil {
			return addrRange{}, "", err
		}
		return addrRange{start: start, end: end, explicit: true}, rest3, nil
	}

	return addrRange{start: start, end: start, explicit: true}, rest, nil
}

func (e *Editor) parseSingleAddr(s string) (int, string, error) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return 0, "", fmt.Errorf("invalid address")
	}
	switch s[0] {
	case '.':
		return e.dot, s[1:], nil
	case '$':
		return e.lineCount(), s[1:], nil
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		n, err := strconv.Atoi(s[:i])
		if err != nil {
			return 0, "", fmt.Errorf("invalid address")
		}
		return n, s[i:], nil
	default:
		return 0, s, fmt.Errorf("invalid address")
	}
}

func isAddrStart(b byte) bool {
	switch b {
	case '.', '$', ',', ';', '%', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return true
	default:
		return false
	}
}

func isAddrAtomStart(b byte) bool {
	switch b {
	case '.', '$', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return true
	default:
		return false
	}
}

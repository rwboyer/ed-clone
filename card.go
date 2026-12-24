package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type cardStyle int

const (
	cardOff cardStyle = iota
	cardASCII
	cardGraphic
)

const (
	cardWidth      = 80
	cardSeqWidth   = 8 // IBM 360 sequence number field, columns 73-80
	cardDataWidth  = cardWidth - cardSeqWidth
	cardGutter     = 2                                            // row-label gutter in graphical cards
	cardPad        = 1                                            // padding before the right border in graphical cards
	cardLineWidth  = 1 + cardGutter + 1 + cardWidth + cardPad + 1 // 86 display columns
	cardHoleGlyph  = "▪"                                          // discrete rectangular punch; █ merges adjacent punches
	cardEmptyGlyph = "▫"                                          // empty punch slot
)

func (s cardStyle) String() string {
	switch s {
	case cardASCII:
		return "ascii"
	case cardGraphic:
		return "graphic"
	default:
		return "off"
	}
}

var (
	styleCardHeader = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5F5F5")).Bold(true) // 3279 Neutral White
	styleHole       = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD700")).Bold(true) // 3279 Yellow punch
	styleCardRow    = lipgloss.NewStyle().Foreground(lipgloss.Color("#5F87AF"))            // 3279 dim Blue
	cardRowLabels   = []string{"12", "11", " 0", " 1", " 2", " 3", " 4", " 5", " 6", " 7", " 8", " 9"}
)

// cp037 maps printable ASCII 0x20..0x7e to IBM EBCDIC code page 037.
var cp037 = [95]byte{
	0x40, 0x5a, 0x7f, 0x7b, 0x5b, 0x6c, 0x50, 0x7d, //  !"#$%&'
	0x4d, 0x5d, 0x5c, 0x4e, 0x6b, 0x60, 0x4b, 0x61, // ()*+,-./
	0xf0, 0xf1, 0xf2, 0xf3, 0xf4, 0xf5, 0xf6, 0xf7, // 01234567
	0xf8, 0xf9, 0x7a, 0x5e, 0x4c, 0x7e, 0x6e, 0x6f, // 89:;<=>?
	0x7c, 0xc1, 0xc2, 0xc3, 0xc4, 0xc5, 0xc6, 0xc7, // @ABCDEFG
	0xc8, 0xc9, 0xd1, 0xd2, 0xd3, 0xd4, 0xd5, 0xd6, // HIJKLMNO
	0xd7, 0xd8, 0xd9, 0xe2, 0xe3, 0xe4, 0xe5, 0xe6, // PQRSTUVW
	0xe7, 0xe8, 0xe9, 0xba, 0xe0, 0xbb, 0xb0, 0x6d, // XYZ[\]^_
	0x79, 0x81, 0x82, 0x83, 0x84, 0x85, 0x86, 0x87, // `abcdefg
	0x88, 0x89, 0x91, 0x92, 0x93, 0x94, 0x95, 0x96, // hijklmno
	0x97, 0x98, 0x99, 0xa2, 0xa3, 0xa4, 0xa5, 0xa6, // pqrstuvw
	0xa7, 0xa8, 0xa9, 0xc0, 0x4f, 0xd0, 0xa1, // xyz{|}~
}

// asciiToCP037 translates printable ASCII to EBCDIC CP037; anything else becomes '?'.
func asciiToCP037(b byte) byte {
	if b < 0x20 || b > 0x7e {
		return 0x6f // '?'
	}
	return cp037[b-0x20]
}

// ebcdicPunches returns the 12-row Hollerith punch mask for an EBCDIC byte.
// Bit i corresponds to cardRowLabels[i]: 12, 11, 0, 1..9.
// Zone punches come from the high nibble (12/11/0 plus extended 8/9);
// digit punches come from the low nibble.
func ebcdicPunches(b byte) uint16 {
	switch b {
	case 0x40: // space
		return 0
	case 0x50: // &
		return 1 << 0 // row 12 only
	case 0x60: // -
		return 1 << 1 // row 11 only
	case 0x61: // /
		return (1 << 2) | (1 << 3) // rows 0 and 1
	}

	h, l := b>>4, b&0x0f
	var mask uint16
	switch h & 0x03 {
	case 0:
		mask |= 1 << 0 // row 12 zone
	case 1:
		mask |= 1 << 1 // row 11 zone
	case 2:
		mask |= 1 << 2 // row 0 zone
	}
	switch {
	case h&0x08 == 0 && h&0x04 != 0: // high nibble 4..7
		mask |= 1 << 10 // row 8
	case h&0x0c == 0: // high nibble 0..3
		mask |= 1 << 11 // row 9
	}

	digit := int(l)
	if digit >= 10 {
		digit &= 0x07
	}
	if digit == 0 {
		mask |= 1 << 2 // row 0
	} else {
		mask |= 1 << (2 + digit) // rows 1..9
	}
	return mask
}

// cardPunched reports whether card row (0..11, labels 12/11/0/1..9) is punched
// for character r under IBM 029 / EBCDIC Hollerith encoding.
func cardPunched(r rune, row int) bool {
	b := byte('?')
	if r >= 0x20 && r <= 0x7e {
		b = byte(r)
	}
	return ebcdicPunches(asciiToCP037(b))&(1<<uint(row)) != 0
}

// translateCardLine maps a line onto width card columns:
// non-printable/non-ASCII characters become '?' and long lines are truncated.
func translateCardLine(line string, width int) string {
	runes := []rune(line)
	if len(runes) > width {
		runes = runes[:width]
	}
	for i, r := range runes {
		if r < 32 || r > 126 {
			runes[i] = '?'
		}
	}
	return string(runes)
}

// cardSequence returns the 8-digit IBM 360 sequence number for a line,
// traditionally numbered in multiples of 10 in columns 73-80.
func cardSequence(n int) string {
	s := fmt.Sprintf("%08d", n*10)
	if len(s) > cardSeqWidth {
		s = s[len(s)-cardSeqWidth:]
	}
	return s
}

func cardRuler() string {
	var b strings.Builder
	for c := 1; c <= cardWidth; c++ {
		if c%10 == 0 {
			b.WriteString(strconv.Itoa(c / 10))
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func cardTicks() string {
	var b strings.Builder
	for c := 1; c <= cardWidth; c++ {
		if c%10 == 0 {
			b.WriteRune('┬')
		} else {
			b.WriteRune('─')
		}
	}
	return b.String()
}

// cardCells groups consecutive punched/unpunched cells to minimize ANSI sequences.
func cardCells(columns []rune, row int, holeGlyph, emptyGlyph string) string {
	var b strings.Builder
	var run []rune
	hole, empty := []rune(holeGlyph), []rune(emptyGlyph)
	prev := cardPunched(columns[0], row)
	flush := func(punched bool) {
		if len(run) == 0 {
			return
		}
		s := string(run)
		if punched {
			b.WriteString(styleHole.Render(s))
		} else {
			b.WriteString(styleCardRow.Render(s))
		}
		run = run[:0]
	}
	for _, r := range columns {
		punched := cardPunched(r, row)
		if punched != prev {
			flush(prev)
			prev = punched
		}
		if punched {
			run = append(run, hole...)
		} else {
			run = append(run, empty...)
		}
	}
	flush(prev)
	return b.String()
}

func renderASCIICard(numbered int, showNumber bool, columns []rune) string {
	var b strings.Builder
	if showNumber {
		b.WriteString(styleCardHeader.Render(fmt.Sprintf("line %d", numbered)) + "\n")
	}
	b.WriteString(styleCardRow.Render("    "+cardRuler()) + "\n")
	b.WriteString(styleCardHeader.Render("    "+strings.TrimRight(string(columns), " ")) + "\n")

	for row, label := range cardRowLabels {
		var cells strings.Builder
		cells.WriteString(styleCardRow.Render(label + "  "))
		for _, r := range columns {
			if cardPunched(r, row) {
				cells.WriteString(styleHole.Render("O"))
			} else {
				cells.WriteString(styleCardRow.Render("."))
			}
		}
		b.WriteString(cells.String())
		if row < len(cardRowLabels)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func renderGraphicCard(numbered int, showNumber bool, columns []rune) string {
	var b strings.Builder
	if showNumber {
		b.WriteString(styleCardHeader.Render(fmt.Sprintf("line %d", numbered)) + "\n")
	}
	dim := styleCardRow.Render
	pad := strings.Repeat(" ", cardPad)
	rule := strings.Repeat("─", cardLineWidth-2)
	b.WriteString(dim("╭"+rule+"╮") + "\n")
	b.WriteString(dim("│  │"+cardRuler()+pad+"│") + "\n")
	b.WriteString(dim("│  ├"+cardTicks()+pad+"│") + "\n")
	b.WriteString(dim("│  │") + styleCardHeader.Render(string(columns)+pad) + dim("│") + "\n")

	for row, label := range cardRowLabels {
		b.WriteString(dim("│" + label + "│"))
		b.WriteString(cardCells(columns, row, cardHoleGlyph, cardEmptyGlyph))
		b.WriteString(dim(pad + "│"))
		if row < len(cardRowLabels)-1 {
			b.WriteByte('\n')
		}
	}
	b.WriteByte('\n')
	b.WriteString(dim("╰" + rule + "╯"))
	return b.String()
}

// renderCard draws the translated line (and optional sequence number) on top
// and the 12 punch rows below it, in either ASCII or UTF-8 graphical style.
func renderCard(line string, numbered int, showNumber, seq bool, style cardStyle) string {
	dataWidth := cardWidth
	if seq {
		dataWidth = cardDataWidth
	}
	text := []rune(translateCardLine(line, dataWidth))

	columns := make([]rune, cardWidth)
	for i := range columns {
		columns[i] = ' '
	}
	copy(columns, text)
	if seq {
		copy(columns[cardDataWidth:], []rune(cardSequence(numbered)))
	}
	if style == cardGraphic {
		return renderGraphicCard(numbered, showNumber, columns)
	}
	return renderASCIICard(numbered, showNumber, columns)
}

// cardHelp explains the 80-column layout and EBCDIC/Hollerith row encoding.
func cardHelp(cardOn bool, cardS, punchS cardStyle, seq bool) string {
	state := "off"
	if cardOn {
		state = "on"
	}
	var b strings.Builder
	b.WriteString("\n" + styleHelpTitle.Render("IBM 80-column punched card display (EBCDIC / Hollerith)") + "\n")
	status := "Card display is " + state + " (-card=" + cardS.String() + "); type 'card' to toggle."
	status += " Punch mode: -punch=" + punchS.String() + "."
	if seq {
		status += " Sequence numbers on (columns 73-80)."
	}
	b.WriteString(styleHint.Render(status) + "\n")
	dataCols := 80
	if seq {
		dataCols = cardDataWidth
	}
	rows := []struct{ label, desc string }{
		{"-card", "-card (ascii) or -card=graphic: card display for printed lines; toggle with 'card'"},
		{"-punch", "-punch (ascii) or -punch=graphic: live keypunch card per keystroke on a TTY (per-line when piped) in a/i/c"},
		{"Layout", "80 columns numbered by tens; translated ASCII line on top, 12 punch rows below"},
		{"ascii", "O = punched (yellow), . = unpunched (dim blue); blank column has no punches"},
		{"graphic", cardHoleGlyph + " = punched (yellow), " + cardEmptyGlyph + " = unpunched (dim blue); UTF-8 rounded box with 10-column ticks"},
		{"Limits", fmt.Sprintf("non-printable/non-ASCII -> '?'; lines over %d columns truncated; 'n' adds line number", dataCols)},
		{"Sequence", "with -seq: columns 73-80 hold an 8-digit IBM 360 sequence number (line x 10); data limited to 72 columns"},
		{"Encoding", "ASCII -> EBCDIC (CP037), then punched with standard IBM Hollerith card code"},
		{"Zones", "rows 12, 11, 0 are zone punches; 8 and 9 are extra EBCDIC zone punches"},
		{"Digits", "rows 0-9 are digit punches; '0'-'9' punch their own row"},
		{"Letters", "A-I = 12 + 1..9, J-R = 11 + 1..9, S-Z = 0 + 2..9 (lowercase shares punches)"},
		{"Punct.", "zone + 8 + digit 2..7 (e.g. '.' = 12-3-8, '!' = 11-2-8, ':' = 8-2)"},
		{"Specials", "'&' = 12, '-' = 11, '/' = 0-1, space = blank"},
		{"example", "'A' (EBCDIC 0xC1) punches rows 12 and 1"},
	}
	for _, r := range rows {
		b.WriteString("  " + styleHelpCmd.Render(fmt.Sprintf("%-10s", r.label)) + r.desc + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

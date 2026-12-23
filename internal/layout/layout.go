// SPDX-License-Identifier: GPL-3.0-or-later

// Package layout turns the current time into blocks of monospace text.
package layout

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Span is a run of text; a highlighted span is drawn with colors inverted.
// Divider spans are blank gaps the block's vertical divider runs through:
// the renderer draws one short line centered in them, not text.
type Span struct {
	Text      string
	Highlight bool
	Divider   bool
}

type Line []Span

// Block is a group of left-aligned lines, centered as a whole.
type Block []Line

func Plain(s string) Line { return Line{{Text: s}} }

// Separated puts a separator line between consecutive sections.
func Separated(sections []Block) []Block {
	blocks := make([]Block, 0, 2*len(sections))
	for i, s := range sections {
		if i > 0 {
			blocks = append(blocks, Block{Plain("---------")})
		}
		blocks = append(blocks, s)
	}
	return blocks
}

func (l Line) Width() int {
	n := 0
	for _, s := range l {
		n += utf8.RuneCountInString(s.Text)
	}
	return n
}

func (l Line) String() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

func DateLine(now time.Time) Line {
	return Plain(now.Format("Mon 2006-01-02 15:04:05"))
}

type Zone struct {
	Location *time.Location
	Label    string
}

// ZoneLine renders "MM-DD HH:MM:SS TZ" per zone; an empty label falls back
// to the zone's own abbreviation.
func ZoneLine(now time.Time, zones []Zone) Line {
	parts := make([]string, 0, len(zones))
	for _, z := range zones {
		t := now.In(z.Location)
		label := z.Label
		if label == "" {
			label = t.Format("MST")
		}
		parts = append(parts, t.Format("01-02 15:04:05 ")+label)
	}
	return Plain(strings.Join(parts, "   "))
}

const (
	monthWidth = 20
	monthGap   = "      "
)

// Calendar lays out the month of today and the following month side by
// side, in the style of cal(1), with today highlighted and a divider gap
// between the months.
func Calendar(today time.Time, firstWeekday time.Weekday) Block {
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	current := month(first, firstWeekday, today.Day())
	next := month(first.AddDate(0, 1, 0), firstWeekday, 0)

	rows := max(len(current), len(next))
	block := make(Block, 0, rows)
	for i := range rows {
		line := append(Line{}, rowOrBlank(current, i)...)
		line = append(line, Span{Text: monthGap, Divider: true})
		line = append(line, rowOrBlank(next, i)...)
		block = append(block, merge(line))
	}
	return block
}

func rowOrBlank(m []Line, i int) Line {
	if i < len(m) {
		return m[i]
	}
	return Plain(strings.Repeat(" ", monthWidth))
}

// month returns the title, weekday header, and week rows of the month that
// starts at first, each exactly monthWidth wide. highlight is a day of the
// month to mark, or 0 for none.
func month(first time.Time, firstWeekday time.Weekday, highlight int) []Line {
	title := fmt.Sprintf("%s %d", first.Month(), first.Year())
	lines := []Line{Plain(center(title, monthWidth)), Plain(weekdayHeader(firstWeekday))}

	days := first.AddDate(0, 1, -1).Day()
	offset := (int(first.Weekday()) - int(firstWeekday) + 7) % 7
	var week Line
	for cell := 0; cell < offset+days; cell++ {
		if cell%7 != 0 {
			week = append(week, Span{Text: " "})
		}
		day := cell - offset + 1
		if day < 1 {
			week = append(week, Span{Text: "  "})
		} else {
			week = append(week, Span{Text: fmt.Sprintf("%2d", day), Highlight: day == highlight})
		}
		if cell%7 == 6 {
			lines = append(lines, merge(week))
			week = nil
		}
	}
	if week != nil {
		week = append(week, Span{Text: strings.Repeat(" ", monthWidth-week.Width())})
		lines = append(lines, merge(week))
	}
	return lines
}

func weekdayHeader(firstWeekday time.Weekday) string {
	names := make([]string, 7)
	for i := range names {
		names[i] = time.Weekday((int(firstWeekday) + i) % 7).String()[:2]
	}
	return strings.Join(names, " ")
}

func center(s string, width int) string {
	pad := width - utf8.RuneCountInString(s)
	if pad <= 0 {
		return s
	}
	left := (pad + 1) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", pad-left)
}

func merge(l Line) Line {
	var out Line
	for _, s := range l {
		if n := len(out); n > 0 && out[n-1].Highlight == s.Highlight && out[n-1].Divider == s.Divider {
			out[n-1].Text += s.Text
			continue
		}
		out = append(out, s)
	}
	return out
}

// Wrap expands tabs, drops other control characters and breaks lines longer than width at spaces, keeping
// the original line structure.
func Wrap(text string, width int) Block {
	var block Block
	for _, raw := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		line := strings.TrimRight(expandTabs(raw), " ")
		for utf8.RuneCountInString(line) > width {
			runes := []rune(line)
			indent := len(line) - len(strings.TrimLeft(line, " "))
			cut := strings.LastIndex(string(runes[:width+1]), " ")
			if cut <= indent {
				cut = len(string(runes[:width]))
			}
			block = append(block, Plain(strings.TrimRight(line[:cut], " ")))
			line = strings.TrimLeft(line[cut:], " ")
		}
		block = append(block, Plain(line))
	}
	return block
}

func expandTabs(s string) string {
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := 8 - col%8
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

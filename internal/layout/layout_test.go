// SPDX-License-Identifier: GPL-3.0-or-later

package layout

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestCalendarMatchesCal(t *testing.T) {
	today := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	want := []string{
		"    December 2026             January 2027    ",
		"Su Mo Tu We Th Fr Sa      Su Mo Tu We Th Fr Sa",
		"       1  2  3  4  5                      1  2",
		" 6  7  8  9 10 11 12       3  4  5  6  7  8  9",
		"13 14 15 16 17 18 19      10 11 12 13 14 15 16",
		"20 21 22 23 24 25 26      17 18 19 20 21 22 23",
		"27 28 29 30 31            24 25 26 27 28 29 30",
		"                          31                  ",
	}
	got := Calendar(today, time.Sunday)
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
	for i, line := range got {
		if line.String() != want[i] {
			t.Errorf("line %d:\n got %q\nwant %q", i, line.String(), want[i])
		}
	}
}

func TestCalendarHighlightsOnlyToday(t *testing.T) {
	today := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	var highlighted []string
	for _, line := range Calendar(today, time.Sunday) {
		for _, s := range line {
			if s.Highlight {
				highlighted = append(highlighted, s.Text)
			}
		}
	}
	if len(highlighted) != 1 || highlighted[0] != " 1" {
		t.Fatalf("highlighted %q, want only December's \" 1\"", highlighted)
	}
}

func TestCalendarMondayStart(t *testing.T) {
	got := Calendar(time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), time.Monday)
	if h := got[1].String(); !strings.HasPrefix(h, "Mo Tu We Th Fr Sa Su") {
		t.Errorf("header %q", h)
	}
	if w := got[2].String(); !strings.HasPrefix(w, "    1  2  3  4  5  6") {
		t.Errorf("first week %q", w)
	}
}

func TestZoneLine(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	bkk, _ := time.LoadLocation("Asia/Bangkok")
	now := time.Date(2026, 12, 23, 5, 50, 31, 0, time.UTC)
	got := ZoneLine(now, []Zone{{Location: bkk, Label: "ICT"}, {Location: ny}}).String()
	want := "12-23 12:50:31 ICT   12-23 00:50:31 EST"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWrapDropsControlCharacters(t *testing.T) {
	if got := Wrap("alert\a\a!\r", 80)[0].String(); got != "alert!" {
		t.Errorf("got %q", got)
	}
}

func TestWrapAddsNoBlankLineForTrailingSpace(t *testing.T) {
	got := Wrap("abc def \nnext", 7)
	want := []string{"abc def", "next"}
	if len(got) != len(want) || got[0].String() != want[0] || got[1].String() != want[1] {
		t.Errorf("got %q", got)
	}
}

func TestWrap(t *testing.T) {
	got := Wrap("one two three four\n\t-- Al\n\tsupercalifragilistic\n", 14)
	want := []string{"one two three", "four", "        -- Al", "        superc", "alifragilistic"}
	if len(got) != len(want) {
		t.Fatalf("got %d lines %q", len(got), got)
	}
	for i := range want {
		if got[i].String() != want[i] {
			t.Errorf("line %d: got %q, want %q", i, got[i].String(), want[i])
		}
	}
}

func TestSeparated(t *testing.T) {
	a, b, c := Block{Plain("a")}, Block{Plain("b")}, Block{Plain("c")}
	got := Separated([]Block{a, b, c})
	want := []string{"a", "---------", "b", "---------", "c"}
	if len(got) != len(want) {
		t.Fatalf("got %d blocks", len(got))
	}
	for i := range want {
		if got[i][0].String() != want[i] {
			t.Errorf("block %d: got %q, want %q", i, got[i][0].String(), want[i])
		}
	}
	if len(Separated(nil)) != 0 || len(Separated([]Block{a})) != 1 {
		t.Error("separator added around fewer than two sections")
	}
}

func TestCalendarMarksDividerGapOnEveryRow(t *testing.T) {
	for i, line := range Calendar(time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), time.Sunday) {
		col, found := 0, false
		for _, span := range line {
			if span.Divider {
				if found || col != monthWidth || span.Text != monthGap {
					t.Fatalf("row %d: divider span %q at column %d", i, span.Text, col)
				}
				found = true
			}
			col += utf8.RuneCountInString(span.Text)
		}
		if !found {
			t.Errorf("row %d has no divider gap", i)
		}
	}
}

package tui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// On a phone, a long text must not push the title, the answers or the field off
// the screen.
func TestLongTextsKeepTitle(t *testing.T) {
	problem := "Failed to check the version: " + strings.Repeat("https://example.com/a/long/address: refused, ", 12) + "the end"
	question := confirmMenu(ConfirmConfig{Title: "Install updates?", Description: "app: v1 → v2\n" + problem})
	var many []MenuOption
	for i := range 20 {
		many = append(many, MenuOption{Label: fmt.Sprintf("Option %d", i)})
	}
	link := "dnst://" + strings.Repeat("abcdefghij", 60) + "END"
	typed := newInputModel(InputConfig{Title: "Link", Description: "Paste it.\n" + WarnStyle.Render("⚠ "+problem), Value: link})
	atStart := typed
	atStart.cursor = 0
	for name, tt := range map[string]struct {
		model tea.Model
		shown []string
	}{
		"question":            {newMenuModel(question), []string{"Install updates?", "app: v1", "…", "the end", "Yes", "> No"}},
		"menu":                {newMenuModel(MenuConfig{Title: "Pick one", Description: problem, Options: many, Selected: 9}), []string{"Pick one", "…", "> Option 9", "more above", "more below"}},
		"message":             {newMenuModel(messageMenu(AppMessage{Type: "error", Message: problem + problem})), []string{"Failed to check", "…", "> OK"}},
		"field":               {typed, []string{"Link", "…", "the end", "END█", "enter: confirm"}},
		"field with a cursor": {newInputModel(InputConfig{Title: "Link", Value: "█" + link}), []string{"Link", "…", "END█", "enter: confirm"}},
		"field, at its start": {atStart, []string{"Link", "the end", "█nst://abc", "…", "enter: confirm"}},
	} {
		for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 20}, {Width: 40, Height: 14}, {Width: 60, Height: 12}} {
			m, _ := tt.model.Update(size)
			v := m.View()
			if lipgloss.Height(v) > size.Height || lipgloss.Width(v) > size.Width {
				t.Errorf("%s: %dx%d at %dx%d:\n%s", name, lipgloss.Width(v), lipgloss.Height(v), size.Width, size.Height, v)
			}
			for _, text := range tt.shown {
				if !strings.Contains(v, text) {
					t.Errorf("%s at %dx%d does not show %q:\n%s", name, size.Width, size.Height, text, v)
				}
			}
		}
	}
}

func TestShorten(t *testing.T) {
	const text = "1\n2\n3\n4\n5\n6"
	for _, tt := range []struct {
		leaveOut int
		keepEnd  bool
		want     string
	}{
		{0, false, text}, {1, false, "1\n2\n…\n5\n6"}, {2, false, "1\n2\n…\n6"}, {4, false, "1\n…"}, {5, false, "…"}, {9, false, "…"},
		{1, true, "…\n3\n4\n5\n6"}, {2, true, "…\n4\n5\n6"}, {4, true, "…\n6"}, {9, true, "…"},
	} {
		if got := shorten(text, tt.leaveOut, tt.keepEnd); got != tt.want {
			t.Errorf("without %d, %v: %q, want %q", tt.leaveOut, tt.keepEnd, got, tt.want)
		}
	}
	if got := shorten("abc\ndef", 1, false) + shorten("abc\ndef", 1, true); got != "ab……ef" {
		t.Errorf("one line: %q", got)
	}
}

// Each line of a wrapped text has its color, whatever lines are left out.
func TestWrapStyled(t *testing.T) {
	const red, bold, off = "\x1b[31m", "\x1b[1m", "\x1b[0m"
	got := wrapStyled("one "+red+"two three "+bold+"four"+off+" five six", 5)
	want := []string{"one", red + "two" + off, red + "three" + off, red + bold + "four" + off, "five", "six"}
	lines := strings.Split(got, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	for i, w := range want {
		if i >= len(lines) || strings.ReplaceAll(lines[i], " ", "") != w {
			t.Fatalf("got %q, want %q", lines, want)
		}
	}
}

// A text that is cut keeps its color on every line.
func TestCutTextsKeepColor(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(termenv.ANSI256)
	problem := strings.TrimSpace(strings.Repeat("problem ", 120))
	for name, tt := range map[string]struct {
		model tea.Model
		color string
	}{
		"message":  {newMenuModel(messageMenu(AppMessage{Type: "error", Message: problem})), "\x1b[31m"},
		"question": {newMenuModel(confirmMenu(ConfirmConfig{Title: "Q", Description: WarnStyle.Render(problem)})), "\x1b[33m"},
		"field":    {newInputModel(InputConfig{Title: "F", Description: WarnStyle.Render(problem)}), "\x1b[33m"},
	} {
		m, _ := tt.model.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
		for _, line := range strings.Split(m.View(), "\n") {
			if strings.Contains(line, "problem") && !strings.Contains(line, tt.color) {
				t.Errorf("%s: %q", name, line)
			}
		}
	}
}

// Whatever the texts, the screen is never higher than the terminal, and what
// the user needs is on it.
func TestRandomTextsFit(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	words := []string{"a", "tunnel", "https://example.com/some/long/path", "服务器", "é", strings.Repeat("x", 50), "\n", "server's", "–"}
	text := func(n int) string {
		var b strings.Builder
		for range r.IntN(n + 1) {
			b.WriteString(words[r.IntN(len(words))] + " ")
		}
		return b.String()
	}
	for range 60 {
		size := tea.WindowSizeMsg{Width: 36 + r.IntN(90), Height: 14 + r.IntN(30)}
		cfg := MenuConfig{Title: "Title", Description: text(60), Options: []MenuOption{{Label: "Yes"}, {Label: "No"}}, Selected: r.IntN(2)}
		menu, _ := newMenuModel(cfg).Update(size)
		in := newInputModel(InputConfig{Title: "Title", Description: text(60), Value: strings.TrimSpace(strings.ReplaceAll(text(40), "\n", ""))})
		in.cursor = r.IntN(len(in.value) + 1)
		field, _ := in.Update(size)
		for name, v := range map[string]string{"question": menu.View(), "field": field.View()} {
			plain := ansi.Strip(v)
			needs := []string{"Title", "Yes", "No", "select"}
			if name == "field" {
				needs = []string{"Title", "█", "confirm"}
			}
			for _, need := range needs {
				if !strings.Contains(plain, need) || lipgloss.Height(v) > size.Height || lipgloss.Width(v) > size.Width {
					t.Fatalf("%s at %dx%d, %q:\n%s", name, size.Width, size.Height, need, plain)
				}
			}
		}
	}
}

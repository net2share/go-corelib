package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// The header stays if the options fit with it, or one of them with its marks.
func TestMenuHeaderKept(t *testing.T) {
	SetAppInfo("app", "v1", "")
	defer ClearAppInfo()
	const warn = "⚠ Cannot read the configuration"
	sep := MenuOption{Separator: true}
	two := []MenuOption{{Label: "Repair the configuration file now"}, {Label: "Exit"}}
	for name, c := range map[string]struct {
		cfg    MenuConfig
		height int
	}{
		"options scroll": {MenuConfig{
			Header: warn + ": failed to parse config: unexpected end of JSON input", Title: "DNSTM",
			Description: "⚠ The installation did not finish: tunnels may not work\nInstall finishes it",
			Options: []MenuOption{{Label: "Install (finish or repair)"}, {Label: "Tunnels →"}, {Label: "Backends →"}, {Label: "Router →"}, {Label: "Update"}, {Label: "Uninstall"},
				sep, {Label: "External Tools", Separator: true}, {Label: "SSH Users ↗"}, sep, {Label: "Exit"}}}, 17},
		"everything fits": {MenuConfig{Header: warn, Title: "Menu", Options: two}, 12},
		"everything fits, a long option": {MenuConfig{Header: warn, Title: "Menu", Description: "text\ntext\ntext", Options: []MenuOption{
			{Label: "Remove the configuration, the tunnels and every user, then start again"}, {Label: "Exit"}}}, 20},
		"a long option at the end": {MenuConfig{Header: warn, Title: "Menu", Options: []MenuOption{{Label: "Exit"}, {Label: "B"}, {Label: "Repair the configuration file now"}}}, 12},
	} {
		t.Run(name, func(t *testing.T) {
			for i := range c.cfg.Options {
				m := newMenuModel(c.cfg)
				if !m.isSelectable(i) {
					continue
				}
				m.width, m.height, m.cursor = 40, c.height, i
				if v := m.View(); !strings.Contains(v, warn) || lipgloss.Height(v) > c.height {
					t.Fatalf("option %d, 40x%d: %d lines, warning shown: %v\n%s", i, c.height, lipgloss.Height(v), strings.Contains(v, warn), v)
				}
			}
		})
	}
}

// Both answers to a question matter more than the header.
func TestMenuAnswersBeforeHeader(t *testing.T) {
	m := newMenuModel(MenuConfig{Header: "⚠ Cannot read the configuration", Title: "Menu",
		Options: []MenuOption{{Label: "Repair the configuration file now"}, {Label: "Leave it as it is and go back"}}})
	m.width, m.height = 40, 12
	if v := m.View(); !strings.Contains(v, "Repair") || !strings.Contains(v, "Leave") || strings.Contains(v, "more") {
		t.Errorf("an answer is hidden:\n%s", v)
	}
}

// Without a size, 24 lines are assumed, and the header is cut to its first line.
func TestMenuHeaderUnknownSize(t *testing.T) {
	m := newMenuModel(MenuConfig{Header: "⚠ Cannot read the configuration\nmore", Title: "Menu", Description: strings.TrimSpace(strings.Repeat("text\n", 7)),
		Options: []MenuOption{{Label: "A"}, {Label: "one\ntwo\nthree\nfour"}, {Label: "B"}}})
	if v := m.View(); !strings.Contains(v, "Cannot read") {
		t.Errorf("no header:\n%s", v)
	}
}

// The width of a terminal of unknown size is taken as 80, since a line that is
// too long takes two.
func TestMenuHeaderUnknownWidth(t *testing.T) {
	for _, n := range []int{1, 7} { // the header fits, or only its first line
		m := newMenuModel(MenuConfig{Header: strings.Repeat("a long warning ", 8) + "\nmore", Title: "Menu", Description: strings.TrimSpace(strings.Repeat("text\n", n)),
			Options: []MenuOption{{Label: "A"}, {Label: "one\ntwo\nthree\nfour"}, {Label: "B"}}})
		v := m.View()
		if w := lipgloss.Width(v); w > 80 || !strings.Contains(v, "a long warning") {
			t.Errorf("%d columns:\n%s", w, v)
		}
	}
}

// If the answers do not fit even without the header, it stays.
func TestMenuHeaderLongAnswers(t *testing.T) {
	m := newMenuModel(MenuConfig{Header: "⚠ Cannot read the configuration", Title: "Menu",
		Options: []MenuOption{{Label: "one\ntwo\nthree\nfour"}, {Label: "five\nsix\nseven\neight"}}})
	m.width, m.height = 40, 14
	if v := m.View(); !strings.Contains(v, "Cannot read") || lipgloss.Height(v) > 14 {
		t.Errorf("%d lines:\n%s", lipgloss.Height(v), v)
	}
}

// On a standard terminal, a menu of twelve lines and a notice of two fit.
func TestMenuWithNoticeFits(t *testing.T) {
	SetAppInfo("app", "v1", "")
	defer ClearAppInfo()
	cfg := MenuConfig{Header: "Tunnels: 1 | Running: 1", Title: "Menu", Description: "⚠ The first line\nThe second line"}
	for i := range 12 {
		cfg.Options = append(cfg.Options, MenuOption{Label: string(rune('A' + i))})
	}
	m := newMenuModel(cfg)
	m.width, m.height = 80, 24
	if v := m.View(); strings.Contains(v, " more ") || !strings.Contains(v, cfg.Header) || lipgloss.Height(v) > 24 {
		t.Errorf("%d lines:\n%s", lipgloss.Height(v), v)
	}
}

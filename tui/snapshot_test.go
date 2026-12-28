package tui

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// snapshotSizes are a standard terminal, a phone, a short and a large window.
var snapshotSizes = []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 40, Height: 20}, {Width: 60, Height: 15}, {Width: 120, Height: 40}}

// TestSnapshots compares every screen with testdata/<name>.txt. If you meant
// a change, run UPDATE_GOLDEN=1 go test ./tui and review the diff.
func TestSnapshots(t *testing.T) {
	SetAppInfo("app", "v1.2.3", "2026-01-02T03:04:05Z")
	defer ClearAppInfo()
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(termenv.ANSI256)

	for name, s := range snapshots() {
		t.Run(name, func(t *testing.T) {
			var got strings.Builder
			for _, size := range snapshotSizes {
				fmt.Fprintf(&got, "== %dx%d\n%s\n", size.Width, size.Height, layout(s.view(size)))
			}
			got.WriteString("== styles\n" + styles(s.view(snapshotSizes[0])))
			checkSnapshot(t, name, got.String())
		})
	}
}

// TestScreensFit checks that no screen is larger than a small terminal: what
// is too much is cut off at the top. Even smaller ones must not crash it.
func TestScreensFit(t *testing.T) {
	SetAppInfo("app", "v1.2.3", "2026-01-02T03:04:05Z")
	defer ClearAppInfo()
	if h := lipgloss.Height(centerWithFooter(strings.Repeat("\n", 19), 80, 20)); h != 20 {
		t.Errorf("20 lines are %d high with the footer", h)
	}
	for name, s := range snapshots() {
		for size := range 15 {
			s.view(tea.WindowSizeMsg{Width: size, Height: size})
		}
		for _, width := range []int{40, 50, 60, 70, 80, 120} {
			for height := 14; height <= 40; height++ {
				view := s.view(tea.WindowSizeMsg{Width: width, Height: height})
				if w, h := lipgloss.Size(view); w > width || h > height {
					t.Errorf("%s on %dx%d is %dx%d", name, width, height, w, h)
				}
			}
		}
	}
}

// TestUnknownSize checks that a terminal that does not report its size, such as
// a serial console, still gets more than a line or two. Most have 80x24.
func TestUnknownSize(t *testing.T) {
	for _, name := range []string{"menu-long", "list-long", "info-long", "progress-long"} {
		view := snapshots()[name].view(tea.WindowSizeMsg{})
		if n := strings.Count(view, "line "); n < 8 || lipgloss.Width(view) > 80 || lipgloss.Height(view) > 24 {
			t.Errorf("%s shows %d lines:\n%s", name, n, view)
		}
	}
}

// TestMenuKeepsWarning checks that a warning above the menu is still visible,
// if only in part, when there is no room for all of it. Below 12 lines, the
// options need its room.
func TestMenuKeepsWarning(t *testing.T) {
	m := newMenuModel(MenuConfig{
		Header:  "⚠ Cannot read the configuration: invalid character '}' looking for beginning of object key string\nUpdate available",
		Title:   "Menu",
		Options: []MenuOption{{Label: "A"}, {Label: "B"}, {Label: "C"}, {Label: "D"}, {Label: "E"}},
	})
	for height := 10; height <= 30; height++ {
		view := snapshot{model: m}.view(tea.WindowSizeMsg{Width: 40, Height: height})
		if height >= 12 && !strings.Contains(view, "⚠ Cannot read") || !strings.Contains(view, "> A") || lipgloss.Height(view) > height {
			t.Errorf("height %d:\n%s", height, view)
		}
	}
}

// The header must not make a menu higher than the terminal, also when the
// cursor is on a long option, and it stays rather than the footer.
func TestMenuHeaderRoom(t *testing.T) {
	SetAppInfo("app", "v1", "")
	defer ClearAppInfo()
	cfg := MenuConfig{Header: "⚠ Cannot read the configuration", Title: "Menu", Description: strings.TrimSpace(strings.Repeat("text\n", 5)),
		Options: []MenuOption{{Label: strings.Repeat("a long option ", 6)}, {Label: "B"}, {Label: "C"}, {Label: "D"}}}
	for range 2 { // with the long option first, then last
		for cursor := range cfg.Options {
			cfg.Selected = cursor
			for height := 20; height <= 34; height++ {
				if h := lipgloss.Height(snapshot{model: newMenuModel(cfg)}.view(tea.WindowSizeMsg{Width: 40, Height: height})); h > height {
					t.Errorf("option %d, height %d: %d lines", cursor, height, h)
				}
			}
		}
		slices.Reverse(cfg.Options)
	}
	cfg.Options = cfg.Options[1:]
	cfg.Selected = 0
	if view := (snapshot{model: newMenuModel(cfg)}).view(tea.WindowSizeMsg{Width: 40, Height: 20}); !strings.Contains(view, "Cannot read") || strings.Contains(view, "app v1") {
		t.Errorf("the footer is shown instead of the warning:\n%s", view)
	}
}

// TestScrollAfterResize checks that a window made larger near the end of the
// text is filled, so the next key press moves it.
func TestScrollAfterResize(t *testing.T) {
	for _, name := range []string{"list-long", "info-long", "progress-long"} {
		s := snapshots()[name]
		m, _ := s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		for _, msg := range append(s.msgs, tea.KeyMsg{Type: tea.KeyEnd}, tea.KeyMsg{Type: tea.KeyUp}, tea.WindowSizeMsg{Width: 80, Height: 40}) {
			m, _ = m.Update(msg)
		}
		got := m.View()
		if m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnd}); got != m.View() {
			t.Errorf("%s: after the resize:\n%s\nat the end:\n%s", name, got, m.View())
		}
	}
}

// snapshots are the screens, with what happens on them before the comparison.
func snapshots() map[string]snapshot {
	hexKey := strings.Repeat("0123456789abcdef", 4)
	menu := MenuConfig{
		Header:      "Tunnels: 2/3 running | Mode: single | Active: one",
		Title:       "Tunnels",
		Description: "Pick one to manage it",
		Options: []MenuOption{
			{Label: "Add →", Value: "add"},
			{Separator: true},
			{Separator: true, Label: "Configured"},
			{Label: "● one (a.example.com)", Value: "one"},
			{Label: "○ two (a-long-name.of-a-long-domain.example.com)", Value: "two"},
			{Label: "Back", Value: "back"},
		},
	}
	longMenu := MenuConfig{Title: "Pick a number"}
	var items []string
	var logs InfoSection
	for i := range 40 {
		label := fmt.Sprintf("line %02d", i)
		longMenu.Options = append(longMenu.Options, MenuOption{Label: label, Value: label})
		items = append(items, label)
		logs.Rows = append(logs.Rows, InfoRow{Value: label})
	}
	info := InfoConfig{
		Title:       "Tunnel: one",
		Description: "How to connect",
		CopyText:    hexKey,
		Sections: []InfoSection{
			{Rows: []InfoRow{{Key: "Status", Value: "● Running"}, {Key: "Private destinations", Value: "blocked for all users"}, {Key: "Public key", Value: hexKey}, {Value: hexKey}}},
			{Title: "Backends", Rows: []InfoRow{
				{Columns: []string{"socks", "✓ installed", "SOCKS5 proxy"}},
				{Columns: []string{"shadowsocks", "[missing]", "Encrypted proxy"}},
			}},
		},
	}
	copied := newInfoModel(info)
	copied.copied = true // pressing c would change the real clipboard
	domain := InputConfig{
		Title:       "Domain",
		Description: "The tunnel's domain\n" + WarnStyle.Render("⚠ domain is required"),
	}
	withValue, withPlaceholder, password := domain, domain, domain
	withValue.Value = "a.example.com"
	withPlaceholder.Placeholder = "e.g. a.example.com"
	password.Value, password.Password = "secret", true

	progress := func(n int, msgs ...tea.Msg) snapshot {
		s := snapshot{model: newProgressViewModel("Add tunnel", nil)}
		for i := range n {
			line := ProgressLine{Type: ProgressLineType(i % 6), Message: fmt.Sprintf("line %02d", i)}
			if line.Type == ProgressLineText || line.Type == ProgressLineError {
				line.Message += " " + hexKey
			}
			s.msgs = append(s.msgs, progressViewMsg{line: &line})
		}
		s.msgs = append(s.msgs, msgs...)
		return s
	}
	done := progressViewMsg{done: true}
	down, up := tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyUp}
	end, left := tea.KeyMsg{Type: tea.KeyEnd}, tea.KeyMsg{Type: tea.KeyLeft}

	return map[string]snapshot{
		"menu":              {newMenuModel(menu), []tea.Msg{down}},
		"menu-long":         {newMenuModel(longMenu), slices.Repeat([]tea.Msg{down}, 20)},
		"confirm":           {newMenuModel(confirmMenu(ConfirmConfig{Title: "Remove tunnel 'one'?", Description: "This can't be undone."})), nil},
		"confirm-yes":       {newMenuModel(confirmMenu(ConfirmConfig{Title: "Switch to multi mode?", Default: true})), nil},
		"message-error":     {newMenuModel(messageMenu(AppMessage{Type: "error", Message: "cannot read the configuration"})), nil},
		"message-success":   {newMenuModel(messageMenu(AppMessage{Type: "success", Message: "saved"})), nil},
		"message-warning":   {newMenuModel(messageMenu(AppMessage{Type: "warning", Message: "not running"})), nil},
		"message-info":      {newMenuModel(messageMenu(AppMessage{Type: "info", Message: "already up to date"})), nil},
		"input":             {newInputModel(withValue), []tea.Msg{left, left}},
		"input-placeholder": {newInputModel(withPlaceholder), nil},
		"input-password":    {newInputModel(password), nil},
		"list":              {newListModel(ListConfig{Title: "Users", Description: "Who can log in", Items: append([]string{"a-user-with-a-very-long-name-here"}, items[:3]...)}), nil},
		"list-long":         {newListModel(ListConfig{Title: "Users", Items: items}), []tea.Msg{down, down}},
		"list-empty":        {newListModel(ListConfig{Title: "Users"}), nil},
		"info":              {newInfoModel(info), nil},
		"info-copied":       {copied, []tea.Msg{end}},
		"info-long":         {newInfoModel(InfoConfig{Title: "Logs", Sections: []InfoSection{logs}}), []tea.Msg{down, down}},
		"progress-working":  progress(4),
		"progress-wait":     progress(4, tea.KeyMsg{Type: tea.KeyEnter}),
		"progress-done":     progress(5, done),
		"progress-long":     progress(40, done, up),
	}
}

// snapshot is a screen and what happens on it before it is compared.
type snapshot struct {
	model tea.Model
	msgs  []tea.Msg
}

func (s snapshot) view(size tea.WindowSizeMsg) string {
	m, _ := s.model.Update(size)
	for _, msg := range s.msgs {
		m, _ = m.Update(msg)
	}
	return m.View()
}

func checkSnapshot(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".txt")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(got), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got == string(want) {
		return
	}
	g, w := strings.Split(got, "\n"), strings.Split(string(want), "\n")
	i := 0
	for i < min(len(g), len(w)) && g[i] == w[i] {
		i++
	}
	t.Errorf("%s changed from line %d on:\n%s\nwant:\n%s\nIf you meant it, run UPDATE_GOLDEN=1 go test ./tui and review the diff.",
		path, i+1, strings.Join(g[i:min(i+3, len(g))], "\n"), strings.Join(w[i:min(i+3, len(w))], "\n"))
}

// layout is the screen without its styles and the spaces at the line ends.
func layout(view string) string {
	lines := strings.Split(sgr.ReplaceAllString(view, ""), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

var (
	sgr       = regexp.MustCompile(`\x1b\[([\d;]*)m`)
	sgrCode   = regexp.MustCompile(`38;5;\d+|\d+`)
	sgrToName = map[string]string{
		"1": "bold", "3": "italic", "31": "red", "32": "green", "33": "yellow", "34": "blue", "36": "cyan",
		"90": "gray", "38;5;238": "dark-gray", "38;5;252": "light-gray",
	}
)

// styles lists each text of the screen with its style once, as "style: text".
// Of two colors, the last one shows.
func styles(view string) string {
	var b strings.Builder
	seen := map[string]bool{}
	var style []string
	for _, part := range strings.Split("\x1b[m"+view, "\x1b[")[1:] {
		codes, text, _ := strings.Cut(part, "m")
		if codes == "" || codes == "0" {
			style = nil
		}
		for _, code := range sgrCode.FindAllString(codes, -1) {
			if name, ok := sgrToName[code]; ok {
				style = append(style, name)
			} else if code != "0" {
				style = append(style, code)
			}
		}
		text = strings.TrimSpace(text)
		if line := cmp.Or(strings.Join(style, " "), "unstyled") + ": " + text + "\n"; text != "" && !seen[line] {
			seen[line] = true
			b.WriteString(line)
		}
	}
	return b.String()
}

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

// snapshotSizes are a standard terminal, a phone and a large window.
var snapshotSizes = []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 40, Height: 20}, {Width: 120, Height: 40}}

// TestSnapshots compares every screen with testdata/<name>.txt. If you meant
// a change, run UPDATE_GOLDEN=1 go test ./tui and review the diff.
func TestSnapshots(t *testing.T) {
	SetAppInfo("app", "v1.2.3", "2026-01-02T03:04:05Z")
	defer ClearAppInfo()
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(termenv.ANSI256)

	hexKey := strings.Repeat("0123456789abcdef", 4)
	menu := MenuConfig{
		Header:      "Tunnels: 2/3 running",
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
			{Rows: []InfoRow{{Key: "Status", Value: "● Running"}, {Key: "Public key", Value: hexKey}, {Value: hexKey}}},
			{Title: "Backends", Rows: []InfoRow{
				{Columns: []string{"socks", "[installed]", "SOCKS5 proxy"}},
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

	for name, s := range map[string]snapshot{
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
		"list":              {newListModel(ListConfig{Title: "Users", Description: "Who can log in", Items: items[:3]}), nil},
		"list-long":         {newListModel(ListConfig{Title: "Users", Items: items}), []tea.Msg{down, down}},
		"list-empty":        {newListModel(ListConfig{Title: "Users"}), nil},
		"info":              {newInfoModel(info), nil},
		"info-copied":       {copied, []tea.Msg{end}},
		"info-long":         {newInfoModel(InfoConfig{Title: "Logs", Sections: []InfoSection{logs}}), []tea.Msg{down, down}},
		"progress-working":  progress(4),
		"progress-wait":     progress(4, tea.KeyMsg{Type: tea.KeyEnter}),
		"progress-done":     progress(5, done),
		"progress-long":     progress(40, done, up),
	} {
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

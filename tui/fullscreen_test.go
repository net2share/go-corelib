package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestMenuKeepsCursorOnScreen(t *testing.T) {
	SetAppInfo("app", "v1", "")
	defer ClearAppInfo()
	for _, size := range [][2]int{{80, 24}, {80, 16}, {200, 45}, {30, 24}} {
		for _, n := range []int{1, 5, 12, 20, 60} {
			opts := []MenuOption{{Label: "Add", Value: "add"}, {Separator: true}, {Separator: true, Label: "Tunnels"}}
			for i := range n {
				opts = append(opts, MenuOption{Label: fmt.Sprintf("item-%02d. a rather long label", i), Value: "x"})
			}
			opts = append(opts, MenuOption{Label: "Back", Value: "back"})
			var m tea.Model = newMenuModel(MenuConfig{Header: "header", Title: "Title", Description: "Description", Options: opts})
			m, _ = m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for range len(opts) {
				view := m.View()
				label := opts[m.(menuModel).cursor].Label
				if !strings.Contains(view, "> "+strings.Fields(label)[0]) {
					t.Fatalf("%v, %d items: the cursor at %q is off screen:\n%s", size, n, label, view)
				}
				if h := lipgloss.Height(view); h > size[1] {
					t.Fatalf("%v, %d items: %d lines high", size, n, h)
				}
				cut := !strings.Contains(view, "Add") || !strings.Contains(view, "Back")
				if marked := strings.Contains(view, "more above") || strings.Contains(view, "more below"); marked != cut {
					t.Fatalf("%v, %d items: cut %v, marked %v:\n%s", size, n, cut, marked, view)
				}
				m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
			}
		}
	}
}

func TestProgressSaysItCannotBeCancelled(t *testing.T) {
	var m tea.Model = newProgressViewModel("Title", nil)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	const msg = "please wait"
	if strings.Contains(m.View(), msg) {
		t.Error("shown before a key was pressed")
	}
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd != nil && cmd() != nil || !strings.Contains(m.View(), msg) {
		t.Errorf("Ctrl-C while working:\n%s", m.View())
	}
	m, _ = m.Update(progressViewMsg{done: true})
	if strings.Contains(m.View(), msg) {
		t.Error("still shown when done")
	}
}

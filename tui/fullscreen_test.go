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

// The keys that a screen names are those it needs.
func TestMessageNamesItsKeys(t *testing.T) {
	message := newMenuModel(messageMenu(AppMessage{Type: "info", Message: "Saved"})).View()
	if strings.Contains(message, "navigate") || !strings.Contains(message, "enter/q/esc: close") {
		t.Errorf("a message:\n%s", message)
	}
	// Here enter and esc differ, although there is only one option.
	menu := newMenuModel(MenuConfig{Options: []MenuOption{{Label: "A"}}}).View()
	if !strings.Contains(menu, "enter: select • q/esc: back") {
		t.Errorf("a menu:\n%s", menu)
	}
}

// A mark must not take the line of the only option it stands for, so both
// answers to a question are always shown.
func TestQuestionShowsBothAnswers(t *testing.T) {
	SetAppInfo("app", "v1", "")
	defer ClearAppInfo()
	for lines := 1; lines <= 14; lines++ {
		for _, yes := range []bool{true, false} {
			m := newMenuModel(confirmMenu(ConfirmConfig{Title: "Sure?", Description: strings.TrimSpace(strings.Repeat("text\n", lines)), Default: yes}))
			for height := 8; height <= 40; height++ {
				next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: height})
				if view := next.View(); !strings.Contains(view, "Yes") || !strings.Contains(view, "No") {
					t.Errorf("%d lines of text, height %d, default %v:\n%s", lines, height, yes, view)
				}
			}
		}
	}
}

// The footer is there if everything fits with it. It must not come and go
// while the cursor moves.
func TestMenuFooter(t *testing.T) {
	SetAppInfo("app", "v1", "")
	defer ClearAppInfo()
	for n := 1; n <= 12; n++ {
		var opts []MenuOption
		for i := range n {
			opts = append(opts, MenuOption{Label: strings.Repeat("word ", 1+i%3*5), Value: "x"})
		}
		for height := 20; height <= 40; height++ {
			var m tea.Model = newMenuModel(MenuConfig{Title: "Title", Options: opts})
			m, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: height})
			for range opts {
				view := m.View()
				all := !strings.Contains(view, " more ")
				if footer := strings.Contains(view, "app v1"); footer && !all {
					t.Errorf("%d options, height %d: a footer, but not every option:\n%s", n, height, view)
				} else if all && !footer && lipgloss.Height(strings.TrimSpace(view)) < height-2 {
					t.Errorf("%d options, height %d: no footer, although it fits:\n%s", n, height, view)
				}
				m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
			}
		}
	}
}

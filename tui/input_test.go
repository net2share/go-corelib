package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

func press(m inputModel, keys ...tea.KeyMsg) inputModel {
	for _, k := range keys {
		next, _ := m.Update(k)
		m = next.(inputModel)
	}
	return m
}

func typed(s string) []tea.KeyMsg {
	var keys []tea.KeyMsg
	for _, r := range s {
		if r == ' ' {
			keys = append(keys, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			continue
		}
		keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return keys
}

func TestInputEditsCharactersNotBytes(t *testing.T) {
	m := newInputModel(InputConfig{Value: "سلام"})
	if m.cursor != 4 {
		t.Fatalf("cursor after a 4-letter initial value = %d, want 4", m.cursor)
	}
	m = press(m, typed(" é")...)
	m = press(m, tea.KeyMsg{Type: tea.KeyLeft}, tea.KeyMsg{Type: tea.KeyLeft}, tea.KeyMsg{Type: tea.KeyBackspace})
	m = press(m, tea.KeyMsg{Type: tea.KeyDelete})
	if got := string(m.value); got != "سلاé" {
		t.Errorf("value = %q, want %q", got, "سلاé")
	}
	m = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Alt: true})
	if got := string(m.value); got != "سلاé" {
		t.Errorf("alt+x changed the value to %q", got)
	}
	m = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ab"), Paste: true})
	if got := string(m.value); got != "سلاabé" {
		t.Errorf("after a paste the value = %q, want %q", got, "سلاabé")
	}
	if !utf8.ValidString(m.View()) {
		t.Error("view is not valid UTF-8")
	}
}

func TestPasswordInputShowsOneDotPerCharacter(t *testing.T) {
	m := press(newInputModel(InputConfig{Password: true}), typed("sécret12")...)
	view := m.View()
	if strings.Contains(view, "sécret12") || strings.Contains(view, "cret") {
		t.Fatalf("password visible in view:\n%s", view)
	}
	if !strings.Contains(view, strings.Repeat("•", 8)+"█") {
		t.Errorf("view does not show 8 dots and the cursor:\n%s", view)
	}
	m = press(m, tea.KeyMsg{Type: tea.KeyHome})
	if view := m.View(); !strings.Contains(view, "█"+strings.Repeat("•", 7)) || !utf8.ValidString(view) {
		t.Errorf("with the cursor at the start the view is wrong:\n%s", view)
	}
}

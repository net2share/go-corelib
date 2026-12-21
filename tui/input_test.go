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

func TestInputTakesBatchedTextAsText(t *testing.T) {
	// bubbletea delivers fast typing (or text from a terminal without
	// bracketed paste) as one key event, which may spell a key name.
	m := press(newInputModel(InputConfig{}),
		tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("go ")},
		tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("end")},
		tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("enter")},
	)
	if got := string(m.value); got != "go endenter" || m.done {
		t.Errorf("value = %q (done=%v), want %q typed as text", got, m.done, "go endenter")
	}
}

func TestInputIgnoresNamedKeysAndControlCharacters(t *testing.T) {
	m := press(newInputModel(InputConfig{Value: "ab"}),
		tea.KeyMsg{Type: tea.KeyTab},
		tea.KeyMsg{Type: tea.KeyShiftTab},
		tea.KeyMsg{Type: tea.KeyCtrlB},
		tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c\r\nd\t"), Paste: true},
	)
	if got := string(m.value); got != "abcd" {
		t.Errorf("value = %q, want %q", got, "abcd")
	}
	m = press(m, tea.KeyMsg{Type: tea.KeyCtrlA}, tea.KeyMsg{Type: tea.KeyRight})
	if m.cursor != 1 {
		t.Errorf("cursor after ctrl+a, right = %d, want 1", m.cursor)
	}
	m = press(m, tea.KeyMsg{Type: tea.KeyCtrlE})
	if m.cursor != 4 {
		t.Errorf("cursor after ctrl+e = %d, want 4", m.cursor)
	}
}

func TestInputView(t *testing.T) {
	m := press(newInputModel(InputConfig{Value: "aéc"}), tea.KeyMsg{Type: tea.KeyLeft}, tea.KeyMsg{Type: tea.KeyLeft})
	if view := m.View(); !strings.Contains(view, "a█c") {
		t.Errorf("cursor on the middle character: view lacks %q:\n%s", "a█c", view)
	}
	for _, password := range []bool{false, true} {
		view := newInputModel(InputConfig{Placeholder: "e.g. t1.example.com", Password: password}).View()
		if !strings.Contains(view, "e.g. t1.example.com") || strings.Contains(view, "█") {
			t.Errorf("empty value (password=%v) should show the placeholder without a cursor:\n%s", password, view)
		}
	}
}

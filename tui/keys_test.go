package tui

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// What a terminal sends for each key.
const (
	enter     = "\r"
	esc       = "\x1b"
	ctrlC     = "\x03"
	up        = "\x1b[A"
	down      = "\x1b[B"
	right     = "\x1b[C"
	left      = "\x1b[D"
	home      = "\x1b[H"
	end       = "\x1b[F"
	pgup      = "\x1b[5~"
	pgdown    = "\x1b[6~"
	del       = "\x1b[3~"
	backspace = "\x7f"
)

// keyboard is where the keys for the next screens of the test are written to.
// A write returns when the screen has read it, or an error after the test.
func keyboard(t *testing.T) io.Writer {
	in, keys := io.Pipe()
	programOptions = []tea.ProgramOption{tea.WithInput(in), tea.WithOutput(io.Discard)}
	t.Cleanup(func() {
		in.Close()
		programOptions = nil
	})
	return keys
}

// waitClosed runs f, which returns when a screen has closed.
func waitClosed(t *testing.T, f func()) {
	t.Helper()
	closed := make(chan struct{})
	go func() {
		f()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the screen is still open")
	}
}

// pressKeys opens a screen with run, presses the keys one after the other and
// returns when the screen has closed.
func pressKeys(t *testing.T, run func(), keys ...string) {
	t.Helper()
	kb := keyboard(t)
	go func() {
		for _, k := range keys {
			if _, err := io.WriteString(kb, k); err != nil {
				return
			}
		}
	}()
	waitClosed(t, run)
}

// staysOpen fails if a screen closes. closed is closed when it does.
func staysOpen(t *testing.T, closed <-chan struct{}) {
	t.Helper()
	select {
	case <-closed:
		t.Fatal("the screen closed too early")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestInputKeys(t *testing.T) {
	type keys []string
	for _, tt := range []struct {
		name string
		cfg  InputConfig
		keys keys
		want string
		ok   bool
	}{
		{"typed", InputConfig{}, keys{"a", ".", "b", " ", "c", enter}, "a.b c", true},
		{"keys that close other screens", InputConfig{}, keys{"q", "j", "k", "c", enter}, "qjkc", true},
		{"not latin", InputConfig{}, keys{"س", "ل", "ا", "م", enter}, "سلام", true},
		{"pasted", InputConfig{}, keys{"\x1b[200~a.example.com\n\x1b[201~", enter}, "a.example.com", true},
		{"long key pasted", InputConfig{}, keys{"\x1b[200~" + strings.Repeat("0123456789", 74) + "\x1b[201~", enter}, strings.Repeat("0123456789", 74), true},
		{"backspace", InputConfig{}, keys{"a", "b", backspace, "c", enter}, "ac", true},
		{"backspace as ctrl-h", InputConfig{}, keys{"a", "b", "\x08", "c", enter}, "ac", true},
		{"backspace when empty", InputConfig{}, keys{backspace, "a", enter}, "a", true},
		{"insert", InputConfig{}, keys{"a", "c", left, "b", right, "d", enter}, "abcd", true},
		{"home, delete, end", InputConfig{Value: "xbc"}, keys{home, del, "a", end, "d", enter}, "abcd", true},
		{"initial value kept", InputConfig{Value: "1232"}, keys{enter}, "1232", true},
		{"initial value changed", InputConfig{Value: "1232"}, keys{backspace, "0", enter}, "1230", true},
		{"placeholder is no value", InputConfig{Placeholder: "e.g. x"}, keys{enter}, "", true},
		{"ctrl-u", InputConfig{Value: "abc"}, keys{left, "\x15", "x", enter}, "xc", true},
		{"ctrl-w", InputConfig{Value: "one  two  three"}, keys{left, left, "\x17", "\x17", "x", enter}, "one  xee", true},
		{"ctrl-w and ctrl-u when empty", InputConfig{Value: " "}, keys{"\x17", "\x17", "\x15", "a", enter}, "a", true},
		{"password", InputConfig{Password: true}, keys{"p", "w", enter}, "pw", true},
		{"esc", InputConfig{Value: "a"}, keys{"b", esc}, "", false},
		{"ctrl-c", InputConfig{Value: "a"}, keys{"b", ctrlC}, "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			var ok bool
			var err error
			pressKeys(t, func() { got, ok, err = RunInput(tt.cfg) }, tt.keys...)
			if got != tt.want || ok != tt.ok || err != nil {
				t.Errorf("got %q, %v, %v, want %q, %v", got, ok, err, tt.want, tt.ok)
			}
		})
	}
}

// A signal that ends the program, such as one from a shutdown, is no answer.
func TestInputEndedBySignal(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM) // the test itself goes on
	defer signal.Stop(sigs)
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	kb, closed := keyboard(t), make(chan struct{})
	var got string
	var ok bool
	go func() {
		got, ok, err = RunInput(InputConfig{Value: "a"})
		close(closed)
	}()
	if _, err := io.WriteString(kb, "b"); err != nil {
		t.Fatal(err)
	}
	for range 100 { // the first ones may come before the program listens
		if err := self.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		select {
		case <-closed:
			if got != "" || ok || err != nil {
				t.Errorf("got %q, %v, %v, want a cancelled field", got, ok, err)
			}
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatal("the screen is still open")
}

// Work that goes on after its page was closed must not wait for it.
func TestProgressAfterClose(t *testing.T) {
	keyboard(t)
	pv := NewProgressView("Update")
	pv.Dismiss()
	ended := make(chan struct{})
	go func() {
		for range 300 {
			pv.AddInfo("text")
		}
		pv.Done()
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting for the page")
	}
}

func TestMenuKeys(t *testing.T) {
	cfg := MenuConfig{Options: []MenuOption{
		{Separator: true, Label: "Title"},
		{Label: "A", Value: "a"},
		{Separator: true},
		{Label: "B", Value: "b"},
		{Label: "C", Value: "c"},
	}}
	fromB := cfg
	fromB.Selected = 3
	type keys []string
	for _, tt := range []struct {
		name string
		cfg  MenuConfig
		keys keys
		want string
	}{
		{"first option, not the title", cfg, keys{enter}, "a"},
		{"down skips the separator", cfg, keys{down, enter}, "b"},
		{"up", cfg, keys{down, down, up, enter}, "b"},
		{"up from the first", cfg, keys{up, enter}, "c"},
		{"down from the last", cfg, keys{down, down, down, enter}, "a"},
		{"j, k and space", cfg, keys{"j", "j", "k", " "}, "b"},
		{"end", cfg, keys{end, enter}, "c"},
		{"home", cfg, keys{down, down, home, enter}, "a"},
		{"page down", cfg, keys{pgdown, pgdown, enter}, "c"},
		{"page up", cfg, keys{end, pgup, pgup, enter}, "a"},
		{"preselected", fromB, keys{enter}, "b"},
		{"esc", cfg, keys{down, esc}, ""},
		{"q", cfg, keys{down, "q"}, ""},
		{"ctrl-c", cfg, keys{down, ctrlC}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			var err error
			pressKeys(t, func() { got, err = RunMenu(tt.cfg) }, tt.keys...)
			if got != tt.want || err != nil {
				t.Errorf("got %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

// Every option is on the screen at some time while the user pages through a
// menu, and the first and last ones are where it ends.
func TestMenuPages(t *testing.T) {
	var opts []MenuOption
	for i := range 50 {
		if i%7 == 3 {
			opts = append(opts, MenuOption{Separator: true}, MenuOption{Separator: true, Label: "Title"})
		}
		opts = append(opts, MenuOption{Label: fmt.Sprintf("line %02d", i) + strings.Repeat(" and more text", i%4)})
	}
	for _, width := range []int{30, 80} {
		for _, height := range []int{8, 14, 24, 45} {
			var m tea.Model = newMenuModel(MenuConfig{Title: "Menu", Options: opts})
			m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: height})
			for _, dir := range []struct {
				key tea.KeyType
				end int
			}{{tea.KeyPgDown, len(opts) - 1}, {tea.KeyPgUp, 0}} {
				seen := map[string]bool{}
				presses := 0
				for last := -1; last != m.(menuModel).cursor && presses < 100; presses++ {
					last = m.(menuModel).cursor
					for _, f := range strings.Split(m.View(), "line ")[1:] {
						seen[f[:2]] = true
					}
					m, _ = m.Update(tea.KeyMsg{Type: dir.key})
				}
				if at := m.(menuModel).cursor; at != dir.end || len(seen) != 50 {
					t.Errorf("%dx%d, %v: ends at %d, %d options seen", width, height, dir.key, at, len(seen))
				}
				if height == 24 && presses > 9 {
					t.Errorf("%d wide, %v: %d presses", width, dir.key, presses)
				}
			}
		}
	}
}

func TestConfirmKeys(t *testing.T) {
	for _, tt := range []struct {
		preset bool
		keys   []string
		want   bool
	}{
		{false, []string{enter}, false},
		{false, []string{up, enter}, true},
		{true, []string{enter}, true},
		{true, []string{down, enter}, false},
		{true, []string{esc}, false},
		{true, []string{ctrlC}, false},
	} {
		var got bool
		var err error
		pressKeys(t, func() { got, err = RunConfirm(ConfirmConfig{Title: "Sure?", Default: tt.preset}) }, tt.keys...)
		if got != tt.want || err != nil {
			t.Errorf("default %v, keys %q: got %v, %v", tt.preset, tt.keys, got, err)
		}
	}
}

func TestKeysThatClose(t *testing.T) {
	for name, run := range map[string]func(){
		"message": func() { _ = ShowMessage(AppMessage{Type: "error", Message: "failed"}) },
		"info":    func() { _ = ShowInfo(InfoConfig{Title: "Status"}) },
		"list":    func() { _ = ShowList(ListConfig{Title: "Users"}) },
	} {
		t.Run(name+" stays open", func(t *testing.T) {
			kb, closed := keyboard(t), make(chan struct{})
			go func() { run(); close(closed) }()
			go func() { _, _ = io.WriteString(kb, "x") }()
			staysOpen(t, closed)
			go func() { _, _ = io.WriteString(kb, esc) }()
			waitClosed(t, func() { <-closed })
		})
		for _, k := range []string{enter, " ", "q", esc, ctrlC} {
			t.Run(fmt.Sprintf("%s %q", name, k), func(t *testing.T) { pressKeys(t, run, k) })
		}
	}
}

func TestProgressClosesOnlyWhenDone(t *testing.T) {
	kb := keyboard(t)
	pv := NewProgressView("Working")
	go func() {
		for _, k := range []string{enter, "q", esc, ctrlC} {
			_, _ = io.WriteString(kb, k)
		}
	}()
	staysOpen(t, pv.doneCh)
	go pv.Done()
	staysOpen(t, pv.doneCh)
	go func() { // again and again: the first ones may come before it is done
		for {
			if _, err := io.WriteString(kb, enter); err != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	waitClosed(t, func() { <-pv.doneCh })
}

// hideStdout keeps what a test prints out of the test output.
func hideStdout(t *testing.T) {
	old := os.Stdout
	os.Stdout, _ = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	t.Cleanup(func() { os.Stdout = old })
}

// The apps show one screen after the other in a session.
func TestSessionKeys(t *testing.T) {
	hideStdout(t)
	BeginSession()
	defer EndSession()
	if !InSession() {
		t.Fatal("no session")
	}
	var value, choice string
	pressKeys(t, func() { value, _, _ = RunInput(InputConfig{}) }, "a", "b", enter)
	pressKeys(t, func() { choice, _ = RunMenuSimple("", []string{"x", "y"}) }, down, enter)
	if value != "ab" || choice != "y" {
		t.Errorf("got %q and %q", value, choice)
	}
}

func TestWaitForEnter(t *testing.T) {
	hideStdout(t)
	for _, k := range []string{enter, "\n", " ", "q", esc, ctrlC, "\x04"} {
		t.Run(fmt.Sprintf("%q", k), func(t *testing.T) {
			kb, closed := keyboard(t), make(chan struct{})
			go func() {
				WaitForEnter()
				close(closed)
			}()
			go func() {
				for _, other := range []string{"x", up, home, "\x1b[200~q\x1b[201~"} {
					_, _ = io.WriteString(kb, other)
				}
			}()
			staysOpen(t, closed)
			go func() { _, _ = io.WriteString(kb, k) }()
			waitClosed(t, func() { <-closed })
		})
	}
}

// The prompt must not erase what was printed before it, also without a newline
// at its end.
func TestWaitForEnterKeepsText(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	defer func(old *os.File) { os.Stdout = old }(os.Stdout)
	os.Stdout = f
	fmt.Print("the last line")
	pressKeys(t, WaitForEnter, enter)
	got, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	// One newline before the prompt, which the test does not see, and one after.
	if string(got) != "the last line\n\n" {
		t.Errorf("printed %q", got)
	}
}

func TestCopyKey(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	defer func(old *os.File) { os.Stderr = old }(os.Stderr)
	os.Stderr = f // where the text for the clipboard goes
	pressKeys(t, func() { _ = ShowInfo(InfoConfig{CopyText: "a key"}) }, "c", enter)
	got, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if want := base64.StdEncoding.EncodeToString([]byte("a key")); !strings.Contains(string(got), want) {
		t.Errorf("sent %q, want %q in it", got, want)
	}
}

func TestScrollKeys(t *testing.T) {
	var items []string
	var rows []InfoRow
	for i := range 60 {
		items = append(items, fmt.Sprintf("line %02d", i))
		rows = append(rows, InfoRow{Value: items[i]})
	}
	progress := newProgressViewModel("Progress", nil)
	for _, item := range items {
		progress.lines = append(progress.lines, ProgressLine{Message: item})
	}
	key := func(k tea.KeyType) tea.KeyMsg {
		if k > ' ' {
			return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{rune(k)}}
		}
		return tea.KeyMsg{Type: k}
	}
	for name, m := range map[string]tea.Model{
		"list":     newListModel(ListConfig{Title: "List", Items: items}),
		"info":     newInfoModel(InfoConfig{Title: "Info", Sections: []InfoSection{{Rows: rows}}}),
		"progress": progress,
	} {
		m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		visible := strings.Count(m.View(), "line ")
		for _, step := range []struct {
			key   tea.KeyType
			times int
			first string // the first visible line, or
			last  string // the last one
		}{
			{tea.KeyHome, 1, "line 00", ""},
			{tea.KeyUp, 1, "line 00", ""},
			{'j', 2, "line 02", ""},
			{'k', 2, "line 00", ""},
			{tea.KeyDown, 1, "line 01", ""},
			{tea.KeyPgDown, 1, fmt.Sprintf("line %02d", 1+visible), ""},
			{tea.KeyPgUp, 1, "line 01", ""},
			{tea.KeyEnd, 1, "", "line 59"},
			{tea.KeyDown, 3, "", "line 59"},
			{tea.KeyHome, 1, "line 00", ""},
			{tea.KeyDown, 100, "", "line 59"},
			{tea.KeyPgUp, 10, "line 00", ""},
			{tea.KeyPgDown, 10, "", "line 59"},
		} {
			for range step.times {
				m, _ = m.Update(key(step.key))
			}
			var lines []string
			for _, f := range strings.Split(m.View(), "line ")[1:] {
				lines = append(lines, "line "+f[:2])
			}
			if first, last := lines[0], lines[len(lines)-1]; step.first != "" && first != step.first || step.last != "" && last != step.last || len(lines) != visible {
				t.Errorf("%s: after %s x%d: %s to %s, %d lines", name, key(step.key), step.times, first, last, len(lines))
			}
		}
	}
}

func TestProgressFollowsNewLinesFromTheBottom(t *testing.T) {
	var m tea.Model = newProgressViewModel("Progress", nil)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	add := func(line string) string {
		m, _ = m.Update(progressViewMsg{line: &ProgressLine{Message: line}})
		return m.View()
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp}) // nothing to scroll yet
	for range 40 {
		add("old line")
	}
	if !strings.Contains(add("line A"), "line A") {
		t.Error("a new line is not shown")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if strings.Contains(add("line B"), "line B") {
		t.Error("scrolled up, but a new line moves the text")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	if !strings.Contains(add("line C"), "line C") {
		t.Error("back at the end, a new line is not shown")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	if strings.Contains(m.View(), "line C") {
		t.Error("g does not go to the start")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	if !strings.Contains(add("line D"), "line D") {
		t.Error("at the end after enlarging, a new line is not shown")
	}
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 15})
	if !strings.Contains(m.View(), "line D") {
		t.Error("the end is gone after making the window smaller")
	}
}

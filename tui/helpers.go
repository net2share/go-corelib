package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// WaitForEnter waits, below what was printed, for the user to press Enter or
// another key that closes a screen.
func WaitForEnter() {
	fmt.Println() // the program clears the line it starts on
	_, _ = tea.NewProgram(waitModel{}, programOptions...).Run()
	fmt.Println()
}

type waitModel struct{}

func (m waitModel) Init() tea.Cmd { return nil }

func (m waitModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "enter", "ctrl+j", " ", "q", "esc", "ctrl+c", "ctrl+d": // ctrl+j is Enter pressed before it started
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m waitModel) View() string { return "Press Enter to continue..." }

// ClearLine clears the current line in the terminal.
func ClearLine() {
	fmt.Print("\r\033[K")
}

// ClearScreen clears the terminal screen.
func ClearScreen() {
	fmt.Print("\033[H\033[2J")
}

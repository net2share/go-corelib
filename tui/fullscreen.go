package tui

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// AppInfo holds application metadata displayed in fullscreen components.
type AppInfo struct {
	Name      string
	Version   string
	BuildTime string
}

// globalAppInfo is the application info displayed in fullscreen footers.
var globalAppInfo *AppInfo

// SetAppInfo sets the global application info for fullscreen components.
// This should be called once at application startup.
// Consumer projects (like dnstm) can call this to control the footer display.
func SetAppInfo(name, version, buildTime string) {
	globalAppInfo = &AppInfo{
		Name:      name,
		Version:   version,
		BuildTime: buildTime,
	}
}

// ClearAppInfo clears the global application info.
func ClearAppInfo() {
	globalAppInfo = nil
}

// GetAppInfo returns the current global app info (or nil if not set).
func GetAppInfo() *AppInfo {
	return globalAppInfo
}

// isShort says that the terminal has too few lines for more than the content:
// the box then has no padding above and below it, and there is no footer.
// Some terminals, such as serial consoles, report a height of 0.
func isShort(termHeight int) bool {
	return termHeight > 0 && termHeight < 20
}

// renderFooter renders the footer with app info.
func renderFooter(termHeight int) string {
	if globalAppInfo == nil || isShort(termHeight) {
		return ""
	}

	footerStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted)

	var footer string
	if globalAppInfo.BuildTime != "" && globalAppInfo.BuildTime != "unknown" {
		footer = fmt.Sprintf("%s %s (%s)", globalAppInfo.Name, globalAppInfo.Version, globalAppInfo.BuildTime)
	} else {
		footer = fmt.Sprintf("%s %s", globalAppInfo.Name, globalAppInfo.Version)
	}

	return footerStyle.Render(footer)
}

// calcBoxWidth calculates the appropriate box width based on terminal width.
func calcBoxWidth(termWidth int) int {
	if termWidth <= 0 {
		termWidth = 80 // not known
	}
	// Below 80 columns the margins go first, then the box gets narrower.
	return min(max(termWidth-10, min(termWidth-2, 70)), 90)
}

// createBoxStyle creates a standard box style with rounded border.
func createBoxStyle(width, termHeight int) lipgloss.Style {
	padding := 1
	if isShort(termHeight) {
		padding = 0
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(Theme.Muted).
		Padding(padding, 2).
		Width(width)
}

// scrollRoom is how many of n lines fit on the screen in a box between head and
// help, leaving two lines for the marks that say there are more if not all do.
func scrollRoom(n int, head, help string, width, height int) int {
	if height <= 0 {
		height = 24 // not known
	}
	room := height - lipgloss.Height(createBoxStyle(calcBoxWidth(width), height).Render(head+help))
	if renderFooter(height) != "" {
		room -= 2
	}
	if n > room {
		room -= 2
	}
	return max(room, 1)
}

// scrolledLines returns the visible lines from start on, with marks where
// there are more.
func scrolledLines(lines []string, start, visible int, indent string) string {
	markStyle := lipgloss.NewStyle().Foreground(Theme.Muted)
	end := min(start+visible, len(lines))
	var b strings.Builder
	if start > 0 {
		b.WriteString(markStyle.Render(indent+"↑ more above") + "\n")
	}
	for _, line := range lines[start:end] {
		b.WriteString(line + "\n")
	}
	if end < len(lines) {
		b.WriteString(markStyle.Render(indent+"↓ more below") + "\n")
	}
	return b.String()
}

// viewHead renders the title and the description, if any.
func viewHead(title, description string) string {
	head := ""
	if title != "" {
		head += lipgloss.NewStyle().Foreground(Theme.Primary).Bold(true).Render(title) + "\n\n"
	}
	if description != "" {
		head += lipgloss.NewStyle().Foreground(Theme.Muted).Render(description) + "\n\n"
	}
	return head
}

// styleCodes are the colors and the like in a text.
var styleCodes = regexp.MustCompile("\x1b\\[[0-9;]*m")

// wrapStyled is wrapText, with the colors of each line in the line itself, so
// that lines can be left out.
func wrapStyled(s string, width int) string {
	lines, active := strings.Split(wrapText(s, width), "\n"), ""
	for i, line := range lines {
		lines[i] = active + line
		for _, code := range styleCodes.FindAllString(line, -1) {
			if active += code; code == "\x1b[0m" || code == "\x1b[m" {
				active = ""
			}
		}
		if active != "" {
			lines[i] += "\x1b[0m"
		}
	}
	return strings.Join(lines, "\n")
}

// shorten leaves out so many lines of s, but not all, with … in their place. They
// are missing in the middle: a text begins with what it is about, and ends with
// the consequence or the cause. With keepEnd, they are missing at the start.
func shorten(s string, leaveOut int, keepEnd bool) string {
	lines := strings.Split(s, "\n")
	keep := max(len(lines)-leaveOut, 1)
	switch {
	case keep >= len(lines):
		return s
	case keep == 1 && keepEnd:
		return "…" + ansi.TruncateLeft(lines[len(lines)-1], 1, "")
	case keep == 1:
		return ansi.Truncate(lines[0], max(lipgloss.Width(lines[0])-1, 0), "") + "…"
	}
	head := keep / 2
	if keepEnd {
		head = 0
	}
	tail := lines[len(lines)-(keep-1-head):]
	return strings.Join(slices.Concat(lines[:head], []string{"…"}, tail), "\n")
}

// wrapIndented renders s wrapped, with all lines after the first indented.
func wrapIndented(style lipgloss.Style, s string, width, indent int) string {
	return strings.ReplaceAll(style.Render(wrapText(s, width)), "\n", "\n"+strings.Repeat(" ", indent))
}

// centerWithFooter centers content on screen and adds footer if app info is
// set and there is room for it.
func centerWithFooter(content string, width, height int) string {
	return center(content, renderFooter(height), width, height)
}

// center centers content on screen, above footer if there is one and room for
// it.
func center(content, footer string, width, height int) string {
	if width <= 0 || height <= 0 {
		return content
	}

	if footer != "" && lipgloss.Height(content) < height {
		contentHeight := height - 2
		centered := lipgloss.Place(width, contentHeight,
			lipgloss.Center, lipgloss.Center,
			content)
		footerCentered := lipgloss.PlaceHorizontal(width, lipgloss.Center, footer)
		return centered + "\n" + footerCentered
	}
	return lipgloss.Place(width, height,
		lipgloss.Center, lipgloss.Center,
		content)
}

// MenuOption represents a single menu option.
// When Separator is true, the item is non-selectable:
//   - Empty Label renders as a thin divider line
//   - Non-empty Label renders as a muted subtitle/header
type MenuOption struct {
	Label     string
	Value     string
	Separator bool
}

// MenuConfig configures a full-screen menu.
type MenuConfig struct {
	Header      string // Text displayed above the box (outside border)
	Title       string
	Description string
	Options     []MenuOption
	Selected    int // Initial selected index

	message bool // shows only a text: there is nothing to select
}

// menuModel is the bubbletea model for full-screen menu.
type menuModel struct {
	config   MenuConfig
	header   string
	cursor   int
	selected string
	width    int
	height   int
	quitting bool
}

func newMenuModel(cfg MenuConfig) menuModel {
	cursor := cfg.Selected
	if cursor < 0 || cursor >= len(cfg.Options) {
		cursor = 0
	}
	m := menuModel{
		config: cfg,
		header: cfg.Header,
		cursor: cursor,
	}
	// Ensure cursor starts on a selectable item
	if len(cfg.Options) > 0 && !m.isSelectable(cursor) {
		m.cursor = m.nextSelectable(cursor, 1)
	}
	return m
}

// isSelectable returns true if the option at index i is selectable (not a separator).
func (m menuModel) isSelectable(i int) bool {
	return i >= 0 && i < len(m.config.Options) && !m.config.Options[i].Separator
}

// nextSelectable finds the next selectable option starting from 'from' in the given direction (+1 or -1).
// Wraps around. Returns 'from' if no selectable option exists.
func (m menuModel) nextSelectable(from, direction int) int {
	n := len(m.config.Options)
	if n == 0 {
		return from
	}
	pos := from
	for range n {
		pos = (pos + direction + n) % n
		if m.isSelectable(pos) {
			return pos
		}
	}
	return from
}

// page returns the cursor's place one screen further in the given direction,
// or a little less, so that no option between the two screens is left out.
func (m menuModel) page(direction int) int {
	from := m.cursor
	_, start, end := m.render()
	for {
		at := m.cursor
		m.cursor = m.nextSelectable(at, direction)
		if (m.cursor-at)*direction <= 0 { // at the first or last option
			return at
		}
		if _, s, e := m.render(); (s > end || e < start) && at != from {
			return at
		}
	}
}

func (m menuModel) Init() tea.Cmd {
	return nil
}

func (m menuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			m.quitting = true
			m.selected = ""
			return m, tea.Quit
		case "up", "k":
			m.cursor = m.nextSelectable(m.cursor, -1)
		case "down", "j":
			m.cursor = m.nextSelectable(m.cursor, 1)
		case "enter", " ":
			if m.isSelectable(m.cursor) {
				m.selected = m.config.Options[m.cursor].Value
				return m, tea.Quit
			}
		case "home":
			m.cursor = m.nextSelectable(-1, 1)
		case "end":
			m.cursor = m.nextSelectable(len(m.config.Options), -1)
		case "pgup":
			m.cursor = m.page(-1)
		case "pgdown":
			m.cursor = m.page(1)
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}
	return m, nil
}

func (m menuModel) View() string {
	view, _, _ := m.render()
	return view
}

// render returns the screen and which options are on it: [start, end).
func (m menuModel) render() (view string, start, end int) {
	if m.quitting {
		return "", 0, 0
	}

	// Styles
	descStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted)

	selectedStyle := lipgloss.NewStyle().
		Foreground(Theme.Primary).
		Bold(true)

	normalStyle := lipgloss.NewStyle().
		Foreground(Theme.Text)

	cursorStyle := lipgloss.NewStyle().
		Foreground(Theme.Primary)

	helpStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted)

	title, description := m.config.Title, m.config.Description

	separatorStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted)

	subtitleStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted).
		Bold(true)

	boxStyle := createBoxStyle(calcBoxWidth(m.width), m.height)
	innerWidth := boxStyle.GetWidth() - boxStyle.GetHorizontalPadding()

	// Options
	rows := make([]string, len(m.config.Options))
	for i, opt := range m.config.Options {
		label := func(style lipgloss.Style) string { return wrapIndented(style, opt.Label, innerWidth-2, 2) }
		switch {
		case opt.Separator && opt.Label == "":
			// Empty separator = divider line
			rows[i] = separatorStyle.Render("  " + strings.Repeat("─", max(min(25, innerWidth-2), 0)))
		case opt.Separator:
			// Labeled separator = subtitle
			rows[i] = "  " + label(subtitleStyle)
		case i == m.cursor:
			rows[i] = cursorStyle.Render("> ") + label(selectedStyle)
		default:
			rows[i] = "  " + label(normalStyle)
		}
	}

	keys := "↑/↓: navigate • enter: select • q/esc: back"
	if m.config.message {
		keys = "enter/q/esc: close"
	}
	help := helpStyle.Render("\n" + keys)
	header := ""
	// box puts the options in the box, with the header, if any, above it.
	box := func(options string) string {
		s := boxStyle.Render(viewHead(title, description) + options + help)
		if header != "" {
			s = lipgloss.NewStyle().Foreground(Theme.Muted).Align(lipgloss.Center).Render(header) + "\n\n" + s
		}
		return s
	}

	heights, total, need := make([]int, len(rows)), 0, 1
	for i, row := range rows {
		heights[i] = lipgloss.Height(row)
		total += heights[i]
		// An option needs room for itself and a mark for those above and below.
		need = max(need, heights[i]+min(i, 1)+min(len(rows)-1-i, 1))
	}
	height := m.height
	if height <= 0 {
		height = 24 // not known
	}
	// room is how many lines are left for the options, without a footer.
	room := func() int { return height - lipgloss.Height(box("")) }
	if len(rows) == 2 && total <= room() { // both answers to a question
		need = total
	}
	width := m.width
	if width <= 0 {
		width = 80 // not known
	}
	header = wrapText(m.header, width-2)
	if total > room() {
		boxStyle = boxStyle.Padding(0, 2) // room for two more
	}
	// The options need the room more than the header does: at least one, with
	// its marks.
	if room() < need {
		header, _, _ = strings.Cut(m.header, "\n")
		header = ansi.Truncate(header, width-2, "…")
	}
	if room() < need {
		header = ""
	}
	// At last, the text gets shorter, so that its title stays on the screen.
	for _, text := range []*string{&description, &title} {
		if room() < need && *text != "" {
			*text = wrapStyled(*text, innerWidth)
			*text = shorten(*text, need-room(), false)
		}
	}
	footer := renderFooter(m.height)
	if total > room() { // and more than the footer
		footer = ""
	}
	start, end = visibleRows(heights, m.cursor, room())
	var options strings.Builder
	if start > 0 {
		options.WriteString(descStyle.Render("  ↑ more above") + "\n")
	}
	for _, row := range rows[start:end] {
		options.WriteString(row + "\n")
	}
	if end < len(rows) {
		options.WriteString(descStyle.Render("  ↓ more below") + "\n")
	}

	return center(box(options.String()), footer, m.width, m.height), start, end
}

// visibleRows picks the rows [start, end) around cursor that fit in room
// lines, given each row's height. Where rows are left out, a mark that says so
// takes a line. The cursor's row is always included.
func visibleRows(heights []int, cursor, room int) (start, end int) {
	if cursor < 0 || cursor >= len(heights) {
		return 0, len(heights)
	}
	lines := func(start, end int) int {
		n := 0
		for _, h := range heights[start:end] {
			n += h
		}
		if start > 0 {
			n++
		}
		if end < len(heights) {
			n++
		}
		return n
	}
	start, end = cursor, cursor+1
	room = max(room, lines(start, end)) // a row may take the place of its mark
	for {
		grown := false
		if end < len(heights) && lines(start, end+1) <= room {
			end++
			grown = true
		}
		if start > 0 && lines(start-1, end) <= room {
			start--
			grown = true
		}
		if !grown {
			return start, end
		}
	}
}

// RunMenu runs a full-screen menu and returns the selected value.
// Returns empty string if user cancels (esc/q).
func RunMenu(cfg MenuConfig) (string, error) {
	m := newMenuModel(cfg)
	p := newProgram(m)

	finalModel, err := p.Run()
	if err != nil {
		return "", err
	}

	result := finalModel.(menuModel)
	return result.selected, nil
}

// RunMenuSimple runs a menu with just labels (values = labels).
func RunMenuSimple(title string, options []string) (string, error) {
	opts := make([]MenuOption, len(options))
	for i, o := range options {
		opts[i] = MenuOption{Label: o, Value: o}
	}
	return RunMenu(MenuConfig{
		Title:   title,
		Options: opts,
	})
}

// ConfirmConfig configures a confirmation dialog.
type ConfirmConfig struct {
	Title       string
	Description string
	Affirmative string // Default: "Yes"
	Negative    string // Default: "No"
	Default     bool   // Default selection
}

// RunConfirm runs a full-screen confirmation dialog.
func RunConfirm(cfg ConfirmConfig) (bool, error) {
	result, err := RunMenu(confirmMenu(cfg))
	if err != nil {
		return false, err
	}

	return result == "yes", nil
}

// confirmMenu returns the menu that asks for the confirmation.
func confirmMenu(cfg ConfirmConfig) MenuConfig {
	if cfg.Affirmative == "" {
		cfg.Affirmative = "Yes"
	}
	if cfg.Negative == "" {
		cfg.Negative = "No"
	}

	selected := 0
	if !cfg.Default {
		selected = 1
	}

	return MenuConfig{
		Title:       cfg.Title,
		Description: cfg.Description,
		Options: []MenuOption{
			{Label: cfg.Affirmative, Value: "yes"},
			{Label: cfg.Negative, Value: "no"},
		},
		Selected: selected,
	}
}

// InputConfig configures an input dialog.
type InputConfig struct {
	Title       string
	Description string
	Placeholder string
	Value       string // Initial value
	Password    bool   // Hide input
}

// inputModel is the bubbletea model for text input. The value is edited as
// runes, so the cursor moves over characters, not bytes.
type inputModel struct {
	config   InputConfig
	value    []rune
	cursor   int // index into value
	width    int
	height   int
	quitting bool
	done     bool
}

func newInputModel(cfg InputConfig) inputModel {
	return inputModel{
		config: cfg,
		value:  []rune(cfg.Value),
		cursor: len([]rune(cfg.Value)),
	}
}

func (m inputModel) Init() tea.Cmd {
	return nil
}

func (m inputModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Typed or pasted text is inserted before key names are matched:
		// bubbletea delivers fast typing as one batch, which may spell a key
		// name such as "end".
		if typed := typedRunes(msg); typed != nil {
			if len(typed) > 0 {
				m.value = slices.Concat(m.value[:m.cursor], typed, m.value[m.cursor:])
				m.cursor += len(typed)
			}
			return m, nil
		}
		switch msg.String() {
		case "ctrl+c", "esc":
			m.quitting = true
			return m, tea.Quit
		case "enter":
			m.done = true
			return m, tea.Quit
		case "backspace", "ctrl+h": // what a terminal sends depends on its settings
			m.deleteFrom(m.cursor - 1)
		case "ctrl+u":
			m.deleteFrom(0)
		case "ctrl+w": // the word before the cursor
			start := m.cursor
			for start > 0 && unicode.IsSpace(m.value[start-1]) {
				start--
			}
			for start > 0 && !unicode.IsSpace(m.value[start-1]) {
				start--
			}
			m.deleteFrom(start)
		case "delete":
			if m.cursor < len(m.value) {
				m.value = slices.Concat(m.value[:m.cursor], m.value[m.cursor+1:])
			}
		case "left":
			if m.cursor > 0 {
				m.cursor--
			}
		case "right":
			if m.cursor < len(m.value) {
				m.cursor++
			}
		case "home", "ctrl+a":
			m.cursor = 0
		case "end", "ctrl+e":
			m.cursor = len(m.value)
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}
	return m, nil
}

// deleteFrom deletes what is between start and the cursor.
func (m *inputModel) deleteFrom(start int) {
	start = max(start, 0)
	m.value = slices.Concat(m.value[:start], m.value[m.cursor:])
	m.cursor = start
}

// typedRunes returns the text a key press types: nil if it is not text (a
// named key, or alt+key), otherwise its runes without control characters, so
// a pasted line break does not end up in the value.
func typedRunes(msg tea.KeyMsg) []rune {
	if msg.Alt {
		return nil
	}
	switch msg.Type {
	case tea.KeySpace:
		return []rune{' '}
	case tea.KeyRunes:
		return slices.DeleteFunc(slices.Clone(msg.Runes), unicode.IsControl)
	}
	return nil
}

func (m inputModel) View() string {
	if m.quitting {
		return ""
	}

	// Styles
	inputFieldStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(Theme.Primary).
		Padding(0, 1).
		Width(min(50, calcBoxWidth(m.width)-6)) // the box's padding, its own border

	placeholderStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted)

	helpStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted)

	// Input field
	shown := m.value
	if m.config.Password {
		shown = []rune(strings.Repeat("•", len(m.value)))
	}

	var displayValue string
	if len(shown) == 0 && m.config.Placeholder != "" {
		displayValue = placeholderStyle.Render(m.config.Placeholder)
	} else {
		// Show cursor
		if m.cursor < len(shown) {
			displayValue = string(shown[:m.cursor]) + cursorMark + string(shown[m.cursor+1:])
		} else {
			displayValue = string(shown) + cursorMark
		}
	}

	// Create a box with the content left-aligned inside
	boxStyle := createBoxStyle(calcBoxWidth(m.width), m.height)
	description := m.config.Description
	box := func() string {
		return boxStyle.Render(viewHead(m.config.Title, description) + inputFieldStyle.Render(strings.ReplaceAll(displayValue, cursorMark, "█")) +
			helpStyle.Render("\n\nenter: confirm • esc: cancel"))
	}
	height := m.height
	if height <= 0 {
		height = 24 // not known
	}
	over := func() int { return lipgloss.Height(box()) - height }
	if over() > 0 {
		boxStyle = boxStyle.Padding(0, 2)
	}
	if over() > 0 { // the field shows the lines around the cursor
		displayValue = wrapText(displayValue, inputFieldStyle.GetWidth()-inputFieldStyle.GetHorizontalPadding())
		displayValue = aroundCursor(displayValue, max(strings.Count(displayValue, "\n")+1-over(), 3))
	}
	if over() > 0 && description != "" {
		description = wrapStyled(description, boxStyle.GetWidth()-boxStyle.GetHorizontalPadding())
		description = shorten(description, over(), true) // the help goes first, and what is wrong with the value stays
	}
	if n := over(); n > 0 {
		displayValue = aroundCursor(displayValue, max(strings.Count(displayValue, "\n")+1-n, 1))
	}

	return centerWithFooter(box(), m.width, m.height)
}

// cursorMark stands for the cursor in a value: a character for private use, which
// is as wide as the cursor.
const cursorMark = "\ue000"

// aroundCursor keeps so many lines of a field's value: those at the cursor, with
// … where there are more.
func aroundCursor(value string, keep int) string {
	lines := strings.Split(value, "\n")
	if keep >= len(lines) {
		return value
	}
	at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, cursorMark) })
	start := min(max(at-keep/2, 0), len(lines)-keep)
	shown := slices.Clone(lines[start : start+keep])
	if start > 0 && at != start {
		shown[0] = "…"
	}
	if end := start + keep; end < len(lines) && at != end-1 {
		shown[keep-1] = "…"
	}
	return strings.Join(shown, "\n")
}

// RunInput runs a full-screen input dialog.
// Returns the entered value and whether it was confirmed (not cancelled).
func RunInput(cfg InputConfig) (string, bool, error) {
	m := newInputModel(cfg)
	p := newProgram(m)

	finalModel, err := p.Run()
	if err != nil {
		return "", false, err
	}

	result := finalModel.(inputModel)
	if !result.done { // cancelled, or ended by a signal
		return "", false, nil
	}
	return string(result.value), true, nil
}

// SelectConfig configures a selection menu (alias for MenuConfig).
type SelectConfig = MenuConfig

// SelectOption is an alias for MenuOption.
type SelectOption = MenuOption

// RunSelect runs a full-screen selection menu (alias for RunMenu).
func RunSelect(cfg SelectConfig) (string, error) {
	return RunMenu(cfg)
}

// ListConfig configures a full-screen list display.
type ListConfig struct {
	Title       string
	Description string
	Items       []string
	EmptyText   string // Text to show when list is empty
}

// listModel is the bubbletea model for full-screen list display.
type listModel struct {
	config   ListConfig
	scroll   int // Scroll offset for long lists
	width    int
	height   int
	quitting bool
}

func newListModel(cfg ListConfig) listModel {
	if cfg.EmptyText == "" {
		cfg.EmptyText = "No items to display."
	}
	return listModel{
		config: cfg,
	}
}

func (m listModel) Init() tea.Cmd {
	return nil
}

func (m listModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc", "enter", " ":
			m.quitting = true
			return m, tea.Quit
		case "up", "k":
			if m.scroll > 0 {
				m.scroll--
			}
		case "down", "j":
			maxScroll := m.maxScroll()
			if m.scroll < maxScroll {
				m.scroll++
			}
		case "home":
			m.scroll = 0
		case "end":
			m.scroll = m.maxScroll()
		case "pgup":
			m.scroll = max(m.scroll-m.visibleLineCount(len(m.lines())), 0)
		case "pgdown":
			m.scroll = min(m.scroll+m.visibleLineCount(len(m.lines())), m.maxScroll())
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.scroll = min(m.scroll, m.maxScroll())
	}
	return m, nil
}

func (m listModel) maxScroll() int {
	n := len(m.lines())
	return max(n-m.visibleLineCount(n), 0)
}

// visibleLineCount is how many of n lines are shown at once.
func (m listModel) visibleLineCount(n int) int {
	return scrollRoom(n, viewHead(m.config.Title, m.config.Description), m.help(true), m.width, m.height)
}

// lines are the items as shown, long ones wrapped.
func (m listModel) lines() []string {
	itemStyle := lipgloss.NewStyle().Foreground(Theme.Text)
	var lines []string
	for _, item := range m.config.Items {
		item = wrapIndented(itemStyle, item, calcBoxWidth(m.width)-8, 4)
		lines = append(lines, strings.Split("  • "+item, "\n")...)
	}
	return lines
}

func (m listModel) help(scrolls bool) string {
	help := "\nenter/q/esc: close"
	if scrolls {
		help = "\n↑/↓: scroll • enter/q/esc: close"
	}
	return lipgloss.NewStyle().Foreground(Theme.Muted).Render(help)
}

func (m listModel) View() string {
	if m.quitting {
		return ""
	}

	lines := m.lines()
	visible := m.visibleLineCount(len(lines))
	content := viewHead(m.config.Title, m.config.Description)
	if len(lines) == 0 {
		content += lipgloss.NewStyle().Foreground(Theme.Muted).Italic(true).Render(m.config.EmptyText) + "\n"
	} else {
		content += scrolledLines(lines, m.scroll, visible, "  ")
	}
	content += m.help(len(lines) > visible)

	// Create a box with the content left-aligned inside
	box := createBoxStyle(calcBoxWidth(m.width), m.height).Render(content)

	return centerWithFooter(box, m.width, m.height)
}

// ShowList displays a full-screen list and waits for user to dismiss it.
func ShowList(cfg ListConfig) error {
	m := newListModel(cfg)
	p := newProgram(m)

	_, err := p.Run()
	return err
}

// App represents a full-screen TUI application.
type App struct {
	Title     string
	Version   string
	BuildTime string
	Banner    string
}

// AppScreen represents a screen in the app.
type AppScreen interface {
	Run() (next string, err error)
}

// AppMessage is used for displaying messages.
type AppMessage struct {
	Type    string // "success", "error", "warning", "info"
	Message string
}

// ShowMessage displays a message and waits for any key.
func ShowMessage(msg AppMessage) error {
	_, err := RunMenu(messageMenu(msg))
	return err
}

// messageMenu returns the menu that shows the message.
func messageMenu(msg AppMessage) MenuConfig {
	style := lipgloss.NewStyle()
	switch msg.Type {
	case "success":
		style = style.Foreground(Theme.Success)
	case "error":
		style = style.Foreground(Theme.Error)
	case "warning":
		style = style.Foreground(Theme.Warning)
	default:
		style = style.Foreground(Theme.Info)
	}

	return MenuConfig{
		Title:   style.Render(msg.Message),
		Options: []MenuOption{{Label: "OK", Value: "ok"}},
		message: true,
	}
}

// ProgressConfig configures a progress display.
type ProgressConfig struct {
	Title   string
	Message string
}

// progressModel displays progress in full-screen.
type progressModel struct {
	config ProgressConfig
	width  int
	height int
	done   bool
	doneCh chan struct{}
}

func (m progressModel) Init() tea.Cmd {
	return m.waitForDone
}

func (m progressModel) waitForDone() tea.Msg {
	<-m.doneCh
	return struct{}{}
}

func (m progressModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case struct{}:
		m.done = true
		return m, tea.Quit
	}
	return m, nil
}

func (m progressModel) View() string {
	var b strings.Builder

	titleStyle := lipgloss.NewStyle().
		Foreground(Theme.Primary).
		Bold(true)

	msgStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted)

	if m.config.Title != "" {
		b.WriteString(titleStyle.Render(m.config.Title))
		b.WriteString("\n\n")
	}

	b.WriteString(msgStyle.Render(m.config.Message))
	b.WriteString(" ")
	b.WriteString(spinner())

	content := b.String()

	return centerWithFooter(content, m.width, m.height)
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
var spinnerIdx = 0

func spinner() string {
	s := spinnerFrames[spinnerIdx%len(spinnerFrames)]
	spinnerIdx++
	return s
}

// Progress represents a running progress indicator.
type Progress struct {
	program *tea.Program
	doneCh  chan struct{}
}

// StartProgress starts a full-screen progress indicator.
func StartProgress(cfg ProgressConfig) *Progress {
	doneCh := make(chan struct{})
	m := progressModel{
		config: cfg,
		doneCh: doneCh,
	}
	p := newProgram(m)

	go func() {
		p.Run()
	}()

	return &Progress{
		program: p,
		doneCh:  doneCh,
	}
}

// Done stops the progress indicator.
func (p *Progress) Done() {
	close(p.doneCh)
}

// Update updates the progress message.
func (p *Progress) Update(msg string) {
	// Note: This is a simplified implementation
	// For real updates, we'd need custom messages
	fmt.Print(msg)
}

// InfoSection represents a section in the info view.
type InfoSection struct {
	Title string    // Section title (optional)
	Rows  []InfoRow // Key-value rows
}

// InfoRow represents a single row in an info section.
type InfoRow struct {
	Key     string
	Value   string
	Columns []string // If set, renders as aligned columns (ignores Key/Value)
}

// InfoConfig configures a full-screen info display.
type InfoConfig struct {
	Title       string
	Description string
	Sections    []InfoSection
	CopyText    string // If set, pressing 'c' copies this text to clipboard via OSC52
}

// infoModel is the bubbletea model for full-screen info display.
type infoModel struct {
	config   InfoConfig
	scroll   int
	width    int
	height   int
	quitting bool
	copied   bool
}

func newInfoModel(cfg InfoConfig) infoModel {
	return infoModel{
		config: cfg,
	}
}

func (m infoModel) Init() tea.Cmd {
	return nil
}

func (m infoModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc", "enter", " ":
			m.quitting = true
			return m, tea.Quit
		case "c":
			if m.config.CopyText != "" {
				// Write OSC52 to stderr so it reaches the terminal
				// (bubbletea captures stdout for rendering)
				termenv.NewOutput(os.Stderr).Copy(m.config.CopyText)
				m.copied = true
			}
		case "up", "k":
			if m.scroll > 0 {
				m.scroll--
			}
		case "down", "j":
			maxScroll := m.maxScroll()
			if m.scroll < maxScroll {
				m.scroll++
			}
		case "home":
			m.scroll = 0
		case "end":
			m.scroll = m.maxScroll()
		case "pgup":
			m.scroll = max(m.scroll-m.visibleLineCount(len(m.lines())), 0)
		case "pgdown":
			m.scroll = min(m.scroll+m.visibleLineCount(len(m.lines())), m.maxScroll())
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.scroll = min(m.scroll, m.maxScroll())
	}
	return m, nil
}

func (m infoModel) maxScroll() int {
	n := len(m.lines())
	return max(n-m.visibleLineCount(n), 0)
}

// visibleLineCount is how many of n lines are shown at once.
func (m infoModel) visibleLineCount(n int) int {
	return scrollRoom(n, viewHead(m.config.Title, m.config.Description), m.help(true), m.width, m.height)
}

// lines are the sections as shown, long rows wrapped.
func (m infoModel) lines() []string {
	sectionTitleStyle := lipgloss.NewStyle().
		Foreground(Theme.Warning).
		Bold(true)

	keyStyle := lipgloss.NewStyle().
		Foreground(Theme.Muted)

	valueStyle := lipgloss.NewStyle().
		Foreground(Theme.Primary)

	// Content width for wrapping; the box has room for an indent of 2 more
	contentWidth := calcBoxWidth(m.width) - 6

	var lines []string
	for i, section := range m.config.Sections {
		if i > 0 {
			lines = append(lines, "") // Spacing between sections
		}
		if section.Title != "" {
			lines = append(lines, sectionTitleStyle.Render(section.Title))
		}

		// Calculate column widths for rows with Columns
		var colWidths []int
		for _, row := range section.Rows {
			for j, col := range row.Columns {
				if j == len(colWidths) {
					colWidths = append(colWidths, 0)
				}
				colWidths[j] = max(colWidths[j], lipgloss.Width(col))
			}
		}

		for _, row := range section.Rows {
			prefix, value, indent, width := "", row.Value, 0, contentWidth
			if len(row.Columns) > 0 {
				value = ""
				for j, col := range row.Columns {
					value += col
					// Last column doesn't need padding
					if j < len(row.Columns)-1 {
						value += strings.Repeat(" ", colWidths[j]-lipgloss.Width(col)+2)
					}
				}
				indent = 2
			} else if row.Key != "" {
				prefix = keyStyle.Render(row.Key + ": ")
				indent = lipgloss.Width(prefix)
				width -= indent
				// Too narrow beside the key, or it would break a word, such
				// as a key that the user wants to copy.
				if width < 10 && lipgloss.Width(value) > width || longestWord(value) > width {
					prefix += "\n  "
					indent, width = 2, contentWidth
				}
			}
			value = wrapIndented(valueStyle, value, width, indent)
			lines = append(lines, strings.Split(prefix+value, "\n")...)
		}
	}
	return lines
}

func (m infoModel) help(scrolls bool) string {
	helpStyle := lipgloss.NewStyle().Foreground(Theme.Muted)
	var helpParts []string
	if scrolls {
		helpParts = append(helpParts, helpStyle.Render("↑/↓: scroll"))
	}
	if m.config.CopyText != "" {
		if m.copied {
			copiedStyle := lipgloss.NewStyle().Foreground(Theme.Success)
			helpParts = append(helpParts, copiedStyle.Render("Copied!"))
		} else {
			helpParts = append(helpParts, helpStyle.Render("c: copy"))
		}
	}
	helpParts = append(helpParts, helpStyle.Render("enter/q/esc: close"))
	return "\n" + strings.Join(helpParts, helpStyle.Render(" • "))
}

func (m infoModel) View() string {
	if m.quitting {
		return ""
	}

	lines := m.lines()
	visible := m.visibleLineCount(len(lines))
	content := viewHead(m.config.Title, m.config.Description) +
		scrolledLines(lines, m.scroll, visible, "") +
		m.help(len(lines) > visible)

	// Create a box with the content left-aligned inside
	box := createBoxStyle(calcBoxWidth(m.width), m.height).Render(content)

	return centerWithFooter(box, m.width, m.height)
}

// ShowInfo displays a full-screen info view and waits for user to dismiss it.
func ShowInfo(cfg InfoConfig) error {
	m := newInfoModel(cfg)
	p := newProgram(m)

	_, err := p.Run()
	return err
}

// ProgressLineType indicates the type of progress line.
type ProgressLineType int

const (
	ProgressLineText ProgressLineType = iota
	ProgressLineInfo
	ProgressLineStatus
	ProgressLineSuccess
	ProgressLineWarning
	ProgressLineError
)

// ProgressLine represents a single line in the progress view.
type ProgressLine struct {
	Type    ProgressLineType
	Message string
}

// progressViewMsg is sent to update the progress view.
type progressViewMsg struct {
	line *ProgressLine
	done bool
}

// progressViewModel is the bubbletea model for progress view using viewport.
type progressViewModel struct {
	title    string
	lines    []ProgressLine
	done     bool
	width    int
	height   int
	vpWidth  int // viewport width for text wrapping
	quitting bool
	// askedToClose: a key to close it was pressed before the work was done.
	askedToClose bool
	msgCh        chan progressViewMsg
	viewport     viewport.Model
	ready        bool
}

func newProgressViewModel(title string, msgCh chan progressViewMsg) progressViewModel {
	return progressViewModel{
		title: title,
		msgCh: msgCh,
	}
}

func (m progressViewModel) Init() tea.Cmd {
	return m.waitForMsg
}

func (m progressViewModel) waitForMsg() tea.Msg {
	msg := <-m.msgCh
	return msg
}

// wrapText wraps s at words, and inside a word that is longer than width.
// ansi.Wrap alone leaves some lines too long after spaces, and it does not
// count tabs, which lipgloss draws as four spaces.
func wrapText(s string, width int) string {
	s = strings.ReplaceAll(s, "\t", "    ")
	return ansi.Hardwrap(ansi.Wrap(s, width, ""), width, true)
}

// longestWord returns the width of the longest word of s.
func longestWord(s string) int {
	longest := 0
	for _, word := range strings.Fields(s) {
		longest = max(longest, lipgloss.Width(word))
	}
	return longest
}

// renderLine renders a single progress line with appropriate styling.
func (m progressViewModel) renderLine(line ProgressLine) string {
	textStyle := lipgloss.NewStyle().Foreground(Theme.Text)
	infoStyle := lipgloss.NewStyle().Foreground(Theme.Info)
	statusStyle := lipgloss.NewStyle().Foreground(Theme.Success)
	successStyle := lipgloss.NewStyle().Foreground(Theme.Success).Bold(true)
	warningStyle := lipgloss.NewStyle().Foreground(Theme.Warning)
	errorStyle := lipgloss.NewStyle().Foreground(Theme.Error)

	// Icon prefix is 2 chars wide (icon + space)
	const iconWidth = 2

	// wrapWithIcon wraps the message and prepends icon to first line, indents rest
	wrapWithIcon := func(icon string, msg string, style lipgloss.Style) string {
		if m.vpWidth <= iconWidth {
			return style.Render(icon + " " + msg)
		}
		wrapped := wrapText(msg, m.vpWidth-iconWidth)
		lines := strings.Split(wrapped, "\n")
		for i, l := range lines {
			if i == 0 {
				lines[i] = style.Render(icon + " " + l)
			} else {
				lines[i] = style.Render("  " + l) // indent continuation lines
			}
		}
		return strings.Join(lines, "\n")
	}

	switch line.Type {
	case ProgressLineInfo:
		return wrapWithIcon("ℹ", line.Message, infoStyle)
	case ProgressLineStatus:
		return wrapWithIcon("✓", line.Message, statusStyle)
	case ProgressLineSuccess:
		return wrapWithIcon("✓", line.Message, successStyle)
	case ProgressLineWarning:
		return wrapWithIcon("⚠", line.Message, warningStyle)
	case ProgressLineError:
		return wrapWithIcon("✗", line.Message, errorStyle)
	default:
		if line.Message != "" {
			if m.vpWidth > 0 {
				wrapped := wrapText(line.Message, m.vpWidth)
				return textStyle.Render(wrapped)
			}
			return textStyle.Render(line.Message)
		}
		return ""
	}
}

// updateViewportContent updates the viewport with the current lines. With
// follow, it shows the last ones.
func (m *progressViewModel) updateViewportContent(follow bool) {
	var lines []string
	for _, line := range m.lines {
		lines = append(lines, m.renderLine(line))
	}
	content := strings.Join(lines, "\n")
	m.viewport.SetContent(content)

	// Leave no gap in a window that was made larger
	if follow || m.viewport.PastBottom() {
		m.viewport.GotoBottom()
	}
}

func (m progressViewModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	follow := m.viewport.AtBottom() // else the user has scrolled up
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc", "enter", " ":
			if m.done {
				m.quitting = true
				return m, tea.Quit
			}
			m.askedToClose = true
		case "home", "g":
			m.viewport.GotoTop()
		case "end", "G":
			m.viewport.GotoBottom()
		}

		// The viewport handles the other keys
		m.viewport, cmd = m.viewport.Update(msg)
		cmds = append(cmds, cmd)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		// Calculate viewport dimensions
		boxWidth := calcBoxWidth(m.width)

		// Viewport height (leave space for title, help, borders, padding, footer)
		vpHeight := 15
		if isShort(m.height) {
			vpHeight = max(m.height-8, 1)
		} else if m.height > 0 {
			vpHeight = min(m.height-12, 25)
		}

		// Viewport width (box - padding - scrollbar and the space before it)
		vpWidth := boxWidth - 6
		m.vpWidth = vpWidth

		if !m.ready {
			m.viewport = viewport.New(vpWidth, vpHeight)
			m.viewport.MouseWheelEnabled = true
			m.viewport.MouseWheelDelta = 3
			m.ready = true
			m.updateViewportContent(follow)
		} else {
			m.viewport.Width = vpWidth
			m.viewport.Height = vpHeight
			m.updateViewportContent(follow) // re-wrap text for new width
		}

	case progressViewMsg:
		if msg.done {
			m.done = true
			return m, nil
		}
		if msg.line != nil {
			m.lines = append(m.lines, *msg.line)
			if m.ready {
				m.updateViewportContent(follow)
			}
		}
		return m, m.waitForMsg
	}

	return m, tea.Batch(cmds...)
}

// renderScrollbar renders a scrollbar based on viewport scroll position.
func (m progressViewModel) renderScrollbar() string {
	if !m.ready || m.viewport.TotalLineCount() <= m.viewport.Height {
		return ""
	}

	trackStyle := lipgloss.NewStyle().Foreground(Theme.ScrollTrack)
	thumbStyle := lipgloss.NewStyle().Foreground(Theme.Primary)

	height := m.viewport.Height
	totalLines := m.viewport.TotalLineCount()
	visibleLines := m.viewport.Height

	// Calculate thumb size (clamped between 1 and height)
	thumbSize := min(max(height*visibleLines/totalLines, 1), height)

	// Calculate thumb position
	scrollPercent := m.viewport.ScrollPercent()
	thumbPos := int(float64(height-thumbSize) * scrollPercent)

	var sb strings.Builder
	for i := range height {
		if i >= thumbPos && i < thumbPos+thumbSize {
			sb.WriteString(thumbStyle.Render("█"))
		} else {
			sb.WriteString(trackStyle.Render("│"))
		}
		if i < height-1 {
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

func (m progressViewModel) View() string {
	if m.quitting {
		return ""
	}

	titleStyle := lipgloss.NewStyle().Foreground(Theme.Primary).Bold(true)
	helpStyle := lipgloss.NewStyle().Foreground(Theme.Muted)

	// Calculate box dimensions
	boxWidth := calcBoxWidth(m.width)

	var b strings.Builder

	// Title
	if m.title != "" {
		b.WriteString(titleStyle.Render(m.title))
		b.WriteString("\n\n")
	}

	// Viewport content with scrollbar
	if m.ready {
		hasScrollbar := m.viewport.TotalLineCount() > m.viewport.Height
		if hasScrollbar {
			scrollbar := m.renderScrollbar()
			content := lipgloss.JoinHorizontal(lipgloss.Top, m.viewport.View(), " ", scrollbar)
			b.WriteString(content)
		} else {
			b.WriteString(m.viewport.View())
		}
	}

	// Help text
	b.WriteString("\n\n")
	if m.done {
		hasScrollbar := m.ready && m.viewport.TotalLineCount() > m.viewport.Height
		if hasScrollbar {
			b.WriteString(helpStyle.Render("↑/↓: scroll • enter/q/esc: close"))
		} else {
			b.WriteString(helpStyle.Render("enter/q/esc: close"))
		}
	} else {
		help := "..."
		if m.askedToClose {
			help = "Still working, please wait. This can't be cancelled."
		}
		b.WriteString(helpStyle.Render(help))
	}

	// Create a box with fixed dimensions
	box := createBoxStyle(boxWidth, m.height).Render(b.String())

	return centerWithFooter(box, m.width, m.height)
}

// ProgressView manages a real-time progress display.
type ProgressView struct {
	program *tea.Program
	msgCh   chan progressViewMsg
	doneCh  chan struct{}
}

// NewProgressView creates and starts a new progress view.
func NewProgressView(title string) *ProgressView {
	msgCh := make(chan progressViewMsg, 100)
	doneCh := make(chan struct{})
	m := newProgressViewModel(title, msgCh)
	p := newProgram(m)

	pv := &ProgressView{
		program: p,
		msgCh:   msgCh,
		doneCh:  doneCh,
	}

	go func() {
		p.Run()
		close(doneCh)
	}()

	return pv
}

// AddLine adds a line to the progress view.
func (pv *ProgressView) AddLine(lineType ProgressLineType, message string) {
	pv.send(progressViewMsg{
		line: &ProgressLine{Type: lineType, Message: message},
	})
}

// send drops the message if the view is closed, as after a signal that ends the
// program: nobody would take it, and the work goes on.
func (pv *ProgressView) send(msg progressViewMsg) {
	select {
	case pv.msgCh <- msg:
	case <-pv.doneCh:
	}
}

// AddText adds a plain text line.
func (pv *ProgressView) AddText(message string) {
	pv.AddLine(ProgressLineText, message)
}

// AddInfo adds an info line.
func (pv *ProgressView) AddInfo(message string) {
	pv.AddLine(ProgressLineInfo, message)
}

// AddStatus adds a status line (checkmark).
func (pv *ProgressView) AddStatus(message string) {
	pv.AddLine(ProgressLineStatus, message)
}

// AddSuccess adds a success line.
func (pv *ProgressView) AddSuccess(message string) {
	pv.AddLine(ProgressLineSuccess, message)
}

// AddWarning adds a warning line.
func (pv *ProgressView) AddWarning(message string) {
	pv.AddLine(ProgressLineWarning, message)
}

// AddError adds an error line.
func (pv *ProgressView) AddError(message string) {
	pv.AddLine(ProgressLineError, message)
}

// Done signals completion and waits for user to dismiss.
func (pv *ProgressView) Done() {
	pv.send(progressViewMsg{done: true})
	<-pv.doneCh
}

// Dismiss closes the progress view immediately without waiting for user input.
func (pv *ProgressView) Dismiss() {
	pv.program.Quit()
	<-pv.doneCh
}

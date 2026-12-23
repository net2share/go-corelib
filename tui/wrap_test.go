package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestWrapTextLosesNothing(t *testing.T) {
	join := func(s string) string { return strings.Join(strings.Fields(s), "") }
	for _, s := range []string{
		"dnstt-server[12]: pubkey " + strings.Repeat("0123456789abcdef", 4),
		"systemd[1]: Failed to start dnstm-log-one.service - dnstm tunnel: x",
		strings.Repeat("x", 300),
		strings.Repeat("日本", 40),
	} {
		for _, w := range []int{20, 52, 80, 110} {
			got := wrapText(s, w)
			if join(got) != join(s) {
				t.Errorf("width %d: %q became %q", w, s, got)
			}
			for _, l := range strings.Split(got, "\n") {
				if lipgloss.Width(l) > w {
					t.Errorf("width %d: %q is wider", w, l)
				}
			}
		}
	}
	if s := "short\n\n  text"; wrapText(s, 80) != s {
		t.Errorf("changed text that fits: %q", wrapText(s, 80))
	}
}

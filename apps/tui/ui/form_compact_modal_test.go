package ui

import (
	"errors"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"strings"
	"testing"
)

func TestCompactFormModalPreservesErrorAndDismissal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := NewAppModel("")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 45, Height: 16})
	m = next.(AppModel)
	m.state = stateForm
	m.form.loading = false
	m.form.errPopupShow = true
	m.form.err = errors.New("project and summary fields are required")
	view := m.View()
	if got := lipgloss.Height(view); got > 16 {
		t.Fatalf("modal increased total screen height: %d", got)
	}
	if !strings.Contains(stripAnsi(view), "Esc Dismiss") ||
		!strings.Contains(stripAnsi(view), "required") {
		t.Fatalf("compact modal concealed content or dismissal action: %q", stripAnsi(view))
	}
}

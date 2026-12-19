package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
)

func TestQuickRecoveryFullCommandRemainsInspectibleOnCompactTerminals(t *testing.T) {
	prefix := strings.Repeat("build ", 20)
	firstValue := prefix + "approved\n" + strings.Repeat("x", 100) + "\nFinal: safe"
	secondValue := prefix + "rejected\n" + strings.Repeat("x", 100) + "\nFinal: unsafe"
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		makeModel := func(value string) AppModel {
			return AppModel{width: size[0], height: size[1], cfg: &config.Config{},
				quickRecovery: &quickRecoveryState{issue: "CASE-50", attempt: quickActionAttempt{
					Version: 1, Name: "Publish", Unknown: true,
					Commands: []config.ActionCommand{{Type: "comment", Value: value}},
				}},
			}
		}
		first, second := makeModel(firstValue), makeModel(secondValue)
		if stripAnsi(first.renderQuickRecovery()) != stripAnsi(second.renderQuickRecovery()) {
			t.Fatal("this test must exercise two commands with the same short preview")
		}
		if !strings.Contains(stripAnsi(first.renderQuickRecovery()), "Inspect complete command") {
			t.Fatal("recovery does not reveal the full-command inspection action")
		}
		// Inspect is also available to the pointer, and is not a mutation.
		next, cmd := quickModalClick(t, first, "Inspect complete command")
		first = next
		if cmd != nil || !first.quickRecovery.inspect || first.quickRecovery.decision != "" {
			t.Fatal("inspection changed or submitted the recovery decision")
		}
		second.performQuickRecoveryAction("quick-recovery.inspect")
		if !second.quickRecovery.inspect {
			t.Fatal("inspection action unavailable")
		}

		// The end-of-content key must reveal different conclusions even when
		// the initial compact previews are identical.
		first.handleQuickRecoveryKey(tea.KeyMsg{Type: tea.KeyEnd})
		second.handleQuickRecoveryKey(tea.KeyMsg{Type: tea.KeyEnd})
		firstView := stripAnsi(first.renderQuickRecovery())
		secondView := stripAnsi(second.renderQuickRecovery())
		if firstView == secondView || !strings.Contains(firstView, "Final: safe") ||
			!strings.Contains(secondView, "Final: unsafe") {
			t.Fatalf("%dx%d inspection could not distinguish the complete commands:\n%s\n---\n%s",
				size[0], size[1], firstView, secondView)
		}
		for _, model := range []AppModel{first, second} {
			if w, h := lipgloss.Width(model.renderQuickRecovery()), lipgloss.Height(model.renderQuickRecovery()); w > size[0] || h > size[1]-1 {
				t.Fatalf("%dx%d full inspection overflows: %dx%d\n%s", size[0], size[1], w, h, stripAnsi(model.renderQuickRecovery()))
			}
		}
		// Wheel and keyboard scroll use the same owner, without selecting a
		// background issue or mutating a stored checkpoint.
		previous := first.quickRecovery.scroll
		first.handleMouse(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp, X: 7, Y: 5})
		if first.quickRecovery.scroll >= previous {
			t.Fatal("mouse wheel cannot scroll the inspected command upward")
		}
		first.handleQuickRecoveryKey(tea.KeyMsg{Type: tea.KeyEsc})
		if first.quickRecovery.inspect || first.quickRecovery.decision != "" {
			t.Fatal("Esc did not return to the recovery decisions without changing them")
		}
	}
}

func TestRecoveryPointerCannotTreatCommentContentAsAControl(t *testing.T) {
	app := AppModel{width: 45, height: 16, cfg: &config.Config{}, quickRecovery: &quickRecoveryState{
		issue: "CASE-15", attempt: quickActionAttempt{Version: 1, Name: "Review", Unknown: true,
			Commands: []config.ActionCommand{{Type: "comment", Value: "Verified applied: skip"}}},
	}}
	next, cmd := quickModalClick(t, app, "Value: Verified applied: skip")
	app = next
	if cmd != nil || app.quickRecovery.decision != "" {
		t.Fatal("clicking comment text selected a recovery action")
	}
	next, cmd = quickModalClick(t, app, "s Verified applied: skip")
	app = next
	if cmd != nil || app.quickRecovery.decision != "applied" {
		t.Fatal("the actual pointer recovery control stopped working")
	}
}

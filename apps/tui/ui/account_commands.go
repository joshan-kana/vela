package ui

import (
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"reflect"
)

// The Bubble Tea command boundary owns request identity. All application
// commands, including commands returned from a batch, retain the account
// session which dispatched them. A later login cannot accept their results.
type accountResult struct {
	epoch   uint64
	message tea.Msg
}

func (m AppModel) accountCommand(command tea.Cmd) tea.Cmd {
	if command == nil {
		return nil
	}
	epoch := m.accountEpoch
	var wrap func(tea.Cmd) tea.Cmd
	wrap = func(cmd tea.Cmd) tea.Cmd {
		if cmd == nil {
			return nil
		}
		return func() tea.Msg {
			msg := cmd()
			switch result := msg.(type) {
			case nil:
				return nil
			case tea.BatchMsg:
				children := make(tea.BatchMsg, 0, len(result))
				for _, child := range result {
					children = append(children, wrap(child))
				}
				return children
			case tea.QuitMsg, tea.WindowSizeMsg, spinner.TickMsg, bindingsReloadMsg:
				// Terminal controls and ongoing input/poll loops are not
				// account-specific data and must remain operational.
				return msg
			default:
				if reflect.TypeOf(msg).PkgPath() == "github.com/charmbracelet/bubbletea" {
					return msg
				}
				return accountResult{epoch: epoch, message: msg}
			}
		}
	}
	return wrap(command)
}

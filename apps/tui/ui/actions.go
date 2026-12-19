package ui

import (
	"errors"
	"fmt"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"reflect"
	"strings"
	"sync"

	"github.com/joshan-kana/vela/apps/tui/statefile"
)

// runActionFinishedMsg is sent when a background action template completes in the issues list.
type actionFinishedMsg struct {
	generation uint64
	err        error
}

func parseActionValues(cmd config.ActionCommand) []string {
	if len(cmd.Values) > 0 {
		return append([]string(nil), cmd.Values...)
	}
	if cmd.Value == "" {
		return []string{}
	}
	parts := strings.Split(cmd.Value, ",")
	var values []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			values = append(values, part)
		}
	}
	return values
}

// One process must never dispatch two simultaneous writes for the same
// account and issue. The disk checkpoint also protects process restarts.
var quickActionMu sync.Mutex

type quickActionAttempt struct {
	revision  string
	Version   int                    `json:"version"`
	AttemptID string                 `json:"attempt_id,omitempty"`
	Name      string                 `json:"name"`
	Commands  []config.ActionCommand `json:"commands"`
	Next      int                    `json:"next"`
	Unknown   bool                   `json:"outcome_unknown"`
}

func readQuickAction(client *ytcli.Client, issue string) (quickActionAttempt, bool, error) {
	if client == nil || client.AccountStorageKey() == "" || issue == "" {
		return quickActionAttempt{}, false, fmt.Errorf("cannot identify the quick action account or issue")
	}
	var a quickActionAttempt
	exists, revision, err := loadDraftVersion(client.AccountStorageKey(), "quick-action", issue, &a)
	a.revision = revision
	if err != nil {
		return a, exists, err
	}
	if exists && (a.Version != 1 || len(a.Commands) == 0 || a.Next < 0 || a.Next > len(a.Commands)) {
		return a, true, fmt.Errorf("stored quick action has unsupported or invalid recovery data")
	}
	return a, exists, nil
}

func writeQuickAction(client *ytcli.Client, issue string, a *quickActionAttempt) error {
	return saveDraftVersion(client.AccountStorageKey(), "quick-action", issue, a, &a.revision)
}

func clearQuickAction(client *ytcli.Client, issue string, a *quickActionAttempt) error {
	return deleteDraftVersion(client.AccountStorageKey(), "quick-action", issue, &a.revision)
}

func executeAction(client *ytcli.Client, issueID string, action config.ActionConfig) error {
	quickActionMu.Lock()
	defer quickActionMu.Unlock()
	if client == nil || client.AccountStorageKey() == "" || issueID == "" {
		return errors.New("cannot identify quick-action account or issue")
	}
	operation, err := draftPath(client.AccountStorageKey(), "quick-action-operation", issueID)
	if err != nil {
		return err
	}
	return statefile.WithLock(operation, true, func() error {
		return executeActionLocked(client, issueID, action)
	})
}

func executeActionLocked(client *ytcli.Client, issueID string, action config.ActionConfig) error {
	if err := config.ValidateActionCommands(action); err != nil {
		return err
	}
	if _, exists, err := readQuickAction(client, issueID); err != nil {
		return err
	} else if exists {
		return fmt.Errorf("an unfinished quick action already exists for %s; use the recovery action before another write", issueID)
	}
	id, err := newWriteID()
	if err != nil {
		return err
	}
	a := quickActionAttempt{Version: 1, AttemptID: id, Name: action.Name, Commands: append([]config.ActionCommand(nil), action.Commands...)}
	return continueQuickAction(client, issueID, a)
}

// Every command's intent is durably recorded BEFORE its request. A crash,
// timeout or lost acknowledgement can never cause an automatic replay.
func continueQuickAction(client *ytcli.Client, issueID string, a quickActionAttempt) error {
	for a.Next < len(a.Commands) {
		a.Unknown = true
		if err := writeQuickAction(client, issueID, &a); err != nil {
			return fmt.Errorf("cannot save quick-action recovery checkpoint: %w", err)
		}
		cmd := a.Commands[a.Next]
		if err := executeActionCommand(client, issueID, cmd); err != nil {
			if ytcli.DefinitelyRejected(err) {
				a.Unknown = false
				if saveErr := writeQuickAction(client, issueID, &a); saveErr != nil {
					return fmt.Errorf("could not record the definite refusal: %w", errors.Join(err, saveErr))
				}
			}
			return fmt.Errorf("quick action %q stopped at step %d of %d: %w", a.Name, a.Next+1, len(a.Commands), err)
		}
		a.Next++
		a.Unknown = false
		if err := writeQuickAction(client, issueID, &a); err != nil {
			return fmt.Errorf("quick action step completed but checkpoint could not be saved; inspect YouTrack before recovery: %w", err)
		}
	}
	if err := clearQuickAction(client, issueID, &a); err != nil {
		return fmt.Errorf("quick action completed but its recovery checkpoint could not be cleared: %w", err)
	}
	return nil
}

// A recovery decision is explicit: skip a verified completed command,
// retry one verified not applied, or discard the unfinished remainder locally.
func resolveQuickAction(client *ytcli.Client, issueID, decision string, expected quickActionAttempt) error {
	quickActionMu.Lock()
	defer quickActionMu.Unlock()
	if client == nil || client.AccountStorageKey() == "" || issueID == "" {
		return errors.New("cannot identify quick-action account or issue")
	}
	operation, err := draftPath(client.AccountStorageKey(), "quick-action-operation", issueID)
	if err != nil {
		return err
	}
	return statefile.WithLock(operation, true, func() error {
		return resolveQuickActionLocked(client, issueID, decision, expected)
	})
}

func resolveQuickActionLocked(client *ytcli.Client, issueID, decision string, expected quickActionAttempt) error {
	a, exists, err := readQuickAction(client, issueID)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("no unfinished quick action for %s", issueID)
	}
	if !reflect.DeepEqual(a, expected) {
		return fmt.Errorf("quick action changed since recovery was opened; reopen and verify the current step")
	}
	if decision == "retry" || decision == "applied" {
		next := a.Next
		if decision == "applied" && next < len(a.Commands) {
			next++
		}
		if next < len(a.Commands) {
			if err := config.ValidateActionCommands(config.ActionConfig{Name: a.Name, Commands: a.Commands[next:]}); err != nil {
				return fmt.Errorf("cannot resume invalid saved quick action; inspect or discard its remaining steps: %w", err)
			}
		}
	}
	switch decision {
	case "discard":
		return clearQuickAction(client, issueID, &a)
	case "applied":
		if a.Next < len(a.Commands) {
			a.Next++
		}
		a.Unknown = false
		if err := writeQuickAction(client, issueID, &a); err != nil {
			return err
		}
	case "retry":
		// The user has checked that the current step was not applied.
		a.Unknown = false
		if err := writeQuickAction(client, issueID, &a); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown quick-action recovery decision")
	}
	return continueQuickAction(client, issueID, a)
}

func executeActionCommand(client *ytcli.Client, issueID string, cmd config.ActionCommand) error {
	switch strings.ToLower(cmd.Type) {
	case config.ActionUpdateField:
		if strings.EqualFold(cmd.Field, "state") {
			if err := client.UpdateIssueState(issueID, cmd.Value); err != nil {
				return fmt.Errorf("failed to update state to %q: %w", cmd.Value, err)
			}
		} else {
			if err := client.UpdateIssueCustomField(issueID, cmd.Field, cmd.Value); err != nil {
				return fmt.Errorf("failed to update field %q to %q: %w", cmd.Field, cmd.Value, err)
			}
		}
	case config.ActionComment:
		if err := client.AddComment(issueID, cmd.Value); err != nil {
			return fmt.Errorf("failed to add comment %q: %w", cmd.Value, err)
		}
	case config.ActionAssign:
		if err := client.AssignIssue(issueID, cmd.Value); err != nil {
			return fmt.Errorf("failed to assign to %q: %w", cmd.Value, err)
		}
	case config.ActionUpdateBoard:
		values := parseActionValues(cmd)
		if err := client.UpdateIssueBoards(issueID, values); err != nil {
			return fmt.Errorf("failed to update boards: %w", err)
		}
	default:
		return fmt.Errorf("unknown action command type %q", cmd.Type)
	}
	return nil
}

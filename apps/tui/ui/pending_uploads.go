package ui

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

var errUnsupportedDraftVersion = errors.New("pending attachment draft uses an unsupported version")

// Remove only the uploads that completed. Names can repeat in one selection,
// so a successful upload must consume one matching entry, not every match.
func remainingImages(images []SelectedFile, uploaded []string) []SelectedFile {
	counts := map[string]int{}
	for _, name := range uploaded {
		counts[name]++
	}
	pending := make([]SelectedFile, 0, len(images))
	for _, image := range images {
		if counts[image.Name] > 0 {
			counts[image.Name]--
			continue
		}
		pending = append(pending, image)
	}
	return pending
}

type pendingAttachments struct {
	Version int            `json:"version"`
	Images  []SelectedFile `json:"images"`
}

func savePendingAttachments(client *ytcli.Client, issue string, images []SelectedFile, revision *string) error {
	if client == nil || client.AccountStorageKey() == "" || issue == "" || revision == nil {
		return errors.New("cannot identify the pending attachment owner")
	}
	server := client.AccountStorageKey()
	if len(images) == 0 {
		return deleteDraftVersion(server, "pending-uploads", issue, revision)
	}
	return saveDraftVersion(server, "pending-uploads", issue,
		pendingAttachments{Version: 1, Images: images}, revision)
}

func readPendingAttachments(client *ytcli.Client, issue string) ([]SelectedFile, error) {
	images, _, err := readPendingAttachmentsVersion(client, issue)
	return images, err
}

func readPendingAttachmentsVersion(client *ytcli.Client, issue string) ([]SelectedFile, string, error) {
	if client == nil || client.AccountStorageKey() == "" || issue == "" {
		return nil, "", errors.New("cannot identify account for pending uploads")
	}
	var saved pendingAttachments
	exists, revision, err := loadDraftVersion(client.AccountStorageKey(), "pending-uploads", issue, &saved)
	if err != nil {
		return nil, "", err
	}
	if !exists {
		return nil, revision, nil
	}
	if saved.Version != 1 {
		return nil, revision, errUnsupportedDraftVersion
	}
	return saved.Images, revision, nil
}

// An attachment POST is not idempotent. This marker must be persisted
// before sending it and cleared only after an acknowledged result or a
// definite server rejection. It covers interrupted form, comment and retry
// uploads, including process crashes.
type attachmentIntent struct {
	AttemptID string `json:"attempt_id,omitempty"`
	Version   int    `json:"version"`
	Filename  string `json:"filename"`
	Digest    string `json:"digest"`
}

var errAttachmentOutcomeUnknown = errors.New("an attachment upload may already have succeeded; check the issue's attachments, then acknowledge with u before retrying")

func readAttachmentIntent(client *ytcli.Client, issue string) (attachmentIntent, bool, error) {
	if client == nil || client.AccountStorageKey() == "" || issue == "" {
		return attachmentIntent{}, false, errors.New("cannot identify account for attachment recovery")
	}
	var attempt attachmentIntent
	exists, err := loadDraft(client.AccountStorageKey(), "attachment-attempt", issue, &attempt)
	if err != nil {
		return attempt, false, err
	}
	if exists && attempt.Version != 1 {
		return attempt, true, errUnsupportedDraftVersion
	}
	return attempt, exists, nil
}

func clearAttachmentIntent(client *ytcli.Client, issue string, expectedIDs ...string) error {
	if client == nil || client.AccountStorageKey() == "" || issue == "" {
		return errors.New("cannot identify account for attachment recovery")
	}
	expected := ""
	if len(expectedIDs) > 0 {
		expected = expectedIDs[0]
	}
	return deleteDraftMatchingAttempt(client.AccountStorageKey(), "attachment-attempt", issue, expected)
}

func uploadSelectedFiles(client *ytcli.Client, issueID string, images []SelectedFile) ([]string, error) {
	uploaded := make([]string, 0, len(images))
	if len(images) == 0 {
		return uploaded, nil
	}
	if _, pending, err := readAttachmentIntent(client, issueID); err != nil {
		return uploaded, fmt.Errorf("cannot check previous attachment outcome: %w", err)
	} else if pending {
		return uploaded, errAttachmentOutcomeUnknown
	}
	for _, image := range images {
		content := image.Bytes
		if image.Path != "" {
			data, err := os.ReadFile(image.Path)
			if err != nil {
				return uploaded, fmt.Errorf("cannot read %s: %w", image.Name, err)
			}
			content = data
		}
		digest := sha256.Sum256(content)
		id, err := newWriteID()
		if err != nil {
			return uploaded, err
		}
		intent := attachmentIntent{Version: 1, AttemptID: id, Filename: image.Name, Digest: fmt.Sprintf("%x", digest)}
		if err := saveDraftOnlyIfAbsent(client.AccountStorageKey(), "attachment-attempt", issueID, intent); err != nil {
			return uploaded, fmt.Errorf("cannot preserve upload recovery state for %s: %w", image.Name, err)
		}
		err = client.UploadAttachment(issueID, image.Name, content)
		if err != nil {
			if ytcli.DefinitelyRejected(err) {
				if clearErr := clearAttachmentIntent(client, issueID, intent.AttemptID); clearErr != nil {
					return uploaded, fmt.Errorf("cannot clear rejected upload recovery state: %w", clearErr)
				}
			}
			return uploaded, fmt.Errorf("cannot upload %s: %w", image.Name, err)
		}
		uploaded = append(uploaded, image.Name)
		if err := clearAttachmentIntent(client, issueID, intent.AttemptID); err != nil {
			return uploaded, fmt.Errorf("attachment uploaded but cannot clear recovery state: %w", err)
		}
	}
	return uploaded, nil
}

func (m *detailModel) loadPendingUploads() {
	if m.issue == nil || m.issue.IDReadable == "" {
		return
	}
	pending, revision, err := readPendingAttachmentsVersion(m.client, m.issue.IDReadable)
	if err != nil {
		m.pendingUploadError = err.Error()
		return
	}
	m.pendingUploads = pending
	m.pendingUploadsRevision = revision
	m.pendingUploadError = ""
	intent, uncertain, intentErr := readAttachmentIntent(m.client, m.issue.IDReadable)
	m.attachmentIntentID = intent.AttemptID
	m.attachmentUnknown = uncertain || intentErr != nil
	if intentErr != nil {
		m.pendingUploadError = intentErr.Error()
	}
	if m.attachmentUnknown {
		m.statusMessage = "Upload unknown · Check attachments · " + m.modalHint("detail.attachmentRecover") + " Ack"
		return
	}
	if len(pending) > 0 {
		m.statusMessage = fmt.Sprintf("%d unfinished attachments · U Retry", len(pending))
	}
}

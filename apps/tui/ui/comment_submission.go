package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

// A partially successful upload is reported precisely so retrying a failed
// comment never uploads the same attachment twice.
type detailRequest struct {
	key     string
	version uint64
	server  string
}

func (m detailModel) requestIdentity() detailRequest {
	request := detailRequest{key: m.issueKey, version: m.requestVersion}
	if m.client != nil {
		request.server = m.client.GetConfiguredBaseURL()
	}
	return request
}

func submitCommentCmd(client *ytcli.Client, issueID, commentID, text string, images []SelectedFile, request detailRequest) tea.Cmd {
	return func() tea.Msg {
		uploaded, uploadErr := uploadSelectedFiles(client, issueID, images)
		if uploadErr != nil {
			return detailActionFinishedMsg{requestKey: request.key, requestVersion: request.version, requestServer: request.server, err: uploadErr, comment: true, uploaded: uploaded}
		}
		var err error
		if commentID != "" {
			err = client.UpdateComment(issueID, commentID, text)
		} else {
			err = client.AddComment(issueID, text)
		}
		return detailActionFinishedMsg{requestKey: request.key, requestVersion: request.version, requestServer: request.server, err: err, comment: true, commentAttempted: true, uploaded: uploaded}
	}
}

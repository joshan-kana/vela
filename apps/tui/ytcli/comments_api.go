package ytcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

func (c *Client) AddComment(id string, text string) error {
	c = c.Snapshot()
	if text == "" {
		return errors.New("comment text cannot be empty")
	}
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues/" + escapePathSegment(id) + "/comments"

	payload := map[string]string{
		"text": text,
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := c.newRequest("POST", apiURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return err
	}

	if statusCode != http.StatusOK && statusCode != http.StatusCreated {
		return parseAPIError(statusCode, body)
	}
	return nil
}

// UpdateComment updates an existing comment on an issue.
func (c *Client) UpdateComment(issueID string, commentID string, text string) error {
	c = c.Snapshot()
	if text == "" {
		return errors.New("comment text cannot be empty")
	}
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues/" + escapePathSegment(issueID) + "/comments/" + escapePathSegment(commentID)

	payload := map[string]string{
		"text": text,
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := c.newRequest("POST", apiURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return err
	}

	if statusCode != http.StatusOK && statusCode != http.StatusCreated {
		return parseAPIError(statusCode, body)
	}
	return nil
}

// UpdateIssueState moves an issue to a new state.

func (c *Client) ListComments(id string) ([]Comment, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues/" + escapePathSegment(id) + "/comments?fields=id,text,created,author(login,fullName,email)"

	req, err := c.newRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}

	if statusCode != http.StatusOK {
		return nil, parseAPIError(statusCode, body)
	}

	var comments []Comment
	if err := json.Unmarshal(body, &comments); err != nil {
		return nil, err
	}
	return comments, nil
}

// ListActivities lists activities for a specific issue.
// AddWorkItem adds a work item (time tracking entry) to an issue.

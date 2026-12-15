package ytcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// UpdateIssueField changes only the selected custom field. It does not send
// an older summary, description, assignee or unrelated custom fields back
// to YouTrack. The current issue revision is checked before the write.
func (c *Client) UpdateIssueField(id string, expectedUpdated int64, field SelectedField) error {
	c = c.Snapshot()
	if id == "" || field.Name == "" {
		return errors.New("missing issue or field")
	}
	current, err := c.GetIssue(id)
	if err != nil {
		return err
	}
	if expectedUpdated != 0 && current.Updated != expectedUpdated {
		return fmt.Errorf("issue %s was updated elsewhere; refresh it before changing %s", id, field.Name)
	}
	payload, err := json.Marshal(map[string]any{"customFields": []any{selectedFieldPayload(field)}})
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/api/issues/" + url.PathEscape(id)
	req, err := c.newRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	response, status, err := c.doRequest(req)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusNoContent {
		return parseAPIError(status, response)
	}
	return nil
}

package ytcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ListProjectWorkItemTypes reports only types enabled for this YouTrack
// project, rather than the global catalogue or a configuration guess.
func (c *Client) ListProjectWorkItemTypes(projectID string) ([]WorkItemType, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}
	if projectID == "" {
		return nil, errors.New("missing project ID")
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/api/admin/projects/" + url.PathEscape(projectID) + "/timeTrackingSettings/workItemTypes"
	const pageSize = 100
	var items []WorkItemType
	seen := map[string]bool{}
	for offset := 0; ; offset += pageSize {
		params := url.Values{}
		params.Set("fields", "id,name")
		params.Set("$top", strconv.Itoa(pageSize))
		params.Set("$skip", strconv.Itoa(offset))
		req, err := c.newRequest(http.MethodGet, endpoint+"?"+params.Encode(), nil)
		if err != nil {
			return nil, err
		}
		data, status, err := c.doRequest(req)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, parseAPIError(status, data)
		}
		var page []WorkItemType
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, err
		}
		for _, item := range page {
			if seen[item.ID] {
				return nil, fmt.Errorf("work item type pagination repeated %q", item.ID)
			}
			seen[item.ID] = true
			items = append(items, item)
		}
		if len(page) < pageSize {
			break
		}
	}
	return items, nil
}

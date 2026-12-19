package ytcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type ActivityPage struct {
	Activities   []ActivityItem `json:"activities"`
	BeforeCursor string         `json:"beforeCursor"`
	AfterCursor  string         `json:"afterCursor"`
	HasBefore    bool           `json:"hasBefore"`
	HasAfter     bool           `json:"hasAfter"`
}

func (p ActivityPage) NextCursor(reverse bool) (string, bool) {
	if reverse {
		return p.BeforeCursor, p.HasBefore && p.BeforeCursor != ""
	}
	return p.AfterCursor, p.HasAfter && p.AfterCursor != ""
}

// ListActivityPage follows YouTrack's cursor protocol, not offset pagination.
// The server chooses stable cursor positions even while activity is added.
func (c *Client) ListActivityPage(issueID string, categories []string, cursor string, reverse bool) (ActivityPage, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return ActivityPage{}, errors.New("missing YouTrack connection URL or token")
	}
	if len(categories) == 0 {
		return ActivityPage{}, nil
	}
	params := url.Values{}
	params.Set("fields", "afterCursor,beforeCursor,hasAfter,hasBefore,reverse,activities(id,$type,timestamp,author(login,fullName,email),added(id,text,duration(presentation),vcsRevision,name,displayName,url),removed(id,text,name,displayName),field(name))")
	params.Set("categories", strings.Join(categories, ","))
	params.Set("$top", "30")
	if reverse {
		params.Set("reverse", "true")
	} else {
		params.Set("reverse", "false")
	}
	if cursor != "" {
		params.Set("cursor", cursor)
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/api/issues/" + url.PathEscape(issueID) + "/activitiesPage?" + params.Encode()
	request, err := c.newRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return ActivityPage{}, err
	}
	body, status, err := c.doRequest(request)
	if err != nil {
		return ActivityPage{}, err
	}
	if status != http.StatusOK {
		return ActivityPage{}, parseAPIError(status, body)
	}
	var page ActivityPage
	if err := json.Unmarshal(body, &page); err != nil {
		return ActivityPage{}, fmt.Errorf("decode activity page: %w", err)
	}
	return page, nil
}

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

// SavedSearch is a query maintained by YouTrack, not a locally duplicated filter.
type SavedSearch struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Query string `json:"query"`
}

func (c *Client) ListSavedSearches() ([]SavedSearch, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/api/savedQueries"
	const pageSize = 100
	seen := make(map[string]bool)
	var searches []SavedSearch
	for offset := 0; ; offset += pageSize {
		params := url.Values{}
		params.Set("fields", "id,name,query")
		params.Set("$top", strconv.Itoa(pageSize))
		params.Set("$skip", strconv.Itoa(offset))
		req, err := c.newRequest(http.MethodGet, endpoint+"?"+params.Encode(), nil)
		if err != nil {
			return nil, err
		}
		body, status, err := c.doRequest(req)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, parseAPIError(status, body)
		}
		var page []SavedSearch
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, err
		}
		for _, item := range page {
			if seen[item.ID] {
				return nil, fmt.Errorf("YouTrack saved-search pagination repeated entry %q at offset %d", item.ID, offset)
			}
			seen[item.ID] = true
			searches = append(searches, item)
		}
		if len(page) < pageSize {
			break
		}
	}
	return searches, nil
}

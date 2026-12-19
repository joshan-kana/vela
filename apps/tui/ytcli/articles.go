package ytcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type Article struct {
	ID            string   `json:"id"`
	IDReadable    string   `json:"idReadable"`
	Summary       string   `json:"summary"`
	Content       string   `json:"content"`
	HasChildren   bool     `json:"hasChildren"`
	Updated       int64    `json:"updated"`
	Project       *Project `json:"project"`
	ParentArticle *struct {
		ID         string `json:"id"`
		IDReadable string `json:"idReadable"`
		Summary    string `json:"summary"`
	} `json:"parentArticle"`
}

func (c *Client) ListArticles() ([]Article, error) {
	c = c.Snapshot()
	if !c.HasCredentials() {
		return nil, errors.New("missing YouTrack credentials")
	}
	const pageSize = 100
	seen := map[string]bool{}
	var articles []Article
	for offset := 0; ; offset += pageSize {
		params := url.Values{}
		params.Set("fields", "id,idReadable,summary,hasChildren,updated,project(id,name,shortName),parentArticle(id,idReadable,summary)")
		params.Set("$top", strconv.Itoa(pageSize))
		params.Set("$skip", strconv.Itoa(offset))
		endpoint := strings.TrimRight(c.baseURL, "/") + "/api/articles?" + params.Encode()
		req, err := c.newRequest(http.MethodGet, endpoint, nil)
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
		var page []Article
		if err = json.Unmarshal(data, &page); err != nil {
			return nil, err
		}
		for _, item := range page {
			if seen[item.ID] {
				return nil, fmt.Errorf("article pagination repeated id %q", item.ID)
			}
			seen[item.ID] = true
			articles = append(articles, item)
		}
		if len(page) < pageSize {
			return articles, nil
		}
	}
}

func (c *Client) GetArticle(id string) (*Article, error) {
	c = c.Snapshot()
	if !c.HasCredentials() {
		return nil, errors.New("missing YouTrack credentials")
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/api/articles/" + url.PathEscape(id) + "?fields=id,idReadable,summary,content,updated,hasChildren,project(id,name,shortName),parentArticle(id,idReadable,summary)"
	req, err := c.newRequest(http.MethodGet, endpoint, nil)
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
	var article Article
	if err = json.Unmarshal(data, &article); err != nil {
		return nil, err
	}
	return &article, nil
}

func (c *Client) UpdateArticle(id string, updated int64, summary, content string) error {
	c = c.Snapshot()
	if !c.HasCredentials() {
		return errors.New("missing YouTrack credentials")
	}
	current, err := c.GetArticle(id)
	if err != nil {
		return err
	}
	if updated != 0 && current.Updated != updated {
		return fmt.Errorf("article %s changed elsewhere; refresh before editing", id)
	}
	payload, err := json.Marshal(map[string]string{"summary": summary, "content": content})
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/api/articles/" + url.PathEscape(id)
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

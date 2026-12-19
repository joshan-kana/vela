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

// ListIssues gets issues with optional query, limit and skip pagination.
func (c *Client) ListIssues(projectID string, query string, limit int, skip int) ([]Issue, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	var parts []string
	if projectID != "" {
		parts = append(parts, "project: "+projectID)
	}
	if query != "" {
		parts = append(parts, query)
	}
	fullQuery := strings.Join(parts, " ")

	params := url.Values{}
	params.Set("fields", "id,idReadable,summary,description,resolved,project(id,name,shortName),customFields(id,name,value(id,name,fullName,login,presentation,text),$type),comments(id,text,created,author(login,fullName,email)),reporter(login,fullName,email),created,updated,updater(login,fullName,email)")
	if fullQuery != "" {
		params.Set("query", fullQuery)
	}
	if limit > 0 {
		params.Set("$top", fmt.Sprintf("%d", limit))
	}
	if skip > 0 {
		params.Set("$skip", fmt.Sprintf("%d", skip))
	}

	apiURL := fmt.Sprintf("%sapi/issues?%s", baseURL, params.Encode())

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

	var issues []Issue
	if err := json.Unmarshal(body, &issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// ListIssueSummaries fetches the fields required for tables without downloading
// descriptions or comments for every row. Detail views fetch those on demand.
func (c *Client) ListIssueSummaries(projectID, query string, limit, skip int) ([]Issue, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}
	parts := []string{}
	if projectID != "" {
		parts = append(parts, "project: "+projectID)
	}
	if query != "" {
		parts = append(parts, query)
	}
	params := url.Values{}
	params.Set("fields", "id,idReadable,summary,resolved,project(id,name,shortName),customFields(id,name,value(id,name,fullName,login,presentation,text),$type),reporter(login,fullName,email),created,updated")
	if len(parts) > 0 {
		params.Set("query", strings.Join(parts, " "))
	}
	if limit > 0 {
		params.Set("$top", strconv.Itoa(limit))
	}
	if skip > 0 {
		params.Set("$skip", strconv.Itoa(skip))
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/api/issues?" + params.Encode()
	req, err := c.newRequest(http.MethodGet, endpoint, nil)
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
	var result []Issue
	if err = json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// SearchIssues performs a generic search.
func (c *Client) SearchIssues(query string) ([]Issue, error) {
	c = c.Snapshot()
	if query == "" {
		return nil, errors.New("search query cannot be empty")
	}
	return c.ListIssues("", query, 100, 0)
}

// GetIssue fetches details of a single issue.
func (c *Client) GetIssue(id string) (*Issue, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	params := url.Values{}
	params.Set("fields", "id,idReadable,summary,description,resolved,project(id,name,shortName),customFields(id,name,value(id,name,fullName,login,presentation,text),$type),comments(id,text,created,author(login,fullName,email)),reporter(login,fullName,email),links(id,direction,linkType(name,localizedName,sourceToTarget,localizedSourceToTarget,targetToSource,localizedTargetToSource),issues(id,idReadable,summary,resolved,customFields(name,value(name),$type))),parent(id,issues(id,idReadable,summary,resolved)),subtasks(id,issues(id,idReadable,summary,resolved)),attachments(id,name,url,size),created,updated,updater(login,fullName,email)")
	apiURL := fmt.Sprintf("%sapi/issues/%s?%s", baseURL, escapePathSegment(id), params.Encode())

	req, err := c.newRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}

	if statusCode == http.StatusNotFound {
		return nil, fmt.Errorf("issue %s not found", id)
	}

	if statusCode != http.StatusOK {
		return nil, parseAPIError(statusCode, body)
	}

	var issue Issue
	if err := json.Unmarshal(body, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// DownloadAttachment downloads an attachment to a local path.
func (c *Client) UpdateIssueState(id string, state string) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	// 1. Fetch details to discover State field name and bundle type
	apiURL := baseURL + "api/issues/" + escapePathSegment(id) + "?fields=customFields(id,name,value($type,name),$type)"

	req, err := c.newRequest("GET", apiURL, nil)
	if err != nil {
		return err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return err
	}

	if statusCode != http.StatusOK {
		return parseAPIError(statusCode, body)
	}

	var issueData struct {
		CustomFields []struct {
			ID    string      `json:"id"`
			Name  string      `json:"name"`
			Type  string      `json:"$type"`
			Value interface{} `json:"value"`
		} `json:"customFields"`
	}

	if err := json.Unmarshal(body, &issueData); err != nil {
		return err
	}

	stateFieldName := ""
	fieldType := ""
	bundleType := ""

	for _, cf := range issueData.CustomFields {
		if cf.Type == "StateIssueCustomField" {
			stateFieldName = cf.Name
			fieldType = cf.Type
			if fieldType == "StateIssueCustomField" {
				bundleType = "StateBundleElement"
			} else {
				bundleType = "EnumBundleElement"
			}
			if valMap, ok := cf.Value.(map[string]interface{}); ok {
				if t, ok := valMap["$type"].(string); ok && t != "" {
					bundleType = t
				}
			}
			break
		}
	}

	if stateFieldName == "" {
		return errors.New("issue does not have an editable state field")
	}

	// 2. Perform updating request
	postURL := baseURL + "api/issues/" + escapePathSegment(id) + "?fields=id"

	payload := map[string]interface{}{
		"$type": "Issue",
		"customFields": []map[string]interface{}{
			{
				"$type": fieldType,
				"name":  stateFieldName,
				"value": map[string]interface{}{
					"$type": bundleType,
					"name":  state,
				},
			},
		},
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	postReq, err := c.newRequest("POST", postURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return err
	}

	postBody, postStatusCode, err := c.doRequest(postReq)
	if err != nil {
		return err
	}

	if postStatusCode != http.StatusOK && postStatusCode != http.StatusNoContent {
		return parseAPIError(postStatusCode, postBody)
	}

	return nil
}

// GetCurrentUserLogin retrieves the login username of the currently authenticated user.
func (c *Client) GetCurrentUserLogin() (string, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return "", errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/users/me?fields=login"

	req, err := c.newRequest("GET", apiURL, nil)
	if err != nil {
		return "", err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return "", err
	}

	if statusCode != http.StatusOK {
		return "", parseAPIError(statusCode, body)
	}

	var userData struct {
		Login string `json:"login"`
	}

	if err := json.Unmarshal(body, &userData); err != nil {
		return "", err
	}

	if userData.Login == "" {
		return "", errors.New("received empty login for current user")
	}

	return userData.Login, nil
}

// normalizeAssignee preserves exact YouTrack logins rather than guessing
// them from display names.
func (c *Client) normalizeAssignee(assignee string) string {
	assignee = strings.TrimSpace(assignee)
	switch strings.ToLower(assignee) {
	case "unassigned", "unassign", "none", "-":
		return ""
	}
	return assignee
}

// AssignIssue assigns an issue to a user.
func (c *Client) AssignIssue(id string, assignee string) error {
	c = c.Snapshot()
	assignee = c.normalizeAssignee(assignee)
	if assignee == "me" {
		if resolved, err := c.GetCurrentUserLogin(); err == nil {
			assignee = resolved
		}
	}

	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues/" + escapePathSegment(id)

	var payload map[string]interface{}
	if assignee == "" {
		payload = map[string]interface{}{
			"customFields": []map[string]interface{}{
				{
					"name":  "Assignee",
					"$type": "SingleUserIssueCustomField",
					"value": nil,
				},
			},
		}
	} else {
		payload = map[string]interface{}{
			"customFields": []map[string]interface{}{
				{
					"name":  "Assignee",
					"$type": "SingleUserIssueCustomField",
					"value": map[string]interface{}{
						"login": assignee,
					},
				},
			},
		}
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

	if statusCode != http.StatusOK && statusCode != http.StatusNoContent {
		return parseAPIError(statusCode, body)
	}
	return nil
}

// getProjectIDByShortName maps shortName (e.g. "TEST") to its DB ID.
func (c *Client) getProjectIDByShortName(shortName string) (string, error) {
	c = c.Snapshot()
	projects, err := c.ListProjects()
	if err != nil {
		return "", err
	}
	for _, p := range projects {
		if strings.EqualFold(p.ShortName, shortName) {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("project with short name %s not found", shortName)
}

// CreateIssue creates a new issue and returns its readable ID.
func (c *Client) CreateIssue(projectID, summary, description, priority, issueType, assignee string, fields ...SelectedField) (string, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return "", errors.New("missing YouTrack connection URL or token")
	}

	projID, err := c.getProjectIDByShortName(projectID)
	if err != nil {
		return "", err
	}

	var customFields []map[string]interface{}

	if priority != "" {
		customFields = append(customFields, map[string]interface{}{
			"name":  "Priority",
			"$type": "SingleEnumIssueCustomField",
			"value": map[string]interface{}{
				"name": priority,
			},
		})
	}

	if issueType != "" {
		customFields = append(customFields, map[string]interface{}{
			"name":  "Type",
			"$type": "SingleEnumIssueCustomField",
			"value": map[string]interface{}{
				"name": issueType,
			},
		})
	}

	assignee = c.normalizeAssignee(assignee)
	if assignee == "me" {
		if resolved, err := c.GetCurrentUserLogin(); err == nil {
			assignee = resolved
		}
	}
	if assignee != "" {
		customFields = append(customFields, map[string]interface{}{
			"name":  "Assignee",
			"$type": "SingleUserIssueCustomField",
			"value": map[string]interface{}{
				"login": assignee,
			},
		})
	}

	for _, field := range fields {
		customFields = append(customFields, selectedFieldPayload(field))
	}

	payload := map[string]interface{}{
		"summary":     summary,
		"description": description,
		"project": map[string]interface{}{
			"id": projID,
		},
	}
	if len(customFields) > 0 {
		payload["customFields"] = customFields
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues?fields=id,idReadable"

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := c.newRequest("POST", apiURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return "", err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return "", err
	}

	if statusCode != http.StatusOK && statusCode != http.StatusCreated {
		return "", parseAPIError(statusCode, body)
	}

	var created struct {
		ID         string `json:"id"`
		IDReadable string `json:"idReadable"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		return "", err
	}

	if created.IDReadable != "" {
		return created.IDReadable, nil
	}
	return created.ID, nil
}

// IssueChanges represents fields explicitly modified in an issue editor.
// A nil pointer leaves a field untouched; a pointer to an empty string clears it.
type IssueChanges struct {
	ExpectedUpdated int64
	Summary         *string
	Description     *string
	Assignee        string
	Fields          []SelectedField
}

// UpdateIssueChanges sends only edited values after checking for an intervening
// YouTrack update. It does not replay fields from an old detail snapshot.
func (c *Client) UpdateIssueChanges(id string, changes IssueChanges) error {
	c = c.Snapshot()
	current, err := c.GetIssue(id)
	if err != nil {
		return err
	}
	if changes.ExpectedUpdated != 0 && current.Updated != changes.ExpectedUpdated {
		return fmt.Errorf("issue %s changed elsewhere while editing; preserve your draft and refresh before saving", id)
	}
	payload := map[string]interface{}{}
	if changes.Summary != nil {
		payload["summary"] = *changes.Summary
	}
	if changes.Description != nil {
		payload["description"] = *changes.Description
	}
	return c.updateIssuePayload(id, payload, "", "", changes.Assignee, changes.Fields...)
}

// UpdateIssue updates an existing issue's details.
func (c *Client) UpdateIssue(id, summary, description, priority, issueType, assignee string, fields ...SelectedField) error {
	c = c.Snapshot()
	return c.updateIssuePayload(id, map[string]interface{}{"summary": summary, "description": description}, priority, issueType, assignee, fields...)
}

func (c *Client) updateIssuePayload(id string, payload map[string]interface{}, priority, issueType, assignee string, fields ...SelectedField) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	var customFields []map[string]interface{}

	if priority != "" {
		customFields = append(customFields, map[string]interface{}{
			"name":  "Priority",
			"$type": "SingleEnumIssueCustomField",
			"value": map[string]interface{}{
				"name": priority,
			},
		})
	}

	if issueType != "" {
		customFields = append(customFields, map[string]interface{}{
			"name":  "Type",
			"$type": "SingleEnumIssueCustomField",
			"value": map[string]interface{}{
				"name": issueType,
			},
		})
	}

	// An omitted assignee is not an instruction to clear an existing one.
	// Explicit unassignment remains possible with the existing keywords.
	if strings.TrimSpace(assignee) != "" {
		assignee = c.normalizeAssignee(assignee)
		if assignee == "me" {
			if resolved, err := c.GetCurrentUserLogin(); err == nil {
				assignee = resolved
			}
		}
		var value interface{}
		if assignee != "" {
			value = map[string]interface{}{"login": assignee}
		}
		customFields = append(customFields, map[string]interface{}{
			"name": "Assignee", "$type": "SingleUserIssueCustomField", "value": value,
		})
	}

	for _, field := range fields {
		customFields = append(customFields, selectedFieldPayload(field))
	}

	if len(customFields) > 0 {
		payload["customFields"] = customFields
	}

	if len(payload) == 0 {
		return nil
	}
	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues/" + escapePathSegment(id)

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

	if statusCode != http.StatusOK && statusCode != http.StatusNoContent {
		return parseAPIError(statusCode, body)
	}

	return nil
}

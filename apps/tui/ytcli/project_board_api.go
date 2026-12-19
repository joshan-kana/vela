package ytcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ListProjects lists YouTrack projects.
func (c *Client) ListProjects() ([]Project, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/admin/projects?fields=id,name,shortName,description"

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

	var projects []Project
	if err := json.Unmarshal(body, &projects); err != nil {
		return nil, err
	}
	return projects, nil
}

// ListAgiles lists YouTrack agile boards.
func (c *Client) ListAgiles() ([]Agile, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/agiles?fields=id,name"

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

	var agiles []Agile
	if err := json.Unmarshal(body, &agiles); err != nil {
		return nil, err
	}
	return agiles, nil
}

// ListSprints lists sprints for a specific agile board.
func (c *Client) ListSprints(agileID string) ([]Sprint, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + fmt.Sprintf("api/agiles/%s/sprints?fields=id,name,start,finish,archived&$top=200", escapePathSegment(agileID))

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

	var sprints []Sprint
	if err := json.Unmarshal(body, &sprints); err != nil {
		return nil, err
	}
	return sprints, nil
}

// GetIssueSprints returns agile sprints the issue belongs to.
func (c *Client) GetIssueSprints(issueID string) ([]Sprint, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	apiURL := baseURL + "api/issues/" + escapePathSegment(issueID) + "/sprints?fields=id,name,archived,agile(id,name)&$top=100"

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

	var sprints []Sprint
	if err := json.Unmarshal(body, &sprints); err != nil {
		return nil, err
	}
	return sprints, nil
}

// UpdateIssueSprints sets agile sprint membership for an issue on the given board.
func (c *Client) UpdateIssueSprints(issueID, agileID string, sprintNames []string) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}
	if agileID == "" {
		return errors.New("agile board not found for this project")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	issueInternalID, err := c.getIssueInternalID(issueID)
	if err != nil {
		return err
	}

	allSprints, err := c.ListSprints(agileID)
	if err != nil {
		return err
	}
	nameToID := make(map[string]string, len(allSprints))
	boardSprintIDs := make(map[string]struct{}, len(allSprints))
	for _, sprint := range allSprints {
		if sprint.Name != "" {
			nameToID[sprint.Name] = sprint.ID
		}
		if sprint.ID != "" {
			boardSprintIDs[sprint.ID] = struct{}{}
		}
	}

	currentSprints, err := c.GetIssueSprints(issueID)
	if err != nil {
		return err
	}
	currentByName := make(map[string]string, len(currentSprints))
	for _, sprint := range currentSprints {
		if sprint.Name == "" || !sprintOnAgileBoard(sprint, agileID, boardSprintIDs) {
			continue
		}
		currentByName[sprint.Name] = sprint.ID
	}

	desired := make(map[string]struct{}, len(sprintNames))
	for _, name := range sprintNames {
		if name != "" {
			desired[name] = struct{}{}
		}
	}

	for name, sprintID := range currentByName {
		if _, keep := desired[name]; keep {
			continue
		}
		delURL := fmt.Sprintf("%sapi/agiles/%s/sprints/%s/issues/%s", baseURL, escapePathSegment(agileID), escapePathSegment(sprintID), escapePathSegment(issueInternalID))
		delReq, err := c.newRequest(http.MethodDelete, delURL, nil)
		if err != nil {
			return err
		}
		delBody, delStatus, err := c.doRequest(delReq)
		if err != nil {
			return err
		}
		if delStatus == http.StatusNotFound {
			continue
		}
		if delStatus != http.StatusOK && delStatus != http.StatusNoContent {
			return parseAPIError(delStatus, delBody)
		}
	}

	for name := range desired {
		if _, exists := currentByName[name]; exists {
			continue
		}
		sprintID, ok := nameToID[name]
		if !ok {
			return fmt.Errorf("sprint %q not found on agile board", name)
		}
		payload := map[string]interface{}{
			"id":    issueInternalID,
			"$type": "Issue",
		}
		payloadBytes, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		addURL := fmt.Sprintf("%sapi/agiles/%s/sprints/%s/issues", baseURL, escapePathSegment(agileID), escapePathSegment(sprintID))
		addReq, err := c.newRequest(http.MethodPost, addURL, bytes.NewBuffer(payloadBytes))
		if err != nil {
			return err
		}
		addBody, addStatus, err := c.doRequest(addReq)
		if err != nil {
			return err
		}
		if addStatus != http.StatusOK && addStatus != http.StatusNoContent {
			return parseAPIError(addStatus, addBody)
		}
	}

	return nil
}

// UpdateIssueBoards replaces the issue's board/sprint assignments with sprintNames.
// Empty sprintNames clears all assignments. Agile sprint API or custom field API is
// chosen automatically based on project configuration.
func (c *Client) UpdateIssueBoards(issueID string, sprintNames []string) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	issue, err := c.GetIssue(issueID)
	if err != nil {
		return err
	}
	if issue == nil || issue.Project == nil {
		return fmt.Errorf("issue %s has no project", issueID)
	}

	projectID := issue.Project.ID
	projectShortName := issue.Project.ShortName
	info, err := c.GetBoardsFieldInfoForIssue(issueID, projectID, projectShortName)
	if err != nil {
		return err
	}
	if info == nil || (info.FieldName == "" && info.AgileID == "") {
		return fmt.Errorf("boards field not found for issue %s", issueID)
	}

	if info.UsesAgileSprints {
		agileID := info.AgileID
		if !optionsContainAll(info.Options, sprintNames) {
			if better, err := c.getBoardsFieldInfoFromAgile(projectID, projectShortName, sprintNames...); err == nil && better != nil && better.AgileID != "" {
				agileID = better.AgileID
			}
		}
		return c.UpdateIssueSprints(issueID, agileID, sprintNames)
	}
	return c.UpdateIssueCustomFieldSet(issueID, info.FieldName, sprintNames, info.Options...)
}

func sprintOnAgileBoard(sprint Sprint, agileID string, boardSprintIDs map[string]struct{}) bool {
	if agileID == "" {
		return true
	}
	if sprint.Agile != nil && sprint.Agile.ID != "" {
		return sprint.Agile.ID == agileID
	}
	if sprint.ID == "" {
		return false
	}
	_, ok := boardSprintIDs[sprint.ID]
	return ok
}

func optionsContainAll(options, names []string) bool {
	if len(names) == 0 {
		return true
	}
	have := make(map[string]struct{}, len(options))
	for _, opt := range options {
		have[opt] = struct{}{}
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, ok := have[name]; !ok {
			return false
		}
	}
	return true
}

func (c *Client) getIssueInternalID(issueID string) (string, error) {
	c = c.Snapshot()
	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues/" + escapePathSegment(issueID) + "?fields=id"
	req, err := c.newRequest(http.MethodGet, apiURL, nil)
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
	var issueData struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &issueData); err != nil {
		return "", err
	}
	if issueData.ID == "" {
		return "", fmt.Errorf("issue %s not found", issueID)
	}
	return issueData.ID, nil
}

// ListSprintIssues gets issues for a specific agile board and sprint.
func (c *Client) ListSprintIssues(agileID string, sprintID string) ([]Issue, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	fields := "issues(id,idReadable,summary,description,resolved,project(id,name,shortName),customFields(id,name,value(id,name,fullName,login,presentation,text),$type),comments(id,text,created,author(login,fullName,email)),reporter(login,fullName,email),created,updated,updater(login,fullName,email))"
	apiURL := baseURL + fmt.Sprintf("api/agiles/%s/sprints/%s?fields=%s", escapePathSegment(agileID), escapePathSegment(sprintID), fields)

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

	var res struct {
		Issues []Issue `json:"issues"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}
	return res.Issues, nil
}

package ytcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// GetProjectCustomFieldOptions fetches available options for a custom field in a project.
func (c *Client) GetProjectCustomFieldOptions(projectID, fieldName string) ([]string, error) {
	c = c.Snapshot()
	projectID, err := c.resolveProjectID(projectID)
	if err != nil {
		return nil, err
	}

	fieldID, bundleID, err := c.findProjectCustomFieldBundle(projectID, fieldName)
	if err != nil {
		return nil, err
	}
	if fieldID == "" {
		return nil, fmt.Errorf("custom field %q not configured in project %s", fieldName, projectID)
	}

	options, err := c.fetchBundleValues(projectID, fieldID, bundleID)
	if err != nil {
		return nil, err
	}
	return options, nil
}

// GetBoardsFieldInfo discovers the boards/sprint field and its options for a project.
func (c *Client) GetBoardsFieldInfo(projectID, projectShortName string) (*BoardsFieldInfo, error) {
	c = c.Snapshot()
	if projectID == "" && projectShortName == "" {
		return nil, nil
	}

	if info, err := c.getBoardsFieldInfoFromAgile(projectID, projectShortName); err == nil && info != nil && len(info.Options) > 0 {
		if info.FieldName == "" {
			info.FieldName = c.resolveBoardsFieldName(projectID, projectShortName)
		}
		if info.FieldName == "" {
			if name, err := c.ResolveBoardsFieldNameForSprints(projectID, projectShortName, info.Options); err == nil {
				info.FieldName = name
			}
		}
		return info, nil
	}

	resolvedID := projectID
	if resolvedID == "" && projectShortName != "" {
		if id, err := c.getProjectIDByShortName(projectShortName); err == nil {
			resolvedID = id
		}
	} else if resolvedID != "" {
		if id, err := c.resolveProjectID(resolvedID); err == nil {
			resolvedID = id
		}
	}

	if resolvedID == "" {
		return nil, nil
	}

	for _, name := range []string{"Boards", "Board", "Sprint", "Sprints"} {
		opts, err := c.GetProjectCustomFieldOptions(resolvedID, name)
		if err == nil && len(opts) > 0 {
			return &BoardsFieldInfo{FieldName: name, Options: opts}, nil
		}
	}

	if fieldName := c.resolveBoardsFieldName(projectID, projectShortName); fieldName != "" {
		if opts, err := c.GetProjectCustomFieldOptions(resolvedID, fieldName); err == nil && len(opts) > 0 {
			return &BoardsFieldInfo{FieldName: fieldName, Options: opts}, nil
		}
	}

	return nil, nil
}

type issueBundleField struct {
	Name         string
	IssueType    string
	BundleValues []string
}

func (c *Client) listIssueBundleFields(issueID string) ([]issueBundleField, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	fields := "name,$type,projectCustomField(field(name),bundle(values(name)))"
	apiURL := baseURL + "api/issues/" + escapePathSegment(issueID) + "/customFields?fields=" + fields + "&$top=200"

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

	var fieldsData []struct {
		Name               string `json:"name"`
		Type               string `json:"$type"`
		ProjectCustomField *struct {
			Field *struct {
				Name string `json:"name"`
			} `json:"field"`
			Bundle *struct {
				Values []struct {
					Name string `json:"name"`
				} `json:"values"`
			} `json:"bundle"`
		} `json:"projectCustomField"`
	}

	if err := json.Unmarshal(body, &fieldsData); err != nil {
		return nil, err
	}

	var result []issueBundleField
	for _, cf := range fieldsData {
		if !isIssueBundleFieldType(cf.Type) {
			continue
		}
		name := cf.Name
		if name == "" && cf.ProjectCustomField != nil && cf.ProjectCustomField.Field != nil {
			name = cf.ProjectCustomField.Field.Name
		}
		if name == "" || isExcludedBoardsFieldName(name) {
			continue
		}

		var values []string
		if cf.ProjectCustomField != nil && cf.ProjectCustomField.Bundle != nil {
			for _, v := range cf.ProjectCustomField.Bundle.Values {
				if v.Name != "" {
					values = append(values, v.Name)
				}
			}
		}

		result = append(result, issueBundleField{
			Name:         name,
			IssueType:    cf.Type,
			BundleValues: values,
		})
	}
	return result, nil
}

func isIssueBundleFieldType(issueType string) bool {
	switch issueType {
	case "SingleEnumIssueCustomField", "MultiEnumIssueCustomField",
		"SingleVersionIssueCustomField", "MultiVersionIssueCustomField",
		"SingleOwnedIssueCustomField", "MultiOwnedIssueCustomField",
		"SingleBuildIssueCustomField", "MultiBuildIssueCustomField",
		"StateIssueCustomField":
		return true
	default:
		return false
	}
}

func isExcludedBoardsFieldName(name string) bool {
	lower := strings.ToLower(name)
	switch lower {
	case "state", "priority", "type", "assignee", "subsystem", "fix versions", "affected versions", "fixed in build", "estimation", "repo":
		return true
	default:
		return false
	}
}

func bundleElementTypeFromIssueField(issueType string) string {
	switch issueType {
	case "SingleEnumIssueCustomField", "MultiEnumIssueCustomField":
		return "EnumBundleElement"
	case "SingleVersionIssueCustomField", "MultiVersionIssueCustomField":
		return "VersionBundleElement"
	case "SingleOwnedIssueCustomField", "MultiOwnedIssueCustomField":
		return "OwnedBundleElement"
	case "SingleBuildIssueCustomField", "MultiBuildIssueCustomField":
		return "BuildBundleElement"
	case "StateIssueCustomField":
		return "StateBundleElement"
	default:
		return "EnumBundleElement"
	}
}

// resolveBoardsFieldMetaFromIssue resolves boards field metadata from the issue custom fields API.
// preferredName is an optional hint (e.g. from config); when it does not match any issue field,
// discovery falls back to sprint option scoring.
func (c *Client) resolveBoardsFieldMetaFromIssue(issueID, preferredName string, sprintOptions []string) (*projectCustomFieldMeta, error) {
	c = c.Snapshot()
	fields, err := c.listIssueBundleFields(issueID)
	if err != nil {
		return nil, err
	}
	if preferredName != "" {
		for _, f := range fields {
			if strings.EqualFold(f.Name, preferredName) {
				return &projectCustomFieldMeta{
					Name:              f.Name,
					IssueFieldType:    f.IssueType,
					BundleElementType: bundleElementTypeFromIssueField(f.IssueType),
				}, nil
			}
		}
	}
	return c.resolveBoardsFieldMetaFromFields(fields, sprintOptions)
}

func (c *Client) resolveBoardsFieldMetaFromFields(fields []issueBundleField, sprintOptions []string) (*projectCustomFieldMeta, error) {
	if len(fields) == 0 {
		return nil, nil
	}

	hintSet := make(map[string]struct{}, len(sprintOptions))
	for _, opt := range sprintOptions {
		if opt != "" {
			hintSet[opt] = struct{}{}
		}
	}

	bestScore := 0
	var best *issueBundleField
	for i := range fields {
		f := &fields[i]
		score, ok := scoreBoardsFieldCandidate(f, hintSet)
		if !ok {
			continue
		}
		if best == nil || score > bestScore {
			bestScore = score
			best = f
		}
	}
	if best != nil {
		return boardsFieldMeta(best), nil
	}

	// No name or sprint-value match. Guess a single version field only when
	// there are no sprint names to compare. Unrelated multi-value fields
	// (Labels, Subsystems) must not be treated as the boards field.
	if len(hintSet) > 0 {
		return nil, nil
	}
	var versionCandidates []issueBundleField
	for i := range fields {
		f := &fields[i]
		if strings.Contains(f.IssueType, "Version") && !isExcludedBoardsFieldName(f.Name) {
			versionCandidates = append(versionCandidates, *f)
		}
	}
	if len(versionCandidates) == 1 {
		return boardsFieldMeta(&versionCandidates[0]), nil
	}
	return nil, nil
}

func boardsFieldMeta(field *issueBundleField) *projectCustomFieldMeta {
	return &projectCustomFieldMeta{
		Name:              field.Name,
		IssueFieldType:    field.IssueType,
		BundleElementType: bundleElementTypeFromIssueField(field.IssueType),
	}
}

// ResolveBoardsFieldFromIssue discovers the boards/sprints field using the issue custom fields API.
func (c *Client) ResolveBoardsFieldFromIssue(issueID string, sprintOptions []string) (*projectCustomFieldMeta, error) {
	c = c.Snapshot()
	fields, err := c.listIssueBundleFields(issueID)
	if err != nil {
		return nil, err
	}
	return c.resolveBoardsFieldMetaFromFields(fields, sprintOptions)
}

// scoreBoardsFieldCandidate scores a custom field as a boards/sprint field.
// A field qualifies only when its name looks like a board or sprint field, or
// its bundle values overlap known sprint names. Multi-value and version types
// break ties; they do not qualify a field on their own.
func scoreBoardsFieldCandidate(field *issueBundleField, hintSet map[string]struct{}) (int, bool) {
	qualified := isBoardsLikeFieldName(field.Name)
	score := 0
	if qualified {
		score += 20
	}
	overlap := 0
	for _, value := range field.BundleValues {
		if _, ok := hintSet[value]; ok {
			overlap++
		}
	}
	if overlap > 0 {
		qualified = true
		score += 10 * overlap
	}
	if !qualified {
		return 0, false
	}
	if strings.Contains(field.IssueType, "Version") {
		score += 5
	}
	if strings.Contains(field.IssueType, "Multi") {
		score += 3
	}
	return score, true
}

// GetBoardsFieldInfoForIssue discovers boards field metadata for a specific issue.
func (c *Client) GetBoardsFieldInfoForIssue(issueID, projectID, projectShortName string) (*BoardsFieldInfo, error) {
	c = c.Snapshot()
	var info *BoardsFieldInfo
	if agileInfo, err := c.GetBoardsFieldInfo(projectID, projectShortName); err == nil && agileInfo != nil {
		info = agileInfo
	}
	if info == nil {
		info = &BoardsFieldInfo{}
	}

	if issueID != "" {
		if meta, err := c.ResolveBoardsFieldFromIssue(issueID, info.Options); err == nil && meta != nil {
			info.FieldName = meta.Name
			info.UsesAgileSprints = false
		} else if info.AgileID != "" && len(info.Options) > 0 {
			info.UsesAgileSprints = true
			if info.FieldName == "" {
				info.FieldName = BoardsFieldLabel()
			}
		}
		if len(info.Options) == 0 {
			if fields, err := c.listIssueBundleFields(issueID); err == nil {
				for _, f := range fields {
					if info.FieldName != "" && !strings.EqualFold(f.Name, info.FieldName) {
						continue
					}
					if len(f.BundleValues) > 0 {
						info.Options = f.BundleValues
						if info.FieldName == "" {
							info.FieldName = f.Name
						}
						break
					}
				}
			}
		}
	}

	if info.FieldName == "" && len(info.Options) == 0 && info.AgileID == "" {
		return nil, nil
	}
	return info, nil
}

func (c *Client) resolveProjectID(projectID string) (string, error) {
	c = c.Snapshot()
	if projectID == "" {
		return "", fmt.Errorf("project ID is required")
	}
	if strings.Contains(projectID, "-") {
		return projectID, nil
	}
	return c.getProjectIDByShortName(projectID)
}

func (c *Client) resolveProjectRef(projectID, projectShortName string) string {
	c = c.Snapshot()
	if projectID != "" {
		if id, err := c.resolveProjectID(projectID); err == nil {
			return id
		}
	}
	if projectShortName != "" {
		if id, err := c.getProjectIDByShortName(projectShortName); err == nil {
			return id
		}
	}
	return ""
}

func (c *Client) findProjectCustomFieldBundle(projectID, fieldName string) (fieldID, bundleID string, err error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return "", "", errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	apiURL := baseURL + "api/admin/projects/" + escapePathSegment(projectID) + "/customFields?fields=id,field(name),bundle(id)&$top=200"

	req, err := c.newRequest("GET", apiURL, nil)
	if err != nil {
		return "", "", err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return "", "", err
	}
	if statusCode != http.StatusOK {
		return "", "", parseAPIError(statusCode, body)
	}

	var fieldsData []struct {
		ID    string `json:"id"`
		Field struct {
			Name string `json:"name"`
		} `json:"field"`
		Bundle *struct {
			ID string `json:"id"`
		} `json:"bundle"`
	}

	if err := json.Unmarshal(body, &fieldsData); err != nil {
		return "", "", err
	}

	for _, pcf := range fieldsData {
		if strings.EqualFold(pcf.Field.Name, fieldName) {
			bundleID = ""
			if pcf.Bundle != nil {
				bundleID = pcf.Bundle.ID
			}
			return pcf.ID, bundleID, nil
		}
	}
	return "", "", nil
}

type projectCustomFieldMeta struct {
	Name              string
	IssueFieldType    string
	BundleElementType string
}

func (c *Client) getProjectCustomFieldMeta(projectID, fieldName string) (*projectCustomFieldMeta, error) {
	c = c.Snapshot()
	projectID, err := c.resolveProjectID(projectID)
	if err != nil {
		return nil, err
	}

	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	apiURL := baseURL + "api/admin/projects/" + escapePathSegment(projectID) + "/customFields?fields=field(name,fieldType(id,isMultiValue))&$top=200"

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

	var fieldsData []struct {
		Field struct {
			Name      string `json:"name"`
			FieldType *struct {
				ID           string `json:"id"`
				IsMultiValue bool   `json:"isMultiValue"`
			} `json:"fieldType"`
		} `json:"field"`
	}

	if err := json.Unmarshal(body, &fieldsData); err != nil {
		return nil, err
	}

	for _, pcf := range fieldsData {
		if !strings.EqualFold(pcf.Field.Name, fieldName) {
			continue
		}
		issueType, bundleType := issueTypesForProjectField(pcf.Field.FieldType)
		if issueType == "" {
			return nil, fmt.Errorf("unsupported custom field type for %q", fieldName)
		}
		return &projectCustomFieldMeta{
			Name:              pcf.Field.Name,
			IssueFieldType:    issueType,
			BundleElementType: bundleType,
		}, nil
	}

	return nil, nil
}

// ResolveBoardsFieldNameForSprints finds the project custom field whose bundle values match sprint names.
func (c *Client) ResolveBoardsFieldNameForSprints(projectID, projectShortName string, sprintOptions []string) (string, error) {
	c = c.Snapshot()
	if len(sprintOptions) == 0 {
		return "", nil
	}

	if name := c.resolveBoardsFieldName(projectID, projectShortName); name != "" {
		return name, nil
	}

	resolvedID := c.resolveProjectRef(projectID, projectShortName)
	if resolvedID == "" {
		return "", nil
	}

	fieldNames, err := c.listProjectBundleFieldNames(resolvedID)
	if err != nil {
		return "", err
	}

	sprintSet := make(map[string]struct{}, len(sprintOptions))
	for _, opt := range sprintOptions {
		if opt != "" {
			sprintSet[opt] = struct{}{}
		}
	}

	bestName := ""
	bestScore := 0
	for _, fieldName := range fieldNames {
		values, err := c.GetProjectCustomFieldOptions(resolvedID, fieldName)
		if err != nil || len(values) == 0 {
			continue
		}
		score := 0
		for _, value := range values {
			if _, ok := sprintSet[value]; ok {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestName = fieldName
		}
	}

	if bestScore > 0 {
		return bestName, nil
	}
	return "", nil
}

func (c *Client) listProjectBundleFieldNames(projectRef string) ([]string, error) {
	c = c.Snapshot()
	projectID := c.resolveProjectRef(projectRef, "")
	if projectID == "" {
		return nil, fmt.Errorf("project ID is required")
	}

	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	apiURL := baseURL + "api/admin/projects/" + escapePathSegment(projectID) + "/customFields?fields=field(name),bundle(id)&$top=200"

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

	var fieldsData []struct {
		Field struct {
			Name string `json:"name"`
		} `json:"field"`
		Bundle *struct {
			ID string `json:"id"`
		} `json:"bundle"`
	}

	if err := json.Unmarshal(body, &fieldsData); err != nil {
		return nil, err
	}

	var names []string
	for _, pcf := range fieldsData {
		if pcf.Bundle == nil || pcf.Field.Name == "" {
			continue
		}
		names = append(names, pcf.Field.Name)
	}
	return names, nil
}

// ResolveBoardsFieldNameFromProject finds the sprint/boards custom field name configured on a project.
func (c *Client) ResolveBoardsFieldNameFromProject(projectRef string) (string, error) {
	c = c.Snapshot()
	if projectRef == "" {
		return "", nil
	}

	var projectID string
	var err error
	if strings.Contains(projectRef, "-") {
		projectID = projectRef
	} else {
		projectID, err = c.getProjectIDByShortName(projectRef)
		if err != nil {
			return "", err
		}
	}

	if c.baseURL == "" || c.token == "" {
		return "", errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	apiURL := baseURL + "api/admin/projects/" + escapePathSegment(projectID) + "/customFields?fields=field(name,fieldType(id,isMultiValue))&$top=200"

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

	var fieldsData []struct {
		Field struct {
			Name      string `json:"name"`
			FieldType *struct {
				ID           string `json:"id"`
				IsMultiValue bool   `json:"isMultiValue"`
			} `json:"fieldType"`
		} `json:"field"`
	}

	if err := json.Unmarshal(body, &fieldsData); err != nil {
		return "", err
	}

	var versionFallback string
	for _, pcf := range fieldsData {
		name := pcf.Field.Name
		if isBoardsLikeFieldName(name) {
			return name, nil
		}
		if pcf.Field.FieldType != nil && strings.HasPrefix(pcf.Field.FieldType.ID, "version") {
			lower := strings.ToLower(name)
			if lower != "fix versions" && lower != "affected versions" {
				if versionFallback == "" {
					versionFallback = name
				}
			}
		}
	}

	return versionFallback, nil
}

func issueTypesForProjectField(fieldType *struct {
	ID           string `json:"id"`
	IsMultiValue bool   `json:"isMultiValue"`
}) (issueType, bundleElementType string) {
	if fieldType == nil {
		return "", ""
	}

	isMulti := fieldType.IsMultiValue || strings.HasSuffix(fieldType.ID, "[*]")
	base := strings.TrimSuffix(strings.TrimSuffix(fieldType.ID, "[*]"), "[1]")

	switch base {
	case "enum":
		if isMulti {
			return "MultiEnumIssueCustomField", "EnumBundleElement"
		}
		return "SingleEnumIssueCustomField", "EnumBundleElement"
	case "version":
		if isMulti {
			return "MultiVersionIssueCustomField", "VersionBundleElement"
		}
		return "SingleVersionIssueCustomField", "VersionBundleElement"
	case "ownedField":
		if isMulti {
			return "MultiOwnedIssueCustomField", "OwnedBundleElement"
		}
		return "SingleOwnedIssueCustomField", "OwnedBundleElement"
	case "build":
		if isMulti {
			return "MultiBuildIssueCustomField", "BuildBundleElement"
		}
		return "SingleBuildIssueCustomField", "BuildBundleElement"
	case "state":
		return "StateIssueCustomField", "StateBundleElement"
	default:
		return "", ""
	}
}

func (c *Client) fetchBundleValues(projectID, fieldID, bundleID string) ([]string, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	type bundleValue struct {
		Name     string `json:"name"`
		Archived bool   `json:"archived"`
		Ordinal  int    `json:"ordinal"`
	}

	fetchFromURL := func(apiURL string) ([]bundleValue, error) {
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

		var values []bundleValue
		if err := json.Unmarshal(body, &values); err != nil {
			var wrapped struct {
				Values []bundleValue `json:"values"`
			}
			if err2 := json.Unmarshal(body, &wrapped); err2 != nil {
				return nil, err
			}
			values = wrapped.Values
		}
		return values, nil
	}

	var values []bundleValue
	var err error

	if fieldID != "" {
		apiURL := baseURL + "api/admin/projects/" + escapePathSegment(projectID) + "/customFields/" + escapePathSegment(fieldID) + "/bundle/values?fields=name,archived,ordinal&$top=200"
		values, err = fetchFromURL(apiURL)
		if err != nil && bundleID != "" {
			values = nil
		}
	}

	if len(values) == 0 && bundleID != "" {
		for _, bundlePath := range []string{
			"api/admin/customFieldSettings/bundles/version/" + escapePathSegment(bundleID) + "/values?fields=name,archived,ordinal&$top=200",
			"api/admin/customFieldSettings/bundles/enum/" + escapePathSegment(bundleID) + "/values?fields=name,archived,ordinal&$top=200",
			"api/admin/customFieldSettings/bundles/ownedField/" + escapePathSegment(bundleID) + "/values?fields=name,archived,ordinal&$top=200",
		} {
			values, err = fetchFromURL(baseURL + bundlePath)
			if err == nil && len(values) > 0 {
				break
			}
		}
	}

	if err != nil && len(values) == 0 {
		return nil, err
	}

	type bundleOption struct {
		name    string
		ordinal int
	}
	var options []bundleOption
	for _, val := range values {
		if val.Archived || val.Name == "" {
			continue
		}
		options = append(options, bundleOption{name: val.Name, ordinal: val.Ordinal})
	}
	sort.Slice(options, func(i, j int) bool {
		if options[i].ordinal != options[j].ordinal {
			return options[i].ordinal < options[j].ordinal
		}
		return options[i].name < options[j].name
	})

	result := make([]string, len(options))
	for i, opt := range options {
		result[i] = opt.name
	}
	return result, nil
}

func (c *Client) getBoardsFieldInfoFromAgile(projectID, projectShortName string, sprintHints ...string) (*BoardsFieldInfo, error) {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return nil, errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	apiURL := baseURL + "api/agiles?fields=id,name,projects(id,shortName),sprints(id,name,archived),sprintsSettings(sprintSyncField(name,field(name)),disableSprints)&$top=200"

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

	var agiles []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Projects []struct {
			ID        string `json:"id"`
			ShortName string `json:"shortName"`
		} `json:"projects"`
		Sprints []struct {
			Name     string `json:"name"`
			Archived bool   `json:"archived"`
		} `json:"sprints"`
		SprintsSettings *struct {
			DisableSprints  bool `json:"disableSprints"`
			SprintSyncField *struct {
				Name  string `json:"name"`
				Field *struct {
					Name string `json:"name"`
				} `json:"field"`
			} `json:"sprintSyncField"`
		} `json:"sprintsSettings"`
	}

	if err := json.Unmarshal(body, &agiles); err != nil {
		return nil, err
	}

	var candidates []*BoardsFieldInfo
	for _, agile := range agiles {
		matched := false
		for _, project := range agile.Projects {
			if projectID != "" && project.ID == projectID {
				matched = true
				break
			}
			if projectShortName != "" && strings.EqualFold(project.ShortName, projectShortName) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if agile.SprintsSettings != nil && agile.SprintsSettings.DisableSprints {
			continue
		}

		fieldName := ""
		if agile.SprintsSettings != nil && agile.SprintsSettings.SprintSyncField != nil {
			fieldName = agile.SprintsSettings.SprintSyncField.Name
			if fieldName == "" && agile.SprintsSettings.SprintSyncField.Field != nil {
				fieldName = agile.SprintsSettings.SprintSyncField.Field.Name
			}
		}

		var options []string
		for _, sprint := range agile.Sprints {
			if sprint.Archived || sprint.Name == "" {
				continue
			}
			options = append(options, sprint.Name)
		}
		if len(options) == 0 {
			sprints, err := c.ListSprints(agile.ID)
			if err == nil {
				for _, sprint := range sprints {
					if sprint.Archived || sprint.Name == "" {
						continue
					}
					options = append(options, sprint.Name)
				}
			}
		}
		if len(options) == 0 {
			continue
		}

		candidates = append(candidates, &BoardsFieldInfo{
			FieldName: fieldName,
			Options:   options,
			AgileID:   agile.ID,
		})
	}

	info := pickBoardsFieldInfo(candidates, sprintHints)
	if info == nil {
		return nil, nil
	}
	if info.FieldName == "" {
		info.FieldName = c.resolveBoardsFieldName(projectID, projectShortName)
	}
	if info.FieldName == "" {
		if name, err := c.ResolveBoardsFieldNameForSprints(projectID, projectShortName, info.Options); err == nil {
			info.FieldName = name
		}
	}
	return info, nil
}

func pickBoardsFieldInfo(candidates []*BoardsFieldInfo, sprintHints []string) *BoardsFieldInfo {
	if len(candidates) == 0 {
		return nil
	}
	var hints []string
	for _, name := range sprintHints {
		if name != "" {
			hints = append(hints, name)
		}
	}
	if len(hints) == 0 {
		return candidates[0]
	}

	best := candidates[0]
	bestScore := -1
	for _, info := range candidates {
		have := make(map[string]struct{}, len(info.Options))
		for _, opt := range info.Options {
			have[opt] = struct{}{}
		}
		score := 0
		all := true
		for _, name := range hints {
			if _, ok := have[name]; ok {
				score++
			} else {
				all = false
			}
		}
		if all {
			return info
		}
		if score > bestScore {
			bestScore = score
			best = info
		}
	}
	return best
}

func (c *Client) resolveBoardsFieldName(projectID, projectShortName string) string {
	c = c.Snapshot()
	if name, err := c.ResolveBoardsFieldNameFromProject(projectID); err == nil && name != "" {
		return name
	}
	if projectShortName != "" {
		if name, err := c.ResolveBoardsFieldNameFromProject(projectShortName); err == nil && name != "" {
			return name
		}
	}
	resolvedID := projectID
	if resolvedID == "" && projectShortName != "" {
		if id, err := c.getProjectIDByShortName(projectShortName); err == nil {
			resolvedID = id
		}
	} else if resolvedID != "" {
		if id, err := c.resolveProjectID(resolvedID); err == nil {
			resolvedID = id
		}
	}
	if resolvedID != "" {
		if name, err := c.ResolveBoardsFieldNameFromProject(resolvedID); err == nil && name != "" {
			return name
		}
	}
	return ""
}

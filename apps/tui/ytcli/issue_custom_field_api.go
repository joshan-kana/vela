package ytcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// UpdateIssueCustomField updates a single-value custom field on an issue.
func (c *Client) UpdateIssueCustomField(id string, fieldName string, value string) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return &NotSentError{Err: errors.New("missing YouTrack connection URL or token")}
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	// 1. Fetch details to discover custom field type and bundle element type
	apiURL := baseURL + "api/issues/" + escapePathSegment(id) + "?fields=customFields(id,name,value($type,name,login),$type,projectCustomField(field(fieldType(id))))"

	req, err := c.newRequest("GET", apiURL, nil)
	if err != nil {
		return &NotSentError{Err: err}
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return &NotSentError{Err: err}
	}

	if statusCode != http.StatusOK {
		return &NotSentError{Err: parseAPIError(statusCode, body)}
	}

	type fieldInfo struct {
		Name               string      `json:"name"`
		Type               string      `json:"$type"`
		Value              interface{} `json:"value"`
		ProjectCustomField struct {
			Field struct {
				FieldType struct {
					ID string `json:"id"`
				} `json:"fieldType"`
			} `json:"field"`
		} `json:"projectCustomField"`
	}
	var issueData struct {
		CustomFields []fieldInfo `json:"customFields"`
	}
	if err := json.Unmarshal(body, &issueData); err != nil {
		return &NotSentError{Err: err}
	}
	var targetField *fieldInfo
	for i := range issueData.CustomFields {
		if strings.EqualFold(issueData.CustomFields[i].Name, fieldName) {
			targetField = &issueData.CustomFields[i]
			break
		}
	}

	if targetField == nil {
		return &NotSentError{Err: fmt.Errorf("custom field %q not found on issue %s", fieldName, id)}
	}

	// Only single-valued field types with known request shapes are writable
	// through an untyped quick action. Others need the typed issue editor.
	var fieldValue interface{}
	if value != "" {
		switch targetField.Type {
		case "SimpleIssueCustomField", "DateIssueCustomField", "PeriodIssueCustomField", "TextIssueCustomField":
			kind := targetField.ProjectCustomField.Field.FieldType.ID
			if kind == "" {
				switch targetField.Type {
				case "DateIssueCustomField":
					kind = "date"
				case "PeriodIssueCustomField":
					kind = "period"
				case "TextIssueCustomField":
					kind = "text"
				case "SimpleIssueCustomField":
					if _, ok := targetField.Value.(string); ok {
						kind = "string"
					}
				}
			}
			if kind == "" {
				return &NotSentError{Err: fmt.Errorf("cannot determine value type for field %q; use the typed field editor", targetField.Name)}
			}
			var parseErr error
			fieldValue, parseErr = ParseScalarValue(kind, value)
			if parseErr != nil {
				return &NotSentError{Err: fmt.Errorf("invalid %s value for %q: %w", kind, targetField.Name, parseErr)}
			}
			if fieldValue == nil {
				return &NotSentError{Err: fmt.Errorf("field %q has an empty value; use an explicit empty command value to clear it", targetField.Name)}
			}
		case "SingleUserIssueCustomField":
			fieldValue = map[string]interface{}{"login": value}
		case "SingleGroupIssueCustomField":
			fieldValue = map[string]interface{}{"name": value}
		case "SingleEnumIssueCustomField", "StateIssueCustomField", "SingleOwnedIssueCustomField",
			"SingleVersionIssueCustomField", "SingleBuildIssueCustomField":
			bundleTypes := map[string]string{
				"SingleEnumIssueCustomField":    "EnumBundleElement",
				"StateIssueCustomField":         "StateBundleElement",
				"SingleOwnedIssueCustomField":   "OwnedBundleElement",
				"SingleVersionIssueCustomField": "VersionBundleElement",
				"SingleBuildIssueCustomField":   "BuildBundleElement",
			}
			bundleType := bundleTypes[targetField.Type]
			if existing, ok := targetField.Value.(map[string]interface{}); ok {
				if exactType, ok := existing["$type"].(string); ok && exactType != "" {
					bundleType = exactType
				}
			}
			fieldValue = map[string]interface{}{"$type": bundleType, "name": value}
		default:
			return &NotSentError{Err: fmt.Errorf("quick actions cannot update field %q of type %q; use the typed field editor", targetField.Name, targetField.Type)}
		}
	} else {
		switch targetField.Type {
		case "SimpleIssueCustomField", "DateIssueCustomField", "TextIssueCustomField", "PeriodIssueCustomField",
			"SingleUserIssueCustomField", "SingleGroupIssueCustomField", "SingleEnumIssueCustomField",
			"StateIssueCustomField", "SingleOwnedIssueCustomField", "SingleVersionIssueCustomField", "SingleBuildIssueCustomField":
			// An explicit empty value clears a supported optional field.
		default:
			return &NotSentError{Err: fmt.Errorf("quick actions cannot clear field %q of type %q; use the typed field editor", targetField.Name, targetField.Type)}
		}
	}

	payload := map[string]interface{}{
		"$type": "Issue",
		"customFields": []map[string]interface{}{
			{"$type": targetField.Type, "name": targetField.Name, "value": fieldValue},
		},
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return &NotSentError{Err: err}
	}

	postURL := baseURL + "api/issues/" + escapePathSegment(id) + "?fields=id"
	postReq, err := c.newRequest("POST", postURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return &NotSentError{Err: err}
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

// UpdateIssueCustomFieldSet updates a multi-value custom field on an issue.
// sprintHintOptions can be provided to help resolve the field name when it is unknown.
func (c *Client) UpdateIssueCustomFieldSet(id, fieldName string, values []string, sprintHintOptions ...string) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	apiURL := baseURL + "api/issues/" + escapePathSegment(id) + "?fields=project(id,shortName),customFields(id,name,value($type,name),$type)"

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
		Project struct {
			ID        string `json:"id"`
			ShortName string `json:"shortName"`
		} `json:"project"`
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

	projectID := issueData.Project.ID
	projectShortName := issueData.Project.ShortName

	var resolvedMeta *projectCustomFieldMeta
	hints := append([]string{}, sprintHintOptions...)
	hints = append(hints, values...)
	if meta, err := c.resolveBoardsFieldMetaFromIssue(id, fieldName, hints); err == nil && meta != nil {
		resolvedMeta = meta
		fieldName = meta.Name
	}

	if strings.TrimSpace(fieldName) == "" {
		fieldName = c.resolveBoardsFieldName(projectID, projectShortName)
	}
	if strings.TrimSpace(fieldName) == "" && len(sprintHintOptions) > 0 {
		if name, err := c.ResolveBoardsFieldNameForSprints(projectID, projectShortName, sprintHintOptions); err == nil {
			fieldName = name
		}
	}
	if strings.TrimSpace(fieldName) == "" && len(values) > 0 {
		if name, err := c.ResolveBoardsFieldNameForSprints(projectID, projectShortName, values); err == nil {
			fieldName = name
		}
	}

	var targetField *struct {
		ID    string
		Name  string
		Type  string
		Value interface{}
	}

	for _, cf := range issueData.CustomFields {
		if strings.EqualFold(cf.Name, fieldName) {
			targetField = &struct {
				ID    string
				Name  string
				Type  string
				Value interface{}
			}{
				ID:    cf.ID,
				Name:  cf.Name,
				Type:  cf.Type,
				Value: cf.Value,
			}
			break
		}
	}

	bundleType := ""
	if targetField != nil {
		bundleType = bundleElementTypeForField(targetField.Type, targetField.Value)
	} else if resolvedMeta != nil {
		targetField = &struct {
			ID    string
			Name  string
			Type  string
			Value interface{}
		}{
			Name:  resolvedMeta.Name,
			Type:  resolvedMeta.IssueFieldType,
			Value: nil,
		}
		bundleType = resolvedMeta.BundleElementType
	} else {
		if projectID == "" && projectShortName != "" {
			projectID, _ = c.getProjectIDByShortName(projectShortName)
		}
		if projectID == "" {
			return fmt.Errorf("custom field %q not found on issue %s", fieldName, id)
		}

		meta, err := c.getProjectCustomFieldMeta(projectID, fieldName)
		if err != nil {
			return err
		}
		if meta == nil {
			resolvedName, err := c.ResolveBoardsFieldNameFromProject(projectID)
			if err != nil {
				return err
			}
			if resolvedName == "" && len(sprintHintOptions) > 0 {
				resolvedName, err = c.ResolveBoardsFieldNameForSprints(projectID, projectShortName, sprintHintOptions)
				if err != nil {
					return err
				}
			}
			if resolvedName != "" && (fieldName == "" || !strings.EqualFold(resolvedName, fieldName)) {
				fieldName = resolvedName
				meta, err = c.getProjectCustomFieldMeta(projectID, resolvedName)
				if err != nil {
					return err
				}
			}
		}
		if meta == nil {
			if fields, listErr := c.listIssueBundleFields(id); listErr == nil && len(fields) > 0 {
				names := make([]string, 0, len(fields))
				for _, f := range fields {
					if isBoardsLikeFieldName(f.Name) || strings.Contains(f.IssueType, "Version") {
						names = append(names, f.Name)
					}
				}
				if len(names) > 0 {
					return fmt.Errorf("custom field %q not found on issue %s (available sprint fields: %s; set boards_field_name in config.json)", fieldName, id, strings.Join(names, ", "))
				}
			}
			return fmt.Errorf("custom field %q not found on issue %s (configure boards_field_name in config.json for this project)", fieldName, id)
		}

		targetField = &struct {
			ID    string
			Name  string
			Type  string
			Value interface{}
		}{
			Name:  meta.Name,
			Type:  meta.IssueFieldType,
			Value: nil,
		}
		bundleType = meta.BundleElementType
	}

	var fieldValue interface{}
	isSingleValue := strings.HasPrefix(targetField.Type, "Single")
	if len(values) == 0 {
		if isSingleValue {
			fieldValue = nil
		} else {
			fieldValue = []interface{}{}
		}
	} else if isSingleValue {
		fieldValue = map[string]interface{}{
			"$type": bundleType,
			"name":  values[0],
		}
	} else {
		elements := make([]map[string]interface{}, 0, len(values))
		for _, value := range values {
			if value == "" {
				continue
			}
			elements = append(elements, map[string]interface{}{
				"$type": bundleType,
				"name":  value,
			})
		}
		fieldValue = elements
	}

	payload := map[string]interface{}{
		"$type": "Issue",
		"customFields": []map[string]interface{}{
			{
				"$type": targetField.Type,
				"name":  targetField.Name,
				"value": fieldValue,
			},
		},
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	postURL := baseURL + "api/issues/" + escapePathSegment(id) + "?fields=id"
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

func bundleElementTypeForField(fieldType string, value interface{}) string {
	bundleType := ""
	switch fieldType {
	case "SingleEnumIssueCustomField", "MultiEnumIssueCustomField":
		bundleType = "EnumBundleElement"
	case "StateIssueCustomField":
		bundleType = "StateBundleElement"
	case "SingleOwnedIssueCustomField", "MultiOwnedIssueCustomField":
		bundleType = "OwnedBundleElement"
	case "SingleVersionIssueCustomField", "MultiVersionIssueCustomField":
		bundleType = "VersionBundleElement"
	case "SingleBuildIssueCustomField", "MultiBuildIssueCustomField":
		bundleType = "BuildBundleElement"
	default:
		bundleType = "EnumBundleElement"
	}

	if value == nil {
		return bundleType
	}

	switch val := value.(type) {
	case map[string]interface{}:
		if t, ok := val["$type"].(string); ok && t != "" {
			return t
		}
	case []interface{}:
		if len(val) > 0 {
			if item, ok := val[0].(map[string]interface{}); ok {
				if t, ok := item["$type"].(string); ok && t != "" {
					return t
				}
			}
		}
	}

	return bundleType
}

// UpdateIssueEstimation updates the Estimation (period) custom field on an issue.
// A minutes value of 0 clears the estimation.
func (c *Client) UpdateIssueEstimation(id string, minutes int) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}

	var fieldValue interface{}
	if minutes > 0 {
		fieldValue = map[string]interface{}{
			"$type":        "PeriodValue",
			"presentation": periodPresentation(int64(minutes)),
		}
	}

	payload := map[string]interface{}{
		"$type": "Issue",
		"customFields": []map[string]interface{}{
			{
				"$type": "PeriodIssueCustomField",
				"name":  "Estimation",
				"value": fieldValue,
			},
		},
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	postURL := baseURL + "api/issues/" + escapePathSegment(id) + "?fields=id"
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

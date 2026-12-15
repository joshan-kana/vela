package ytcli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ChoiceField describes a field's concrete input type and choices as defined
// by the current YouTrack project. Names and values are never assumed.
type ChoiceField struct {
	Name          string
	IssueType     string
	ValueType     string
	Multi         bool
	Date          bool
	Required      bool
	DefaultValues []string
	Options       []string
	OptionLabels  map[string]string
	Condition     *FieldCondition
	Unsupported   bool
}

// FieldCondition references the actual project field that controls visibility.
type FieldCondition struct {
	Controller    string
	AllowedValues []string
	ShowForNull   bool
}

// VisibleFor reports whether the conditions configured on YouTrack match
// current selections. An unknown controller fails closed rather than exposing
// a field that might be hidden by the server.
func (f ChoiceField) VisibleFor(values map[string][]string) bool {
	if f.Condition == nil {
		return true
	}
	if f.Condition.Controller == "" {
		return false
	}
	selected := values[f.Condition.Controller]
	if len(selected) == 0 {
		return f.Condition.ShowForNull
	}
	for _, current := range selected {
		for _, allowed := range f.Condition.AllowedValues {
			if current == allowed {
				return true
			}
		}
	}
	return false
}

// SelectedField carries a value from its matching project-defined editor.
type SelectedField struct {
	Name        string
	IssueType   string
	ValueType   string
	Multi       bool
	Values      []string
	DateValue   *int64
	ScalarValue any
}

var issueCustomFieldTypes = map[string]string{
	"enum[1]":       "SingleEnumIssueCustomField",
	"enum[*]":       "MultiEnumIssueCustomField",
	"state[1]":      "StateIssueCustomField",
	"build[1]":      "SingleBuildIssueCustomField",
	"build[*]":      "MultiBuildIssueCustomField",
	"version[1]":    "SingleVersionIssueCustomField",
	"version[*]":    "MultiVersionIssueCustomField",
	"ownedField[1]": "SingleOwnedIssueCustomField",
	"ownedField[*]": "MultiOwnedIssueCustomField",
	"user[1]":       "SingleUserIssueCustomField",
	"user[*]":       "MultiUserIssueCustomField",
	"group[1]":      "SingleGroupIssueCustomField",
	"group[*]":      "MultiGroupIssueCustomField",
	"date":          "DateIssueCustomField",
	"date and time": "SimpleIssueCustomField",
	"integer":       "SimpleIssueCustomField",
	"float":         "SimpleIssueCustomField",
	"string":        "SimpleIssueCustomField",
	"text":          "TextIssueCustomField",
	"period":        "PeriodIssueCustomField",
}

func (c *Client) GetProjectChoiceFields(shortName string) ([]ChoiceField, error) {
	c = c.Snapshot()
	cache := c.choiceCache
	cache.mu.RLock()
	cached, ok := cache.fields[shortName]
	// YouTrack admins can edit a project's fields and bundles while Vela
	// remains open. Share the schema briefly rather than indefinitely.
	const schemaLifetime = 5 * time.Minute
	valid := ok && time.Since(cache.fetchedAt[shortName]) < schemaLifetime
	if valid {
		cached = cloneChoiceFields(cached)
	}
	cache.mu.RUnlock()
	if valid {
		return cached, nil
	}
	projectID, err := c.getProjectIDByShortName(shortName)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(c.baseURL, "/") + "/api/admin/projects/" + url.PathEscape(projectID) + "/customFields"
	const pageSize = 100
	type definition struct {
		ID            string `json:"id"`
		CanBeEmpty    bool   `json:"canBeEmpty"`
		DefaultValues []struct {
			Name  string `json:"name"`
			Login string `json:"login"`
		} `json:"defaultValues"`
		Field struct {
			Name string `json:"name"`
			Type struct {
				ID string `json:"id"`
			} `json:"fieldType"`
		} `json:"field"`
		Condition *struct {
			Field *struct {
				Field *struct {
					Name string `json:"name"`
				} `json:"field"`
			} `json:"field"`
			Values []struct {
				Name string `json:"name"`
			} `json:"values"`
			ShowForNullValue bool `json:"showForNullValue"`
		} `json:"condition"`
		Bundle *struct {
			Values []struct {
				Name     string `json:"name"`
				Archived bool   `json:"archived"`
			} `json:"values"`
			Users []struct {
				Login    string `json:"login"`
				FullName string `json:"fullName"`
			} `json:"aggregatedUsers"`
		} `json:"bundle"`
	}
	seen := map[string]bool{}
	var out []ChoiceField
	for offset := 0; ; offset += pageSize {
		params := url.Values{}
		params.Set("fields", "id,canBeEmpty,defaultValues(id,name,login),field(name,fieldType(id)),condition(field(field(name)),values(name),showForNullValue),bundle(values(name,archived),aggregatedUsers(login,fullName))")
		params.Set("$top", strconv.Itoa(pageSize))
		params.Set("$skip", strconv.Itoa(offset))
		req, err := c.newRequest(http.MethodGet, base+"?"+params.Encode(), nil)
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
		var page []definition
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, err
		}
		for _, d := range page {
			fieldID := d.ID
			if fieldID == "" {
				fieldID = d.Field.Name + ":" + d.Field.Type.ID
			}
			if seen[fieldID] {
				return nil, fmt.Errorf("project field pagination repeated %q", fieldID)
			}
			seen[fieldID] = true
			kind, known := issueCustomFieldTypes[d.Field.Type.ID]
			valueType := d.Field.Type.ID
			field := ChoiceField{Name: d.Field.Name, IssueType: kind, ValueType: valueType,
				Multi: strings.HasSuffix(valueType, "[*]"), Required: !d.CanBeEmpty,
				Date:         valueType == "date" || valueType == "date and time",
				OptionLabels: map[string]string{}, Unsupported: !known}
			if d.Condition != nil {
				condition := &FieldCondition{ShowForNull: d.Condition.ShowForNullValue}
				if d.Condition.Field != nil && d.Condition.Field.Field != nil {
					condition.Controller = d.Condition.Field.Field.Name
				}
				for _, value := range d.Condition.Values {
					if value.Name != "" {
						condition.AllowedValues = append(condition.AllowedValues, value.Name)
					}
				}
				field.Condition = condition
			}
			for _, value := range d.DefaultValues {
				name := value.Name
				if strings.HasPrefix(field.ValueType, "user[") {
					name = value.Login
				}
				if name != "" {
					field.DefaultValues = append(field.DefaultValues, name)
				}
			}
			if d.Bundle != nil {
				for _, v := range d.Bundle.Values {
					if !v.Archived && v.Name != "" {
						field.Options = append(field.Options, v.Name)
					}
				}
				for _, u := range d.Bundle.Users {
					if u.Login != "" {
						field.Options = append(field.Options, u.Login)
						if u.FullName != "" {
							field.OptionLabels[u.Login] = u.FullName + " (@" + u.Login + ")"
						}
					}
				}
			}
			// Value types without an enumerated choice set use their own typed editor.
			// Include unsupported definitions explicitly so editors can
			// surface them rather than silently losing required fields.
			out = append(out, field)
		}
		if len(page) < pageSize {
			break
		}
	}
	cache.mu.Lock()
	if cache.fields == nil {
		cache.fields = map[string][]ChoiceField{}
	}
	cache.fields[shortName] = cloneChoiceFields(out)
	if cache.fetchedAt == nil {
		cache.fetchedAt = make(map[string]time.Time)
	}
	cache.fetchedAt[shortName] = time.Now()
	cache.mu.Unlock()
	return out, nil
}

func cloneChoiceFields(fields []ChoiceField) []ChoiceField {
	copyFields := append([]ChoiceField(nil), fields...)
	for i := range copyFields {
		field := &copyFields[i]
		field.DefaultValues = append([]string(nil), field.DefaultValues...)
		field.Options = append([]string(nil), field.Options...)
		if field.OptionLabels != nil {
			labels := make(map[string]string, len(field.OptionLabels))
			for key, value := range field.OptionLabels {
				labels[key] = value
			}
			field.OptionLabels = labels
		}
		if field.Condition != nil {
			condition := *field.Condition
			condition.AllowedValues = append([]string(nil), condition.AllowedValues...)
			field.Condition = &condition
		}
	}
	return copyFields
}

func IsScalarField(kind string) bool {
	switch kind {
	case "float", "integer", "string", "text", "period", "date and time":
		return true
	}
	return false
}

func selectedFieldPayload(field SelectedField) map[string]interface{} {
	var value interface{}
	switch {
	case field.DateValue != nil:
		value = *field.DateValue
	case field.ValueType == "date":
		value = nil
	case IsScalarField(field.ValueType):
		value = field.ScalarValue
	case field.Multi || strings.HasPrefix(field.IssueType, "Multi"):
		entries := make([]map[string]string, 0, len(field.Values))
		key := "name"
		if strings.HasPrefix(field.ValueType, "user[") {
			key = "login"
		}
		for _, v := range field.Values {
			entries = append(entries, map[string]string{key: v})
		}
		value = entries
	case len(field.Values) > 0:
		key := "name"
		if strings.HasPrefix(field.ValueType, "user[") {
			key = "login"
		}
		value = map[string]string{key: field.Values[0]}
	}
	return map[string]interface{}{"name": field.Name, "$type": field.IssueType, "value": value}
}

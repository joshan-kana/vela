package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"github.com/joshan-kana/vela/apps/tui/statefile"
)

type CustomStatesMap map[string][]string
type CustomPrioritiesMap map[string][]string
type CustomTypesMap map[string][]string
type FilteredStatesMap map[string][]string
type FilteredPrioritiesMap map[string][]string
type ActionsMap map[string][]ActionConfig

// Config represents the application configuration.
type Config struct {
	fileBaseline        []byte
	managedFields       map[string]json.RawMessage
	URL                 string                `json:"url"`
	Token               string                `json:"token"`
	Servers             []ServerConfig        `json:"servers,omitempty"`
	PageSize            int                   `json:"page_size" nix:"setting" minimum:"1"`
	MaxIssues           int                   `json:"max_issues" nix:"setting" minimum:"1"`
	Fields              []string              `json:"fields" nix:"setting"`
	FieldsMode          string                `json:"fields_mode" nix:"setting"`
	CustomTypes         CustomTypesMap        `json:"custom_types" nix:"setting"`
	CustomPriorities    CustomPrioritiesMap   `json:"custom_priorities" nix:"setting"`
	CustomStates        CustomStatesMap       `json:"custom_states" nix:"setting"`
	WorkTypes           []string              `json:"work_types" nix:"setting"`
	FilteredStates      FilteredStatesMap     `json:"filtered_states" nix:"setting"`
	FilteredPriorities  FilteredPrioritiesMap `json:"filtered_priorities" nix:"setting"`
	SortColumn          string                `json:"sort_column" nix:"setting"`
	SortDirection       string                `json:"sort_direction" nix:"setting"`
	FavoriteViews       map[string]string     `json:"favorite_views,omitempty"`
	MyWorkQueries       map[string]string     `json:"my_work_queries,omitempty" nix:"setting"`
	ActivityFilters     []string              `json:"activity_filters,omitempty" nix:"setting"`
	ActivitySortOrder   string                `json:"activity_sort_order,omitempty" nix:"setting"`
	RenderMarkdown      bool                  `json:"render_markdown" nix:"setting"`
	BoardsOptions       map[string][]string   `json:"boards_options,omitempty" nix:"setting"`
	BoardsFieldName     map[string]string     `json:"boards_field_name,omitempty" nix:"setting"`
	FilepickerSortBy    string                `json:"filepicker_sort_by,omitempty" nix:"setting"`
	FilepickerSortOrder string                `json:"filepicker_sort_order,omitempty" nix:"setting"`
	FilepickerLastDir   string                `json:"filepicker_last_dir,omitempty"`
	Actions             ActionsMap            `json:"actions,omitempty" nix:"setting"`
	ImageViewer         string                `json:"image_viewer,omitempty" nix:"setting"`
	VcsBaseURL          string                `json:"vcs_base_url,omitempty" nix:"setting"`
	BrowserCommand      string                `json:"browser_command,omitempty" nix:"setting"`
	GitLabCommand       string                `json:"gitlab_command,omitempty" nix:"setting"`
	Theme               string                `json:"theme" nix:"setting"`
	Keybindings         map[string][]string   `json:"keybindings,omitempty" nix:"setting"`
	UsernameSeparator   string                `json:"username_separator,omitempty" nix:"setting"`
}

// GetCustomStates returns the list of custom states for the given project.
// A missing project uses only explicitly configured options; the server owns choices.
func (cfg *Config) GetCustomStates(projectCode string) []string {
	if cfg == nil || len(cfg.CustomStates) == 0 {
		return nil
	}
	if projectCode != "" {
		if states, ok := cfg.CustomStates[projectCode]; ok && len(states) > 0 {
			return states
		}
	}
	if states, ok := cfg.CustomStates["default"]; ok && len(states) > 0 {
		return states
	}
	return nil
}

// GetCustomPriorities returns the list of custom priorities for the given project.
// A missing project uses only explicitly configured options; the server owns choices.
func (cfg *Config) GetCustomPriorities(projectCode string) []string {
	if cfg == nil || len(cfg.CustomPriorities) == 0 {
		return nil
	}
	if projectCode != "" {
		if priorities, ok := cfg.CustomPriorities[projectCode]; ok && len(priorities) > 0 {
			return priorities
		}
	}
	if priorities, ok := cfg.CustomPriorities["default"]; ok && len(priorities) > 0 {
		return priorities
	}
	return nil
}

// GetBoardsFieldName returns the configured boards/sprint custom field name for a project.
func (cfg *Config) GetBoardsFieldName(projectCode string) string {
	if cfg == nil || len(cfg.BoardsFieldName) == 0 {
		return ""
	}
	if projectCode != "" {
		if name, ok := cfg.BoardsFieldName[projectCode]; ok && name != "" {
			return name
		}
	}
	if name, ok := cfg.BoardsFieldName["default"]; ok && name != "" {
		return name
	}
	return ""
}

// GetCustomTypes returns the list of custom types for the given project.
// A missing project uses only explicitly configured options; the server owns choices.
func (cfg *Config) GetCustomTypes(projectCode string) []string {
	if cfg == nil || len(cfg.CustomTypes) == 0 {
		return nil
	}
	if projectCode != "" {
		if types, ok := cfg.CustomTypes[projectCode]; ok && len(types) > 0 {
			return types
		}
	}
	if types, ok := cfg.CustomTypes["default"]; ok && len(types) > 0 {
		return types
	}
	return nil
}

// GetFilteredStates returns the list of filtered states for the given project.
func (cfg *Config) GetFilteredStates(projectCode string) []string {
	if cfg == nil || len(cfg.FilteredStates) == 0 {
		return nil
	}
	key := projectCode
	if key == "" {
		key = "default"
	}
	if states, ok := cfg.FilteredStates[key]; ok {
		return states
	}
	if states, ok := cfg.FilteredStates["default"]; ok {
		return states
	}
	return cfg.GetCustomStates(projectCode)
}

// GetFilteredPriorities returns the list of filtered priorities for the given project.
func (cfg *Config) GetFilteredPriorities(projectCode string) []string {
	if cfg == nil || len(cfg.FilteredPriorities) == 0 {
		return nil
	}
	key := projectCode
	if key == "" {
		key = "default"
	}
	if priorities, ok := cfg.FilteredPriorities[key]; ok {
		return priorities
	}
	if priorities, ok := cfg.FilteredPriorities["default"]; ok {
		return priorities
	}
	return cfg.GetCustomPriorities(projectCode)
}

// GetActions returns the list of custom actions for the given project.
// If projectCode is empty or not found, it falls back to the "default" key,
// and finally to nil.
func (cfg *Config) GetActions(projectCode string) []ActionConfig {
	if cfg == nil || len(cfg.Actions) == 0 {
		return nil
	}
	if projectCode != "" {
		if actions, ok := cfg.Actions[projectCode]; ok && len(actions) > 0 {
			return actions
		}
	}
	if actions, ok := cfg.Actions["default"]; ok && len(actions) > 0 {
		return actions
	}
	return nil
}

// SetFilteredStates sets the filtered states for the given project.
func (cfg *Config) SetFilteredStates(projectCode string, states []string) {
	if cfg == nil {
		return
	}
	if cfg.FilteredStates == nil {
		cfg.FilteredStates = make(FilteredStatesMap)
	}
	key := projectCode
	if key == "" {
		key = "default"
	}
	cfg.FilteredStates[key] = states
}

// SetFilteredPriorities sets the filtered priorities for the given project.
func (cfg *Config) SetFilteredPriorities(projectCode string, priorities []string) {
	if cfg == nil {
		return
	}
	if cfg.FilteredPriorities == nil {
		cfg.FilteredPriorities = make(FilteredPrioritiesMap)
	}
	key := projectCode
	if key == "" {
		key = "default"
	}
	cfg.FilteredPriorities[key] = priorities
}

// GetFavoriteView retrieves the view owned by one authenticated account.
func (cfg *Config) GetFavoriteView(accountKey string) string {
	if cfg == nil || accountKey == "" {
		return ""
	}
	return cfg.FavoriteViews[accountKey]
}

// SetFavoriteView sets the selected view for one authenticated account.
func (cfg *Config) SetFavoriteView(accountKey string, view string) {
	if cfg == nil || accountKey == "" {
		return
	}
	if cfg.FavoriteViews == nil {
		cfg.FavoriteViews = make(map[string]string)
	}
	if view == "" {
		delete(cfg.FavoriteViews, accountKey)
	} else {
		cfg.FavoriteViews[accountKey] = view
	}
}

type ActionCommand struct {
	Type   string   `json:"type"`
	Field  string   `json:"field,omitempty"`
	Value  string   `json:"value,omitempty"`
	Values []string `json:"values,omitempty"`
}

type ActionConfig struct {
	Name     string          `json:"name"`
	Shortcut string          `json:"shortcut"`
	Commands []ActionCommand `json:"commands"`
}

type ServerConfig struct {
	Name              string `json:"name,omitempty"`
	URL               string `json:"url"`
	Token             string `json:"token"`
	VcsBaseURL        string `json:"vcs_base_url,omitempty"`
	UsernameSeparator string `json:"username_separator,omitempty"`
}

const (
	DefaultPageSize  = 20
	DefaultMaxIssues = 500
)

var DefaultFields = []string{"ID", "Summary", "Project", "Updated"}

// Automatic columns are selected from the fields present on loaded issues.
// Older configs without this mode retain their saved list during migration.
func (cfg *Config) AutoIssueFields() bool {
	if cfg == nil {
		return true
	}
	if _, managed := cfg.managedFields["fields"]; managed {
		return false
	}
	return cfg.FieldsMode == "auto" || cfg.FieldsMode == "" && len(cfg.Fields) == 0
}

// DefaultOpenCommand returns the platform command used to open URLs and files.
func DefaultOpenCommand() string {
	switch runtime.GOOS {
	case "darwin":
		return "open"
	case "windows":
		return "rundll32 url.dll,FileProtocolHandler"
	default:
		return "xdg-open"
	}
}

// LoadLocalConfig reads writable preferences without requiring optional managed
// actions or shortcuts to validate. Authentication credentials live only here.
func LoadLocalConfig() (*Config, error) {
	return loadConfig()
}

// LoadConfig preserves the exact file observed by the caller. An independent
// re-read here would make its baseline newer than its in-memory values.
func LoadConfig() (*Config, error) {
	cfg, err := loadConfig()
	if err != nil {
		return cfg, err
	}
	if err := applyManagedSettings(cfg); err != nil {
		return cfg, err
	}
	return cfg, ValidateActionBindings(cfg.Actions, cfg.Keybindings)
}

func loadConfig() (*Config, error) {
	configPath, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	configDir := filepath.Dir(configPath)

	// Ensure the directory exists
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return &Config{
			PageSize:        DefaultPageSize,
			MaxIssues:       DefaultMaxIssues,
			Fields:          DefaultFields,
			FieldsMode:      "auto",
			ActivityFilters: []string{"Comments"},
			RenderMarkdown:  true,
			Theme:           "terminal",
		}, err
	}

	// Default config
	cfg := &Config{
		PageSize:        DefaultPageSize,
		MaxIssues:       DefaultMaxIssues,
		Fields:          DefaultFields,
		FieldsMode:      "auto",
		ActivityFilters: []string{"Comments"},
		RenderMarkdown:  true,
		BrowserCommand:  DefaultOpenCommand(),
		Theme:           "terminal",
	}

	// Check if file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// File does not exist, save the default config
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return cfg, err
		}
		if err := writePrivateConfig(configPath, data); err != nil {
			return cfg, err
		}
		cfg.fileBaseline = data
		return cfg, nil
	}

	// A managed config symlink is read-only; never change permissions on its target.
	managed := false
	if info, err := os.Lstat(configPath); err != nil {
		return cfg, err
	} else if info.Mode()&os.ModeSymlink != 0 {
		managed = true
	} else if err := os.Chmod(configPath, 0600); err != nil {
		return cfg, err
	}

	// File exists, read and parse it
	data, err := os.ReadFile(configPath)
	if err != nil {
		return cfg, err
	}

	fileCfg := Config{
		RenderMarkdown: true,
	}
	if err := json.Unmarshal(data, &fileCfg); err != nil {
		// If JSON is malformed, return default config
		return cfg, err
	}

	// If page_size, max_issues, fields, custom_types, custom_priorities, or custom_states is not set or invalid, set to default and write back
	needsWrite := false
	if fileCfg.PageSize <= 0 {
		fileCfg.PageSize = DefaultPageSize
		needsWrite = true
	}
	if fileCfg.BrowserCommand == "" {
		fileCfg.BrowserCommand = DefaultOpenCommand()
		needsWrite = true
	}
	if fileCfg.MaxIssues <= 0 {
		fileCfg.MaxIssues = DefaultMaxIssues
		needsWrite = true
	}
	if fileCfg.FieldsMode == "" {
		// An old saved list cannot be distinguished from an intentionally
		// chosen default. Preserve it rather than discarding user intent.
		if len(fileCfg.Fields) > 0 {
			fileCfg.FieldsMode = "manual"
		} else {
			fileCfg.FieldsMode = "auto"
		}
		needsWrite = true
	} else if fileCfg.FieldsMode != "auto" && fileCfg.FieldsMode != "manual" {
		return &fileCfg, fmt.Errorf("unknown fields_mode %q (expected auto or manual)", fileCfg.FieldsMode)
	}
	if len(fileCfg.Fields) == 0 {
		fileCfg.Fields = DefaultFields
		needsWrite = true
	}
	if fileCfg.ActivityFilters == nil {
		fileCfg.ActivityFilters = []string{"Comments"}
		needsWrite = true
	}
	if fileCfg.Theme == "" {
		fileCfg.Theme = "terminal"
		needsWrite = true
	}

	fileCfg.fileBaseline = data
	if needsWrite && !managed {
		// The normal compare-and-swap path retains unsupported fields and
		// never replaces a newer external edit during normalization.
		if err := SaveConfig(&fileCfg); err != nil {
			return &fileCfg, fmt.Errorf("cannot normalize configuration: %w", err)
		}
	}

	return &fileCfg, nil
}

// JSON formatting and object member order are not configuration changes.
func sameConfigValue(a, b json.RawMessage) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	var left, right any
	if err := json.Unmarshal(a, &left); err != nil {
		return false
	}
	if err := json.Unmarshal(b, &right); err != nil {
		return false
	}
	return reflect.DeepEqual(left, right)
}

// SaveConfig applies only local changes, preserving unrelated edits made by
// the user or another terminal. Concurrent changes to the same field conflict.
func SaveConfig(cfg *Config) error {
	if cfg == nil {
		return fmt.Errorf("cannot save a nil configuration")
	}
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	desired, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if len(cfg.managedFields) > 0 {
		var proposed, original map[string]json.RawMessage
		if err := json.Unmarshal(desired, &proposed); err != nil {
			return err
		}
		if err := json.Unmarshal(cfg.fileBaseline, &original); err != nil {
			return err
		}
		for name, active := range cfg.managedFields {
			if !sameConfigValue(proposed[name], active) {
				return fmt.Errorf("%q is managed declaratively; change it in Nix", name)
			}
			if previous, exists := original[name]; exists {
				proposed[name] = previous
			} else {
				delete(proposed, name)
			}
		}
		desired, err = json.Marshal(proposed)
		if err != nil {
			return err
		}
	}
	return statefile.WithLock(path, false, func() error {
		current, readErr := os.ReadFile(path)
		if readErr != nil && !os.IsNotExist(readErr) {
			return readErr
		}
		data := desired
		if len(cfg.fileBaseline) > 0 {
			var baselineFields, desiredFields, currentFields map[string]json.RawMessage
			if err := json.Unmarshal(cfg.fileBaseline, &baselineFields); err != nil {
				return fmt.Errorf("cannot compare existing configuration: %w", err)
			}
			if err := json.Unmarshal(desired, &desiredFields); err != nil {
				return err
			}
			if len(current) > 0 {
				if err := json.Unmarshal(current, &currentFields); err != nil {
					return fmt.Errorf("configuration changed to invalid JSON; refusing to replace it: %w", err)
				}
			} else {
				currentFields = map[string]json.RawMessage{}
			}
			for key, proposed := range desiredFields {
				previous := baselineFields[key]
				if sameConfigValue(previous, proposed) {
					continue
				}
				if !sameConfigValue(currentFields[key], previous) && !sameConfigValue(currentFields[key], proposed) {
					return fmt.Errorf("configuration field %q changed in another terminal; reload settings before saving", key)
				}
				currentFields[key] = proposed
			}
			for key, previous := range baselineFields {
				if _, exists := desiredFields[key]; exists {
					continue
				}
				// Preserve extension keys not represented by this version of
				// Config. Omitting an unknown key is not a user deletion.
				known := false
				typ := reflect.TypeOf(Config{})
				for i := 0; i < typ.NumField(); i++ {
					tag := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
					if tag == key {
						known = true
						break
					}
				}
				if !known {
					continue
				}
				if !sameConfigValue(currentFields[key], previous) {
					return fmt.Errorf("configuration field %q changed in another terminal; reload settings before saving", key)
				}
				delete(currentFields, key)
			}
			data, err = json.MarshalIndent(currentFields, "", "  ")
			if err != nil {
				return err
			}
		} else if len(current) > 0 {
			// Callers that never loaded this file have no baseline from which
			// to distinguish another instance's preferences.
			return fmt.Errorf("configuration already exists; load it before replacing settings")
		}
		// The live settings retain only changes the caller loaded or
		// explicitly made. An external keybinding edit is applied by the
		// separately validated reload path, never by saving an unrelated field.
		if err := writePrivateConfig(path, data); err != nil {
			return err
		}
		cfg.fileBaseline = append([]byte(nil), desired...)
		return nil
	})
}

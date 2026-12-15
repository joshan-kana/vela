package ui

import "github.com/joshan-kana/vela/apps/tui/config"

// The directory chooser is usable even with read-only settings, but a
// preference change must never pretend that it was persisted.
func saveFilepickerPreferences(cfg *config.Config, sortBy, sortOrder, directory string) error {
	oldBy, oldOrder, oldDir := cfg.FilepickerSortBy, cfg.FilepickerSortOrder, cfg.FilepickerLastDir
	cfg.FilepickerSortBy, cfg.FilepickerSortOrder, cfg.FilepickerLastDir = sortBy, sortOrder, directory
	if err := config.SaveConfig(cfg); err != nil {
		cfg.FilepickerSortBy, cfg.FilepickerSortOrder, cfg.FilepickerLastDir = oldBy, oldOrder, oldDir
		return err
	}
	return nil
}

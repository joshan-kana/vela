package actionkeys

import "testing"

func TestSingleKeyBindingsUsePortableTerminalCharacters(t *testing.T) {
	for _, key := range []string{"x", " ", "?", "ctrl+y", "alt+k", "tab", "enter", "esc"} {
		if !ValidKey(key) {
			t.Errorf("usable shortcut %q rejected", key)
		}
	}
	for _, key := range []string{"\t", "\r", "\n", "\x1b", "\x00", "\x7f", "é", "😀", "ctrl+c"} {
		if ValidKey(key) {
			t.Errorf("unusable or nonportable shortcut %q accepted", key)
		}
		if err := Validate(map[string][]string{"detail.comment": {key}}); err == nil {
			t.Errorf("unusable shortcut %q accepted for comment action", key)
		}
	}
}

package ui

import (
	"strings"
	"testing"
)

func TestFilePickerChromeSanitizesLocalPaths(t *testing.T) {
	payload := "/tmp/evil\x1b]52;c;YWJj\a\u202e"
	requireSafe := func(label, view string) {
		t.Helper()
		if strings.Contains(view, "\x1b]52;") || strings.Contains(view, "YWJj\a") || strings.Contains(view, "\u202e") {
			t.Fatalf("%s emitted terminal controls: %q", label, view)
		}
		if !strings.Contains(view, "evil") || !strings.Contains(view, "�") {
			t.Fatalf("%s lost sanitized path content: %q", label, view)
		}
	}

	detail := newDetailModel(nil, nil)
	detail.width, detail.height = 80, 24
	detail.filepicker.CurrentDirectory = payload
	requireSafe("detail picker directory", detail.renderFilePickerPopup())

	form := newFormModel(nil, nil)
	form.width, form.height = 80, 24
	form.filepicker.CurrentDirectory = payload
	requireSafe("form picker directory", form.renderFilePickerPopup())

	z := newZoxideOverlay()
	z.active = true
	z.paths = []string{payload}
	requireSafe("zoxide directory list", z.render(80, 24))
}

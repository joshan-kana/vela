package ui

import "testing"

func TestSafeAttachmentFilename(t *testing.T) {
	cases := map[string]string{
		"report.pdf":     "report.pdf",
		"../private.txt": "private.txt",
		"..\\image.png":  "image.png",
		"":               "attachment",
		"../../":         "attachment",
	}
	for input, expected := range cases {
		if got := safeAttachmentFilename(input); got != expected {
			t.Errorf("%q: got %q expected %q", input, got, expected)
		}
	}
}

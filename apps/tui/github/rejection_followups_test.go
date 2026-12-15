package github

import "testing"

func TestOnlyDefiniteGitHubClientErrorsAreClassifiedAsRejected(t *testing.T) {
	for _, tc := range []struct {
		output   string
		rejected bool
	}{
		{"gh: Validation failed (HTTP 422)", true},
		{"gh: Resource not accessible (HTTP 403)", true},
		{"gh: Missing endpoint (HTTP 404)", true},
		{"gh: Timeout (HTTP 408)", false},
		{"gh: Head conflict (HTTP 409)", false},
		{"gh: Too many requests (HTTP 429)", false},
		{"gh: Server error (HTTP 500)", false},
		{"network read: connection reset", false},
	} {
		if got := definiteHTTPRejection(tc.output); got != tc.rejected {
			t.Errorf("wrong outcome classification for %q: %v", tc.output, got)
		}
	}
}

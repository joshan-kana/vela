package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/github"
)

func benchmarkReviewModel() githubModel {
	m := newGithubModel()
	m.width, m.height = 120, 35
	m.ref = github.Ref{Owner: "example", Repo: "independent", Number: 23}
	m.pull = &github.Pull{Number: 23, Title: "A significant client change", State: "open", Head: github.Head{SHA: "abc123"},
		Body: strings.Repeat("Reviewable explanation about the update. ", 100)}
	m.account = "example-reviewer"
	return m
}

func BenchmarkGitHubFileListRender(b *testing.B) {
	m := benchmarkReviewModel()
	m.pane = reviewFiles
	for i := range 500 {
		m.files = append(m.files, github.File{Filename: fmt.Sprintf("src/feature/component-%04d.go", i), Status: "modified", Additions: i%10 + 2, Deletions: 1})
	}
	m.selected = 250
	hint := func(string) string { return "1" }
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.view(hint)
	}
}
func BenchmarkGitHubLargeDiffRender(b *testing.B) {
	m := benchmarkReviewModel()
	m.pane = reviewFiles
	m.inDiff = true
	m.files = []github.File{{Filename: "src/core/feature.go", Status: "modified", Patch: "@@ -1,10000 +1,10000 @@\n+valid text patch"}}
	for i := range 10000 {
		m.diff = append(m.diff, diffEntry{text: fmt.Sprintf("+return featureEnabled && featureConfigured && patchLineNumber == %d // long code line", i), number: i + 1, side: "RIGHT"})
	}
	m.selected = 5000
	hint := func(string) string { return "1" }
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.view(hint)
	}
}
func BenchmarkGitHubKeyboardNavigation(b *testing.B) {
	m := benchmarkReviewModel()
	m.pane = reviewFiles
	for i := range 500 {
		m.files = append(m.files, github.File{Filename: fmt.Sprintf("src/file-%04d.go", i)})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next, _ := m.update(tea.KeyMsg{Type: tea.KeyDown})
		m = next
		if m.selected >= 499 {
			m.selected = 0
		}
	}
}

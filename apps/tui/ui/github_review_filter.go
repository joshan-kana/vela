package ui

import (
	"path"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// A local filter only changes the visible order of already-loaded records.
// Stable source indices continue to identify files and review threads.
func (m githubModel) visibleIndices() []int {
	if strings.TrimSpace(m.filterQuery) == "" {
		count := m.paneCount()
		indices := make([]int, count)
		for i := range indices {
			indices[i] = i
		}
		return indices
	}
	var candidates []string
	switch m.pane {
	case reviewFiles:
		for _, item := range m.files {
			candidates = append(candidates, item.Filename+" "+item.Status)
		}
	case reviewCommits:
		for _, item := range m.commits {
			candidates = append(candidates, item.SHA+" "+item.Commit.Message)
		}
	case reviewThreads:
		for _, item := range m.threads {
			candidates = append(candidates, item.Path)
		}
	case reviewChecks:
		for _, item := range m.checks {
			candidates = append(candidates, item.Name+" "+item.Status+" "+item.Conclusion)
		}
		for _, item := range m.statuses {
			candidates = append(candidates, item.Name+" "+item.Status+" "+item.Conclusion)
		}
	}
	type match struct{ index, score int }
	matches := make([]match, 0, len(candidates))
	for i, item := range candidates {
		if score, ok := fuzzyScore(m.filterQuery, item); ok {
			if m.pane == reviewFiles {
				query := strings.TrimSpace(m.filterQuery)
				filename := m.files[i].Filename
				switch {
				case strings.EqualFold(filename, query):
					score += 2_000
				case strings.EqualFold(path.Base(filename), query):
					score += 1_000
				}
			}
			matches = append(matches, match{index: i, score: score})
		}
	}
	if strings.TrimSpace(m.filterQuery) != "" {
		sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	}
	indices := make([]int, len(matches))
	for i, item := range matches {
		indices[i] = item.index
	}
	return indices
}

func (m *githubModel) openFilter() {
	if m.pane != reviewFiles && m.pane != reviewCommits && m.pane != reviewThreads && m.pane != reviewChecks {
		return
	}
	m.findPrevious = m.filterQuery
	m.findPreviousSelection = m.selected
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "Filter loaded files, commits, threads or checks..."
	input.Width = max(12, m.width-10)
	input.SetValue(m.filterQuery)
	input.Focus()
	m.findInput = input
	m.findActive = true
	m.selected = 0
}

func (m *githubModel) clearFilter() {
	m.filterQuery = ""
	m.findPrevious = ""
	m.findActive = false
	m.findInput.Blur()
	m.selected = 0
}

func (m *githubModel) updateFilter(key tea.KeyMsg) tea.Cmd {
	switch key.String() {
	case "esc":
		m.filterQuery = m.findPrevious
		m.selected = m.findPreviousSelection
		m.findActive = false
		m.findInput.Blur()
		return nil
	case "enter":
		m.findActive = false
		m.findInput.Blur()
		m.selected = min(m.selected, max(0, len(m.visibleIndices())-1))
		return nil
	}
	previous := m.findInput.Value()
	next, cmd := m.findInput.Update(key)
	m.findInput = next
	if previous != next.Value() {
		m.filterQuery = next.Value()
		m.selected = 0
	}
	return cmd
}
func filteredIndex(indices []int, value int) int {
	for i, index := range indices {
		if index == value {
			return i
		}
	}
	return 0
}

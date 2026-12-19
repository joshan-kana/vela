package ui

import (
	"fmt"
	"sync"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

// Fetch each bounded My Work source independently, then join in source
// order. The cap applies per source: a busy first project must not hide every
// other source. Combining searches into one server query would change the
// semantics of saved searches containing negations or grouped expressions.
func fetchWorkIssues(client *ytcli.Client, queries []string, limit, pageSize int) ([]ytcli.Issue, error) {
	if client == nil {
		return nil, fmt.Errorf("YouTrack client is not configured")
	}
	if limit <= 0 {
		limit = 100
	}
	if pageSize <= 0 {
		pageSize = 42
	}
	pageSize = min(pageSize, 42)
	pages := make([][]ytcli.Issue, len(queries))
	failures := make([]error, len(queries))
	var group sync.WaitGroup
	slots := make(chan struct{}, 4)
	for index, query := range queries {
		group.Add(1)
		go func(index int, query string) {
			defer group.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			var issues []ytcli.Issue
			for len(issues) < limit {
				top := min(pageSize, limit-len(issues))
				batch, err := client.ListIssueSummaries("", query, top, len(issues))
				if err != nil {
					failures[index] = fmt.Errorf("my work query %d: %w", index+1, err)
					return
				}
				issues = append(issues, batch...)
				if len(batch) < top {
					break
				}
			}
			pages[index] = issues
		}(index, query)
	}
	group.Wait()
	for _, err := range failures {
		if err != nil {
			return nil, err
		}
	}
	seen := map[string]bool{}
	all := make([]ytcli.Issue, 0)
	for _, batch := range pages {
		for _, issue := range batch {
			id := issue.ID
			if id == "" {
				id = issue.IDReadable
			}
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			all = append(all, issue)
		}
	}
	return all, nil
}

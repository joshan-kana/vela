package ui

import (
	"fmt"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func insertAtCursor(ti textinput.Model, text string) textinput.Model {
	val := ti.Value()
	pos := ti.Position()
	runes := []rune(val)
	if pos < 0 {
		pos = 0
	}
	if pos > len(runes) {
		pos = len(runes)
	}
	newRunes := append(runes[:pos], append([]rune(text), runes[pos:]...)...)
	ti.SetValue(string(newRunes))
	ti.SetCursor(pos + len([]rune(text)))
	return ti
}

func (m detailModel) openEditorCmd(content string, readOnly bool) tea.Cmd {
	editorParts, err := splitCommand(os.Getenv("EDITOR"))
	if err != nil {
		return func() tea.Msg {
			return editorFinishedMsg{err: err}
		}
	}
	if len(editorParts) == 0 {
		editorParts = []string{defaultEditorCommand()}
	}

	prefix := "vela-comment-*.md"
	if readOnly {
		prefix = "vela-view-*.md"
	}

	tempFile, err := os.CreateTemp("", prefix)
	if err != nil {
		return func() tea.Msg {
			return editorFinishedMsg{err: err}
		}
	}

	if _, err := tempFile.WriteString(content); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return func() tea.Msg {
			return editorFinishedMsg{err: err}
		}
	}
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempFile.Name())
		return func() tea.Msg {
			return editorFinishedMsg{err: err}
		}
	}

	bin := editorParts[0]
	args := append(editorParts[1:], tempFile.Name())

	c := exec.Command(bin, args...)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMsg{tempPath: tempFile.Name(), err: err, readOnly: readOnly}
	})
}

var gitlabMRRegex = regexp.MustCompile(`\b([a-zA-Z0-9-._]+/[a-zA-Z0-9-._]+)!([0-9]+)\b`)
var githubPRRegex = regexp.MustCompile(`\b([a-zA-Z0-9-._]+/[a-zA-Z0-9-._]+)#([0-9]+)\b`)

func guessVcsBaseURL() string {
	// Try ~/.ssh/config first
	if home, err := os.UserHomeDir(); err == nil {
		sshConfigPath := filepath.Join(home, ".ssh", "config")
		if data, err := os.ReadFile(sshConfigPath); err == nil {
			// Find Host gitlab... or HostName gitlab...
			lines := strings.Split(string(data), "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "Host ") {
					host := strings.TrimSpace(strings.TrimPrefix(line, "Host "))
					if strings.Contains(host, "gitlab.") && !strings.Contains(host, "*") {
						return "https://" + host
					}
				}
				if strings.HasPrefix(line, "HostName ") {
					host := strings.TrimSpace(strings.TrimPrefix(line, "HostName "))
					if strings.Contains(host, "gitlab.") {
						return "https://" + host
					}
				}
			}
		}
	}
	// Fallback to gitlab.com
	return "https://gitlab.com"
}

func (m *detailModel) extractVCSChangeURLs(text string) []string {
	var urls []string
	seen := make(map[string]bool)

	// 1. Check for GitLab MR references: group/project!mr
	matches := gitlabMRRegex.FindAllStringSubmatch(text, -1)
	if len(matches) > 0 {
		var vcsBaseURL string
		if m.cfg != nil {
			// Try to find active server-specific VcsBaseURL
			var activeURL string
			if m.client != nil {
				activeURL = normalizeURL(m.client.GetConfiguredBaseURL())
			}
			if activeURL != "" {
				for _, s := range m.cfg.Servers {
					if normalizeURL(s.URL) == activeURL && s.VcsBaseURL != "" {
						vcsBaseURL = s.VcsBaseURL
						break
					}
				}
			}
			// Fall back to global VcsBaseURL
			if vcsBaseURL == "" && m.cfg.VcsBaseURL != "" {
				vcsBaseURL = m.cfg.VcsBaseURL
			}
		}

		// Expand env variables if any
		if vcsBaseURL != "" {
			vcsBaseURL = os.ExpandEnv(vcsBaseURL)
		}

		if vcsBaseURL == "" {
			vcsBaseURL = guessVcsBaseURL()
		}
		vcsBaseURL = strings.TrimSuffix(vcsBaseURL, "/")

		for _, match := range matches {
			if len(match) >= 3 {
				groupProj := match[1]
				mrID := match[2]
				u := fmt.Sprintf("%s/%s/-/merge_requests/%s", vcsBaseURL, groupProj, mrID)
				if !seen[u] {
					seen[u] = true
					urls = append(urls, u)
				}
			}
		}
	}

	// 2. Check for GitHub PR references: group/project#pr
	ghMatches := githubPRRegex.FindAllStringSubmatch(text, -1)
	for _, match := range ghMatches {
		if len(match) >= 3 {
			groupProj := match[1]
			prID := match[2]
			u := fmt.Sprintf("https://github.com/%s/pull/%s", groupProj, prID)
			if !seen[u] {
				seen[u] = true
				urls = append(urls, u)
			}
		}
	}

	return urls
}

type popupFinishedMsg struct {
	request detailRequest
	err     error
}

type browserFinishedMsg struct {
	request detailRequest
	err     error
	url     string
}

func (m detailModel) openPopupCmd(cmdStr string, urlStr string) tea.Cmd {
	request := m.requestIdentity()
	parts, err := splitCommand(cmdStr)
	if err != nil {
		return func() tea.Msg { return popupFinishedMsg{request: request, err: err} }
	}
	if len(parts) == 0 {
		return func() tea.Msg { return popupFinishedMsg{request: request, err: fmt.Errorf("empty command")} }
	}
	bin := parts[0]
	args := append(parts[1:], urlStr)
	c := exec.Command(bin, args...)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return popupFinishedMsg{request: request, err: err}
	})
}

func openBrowserCmd(request detailRequest, browserCmd string, urlStr string) tea.Cmd {
	return func() tea.Msg {
		parts, err := splitCommand(browserCmd)
		if err != nil {
			return browserFinishedMsg{request: request, err: err, url: urlStr}
		}
		if len(parts) == 0 {
			return browserFinishedMsg{request: request, err: fmt.Errorf("empty browser command"), url: urlStr}
		}
		bin := parts[0]
		args := append(parts[1:], urlStr)
		if err := runBrowserCommand(bin, args...); err != nil {
			return browserFinishedMsg{request: request, err: err, url: urlStr}
		}
		return browserFinishedMsg{request: request, url: urlStr}
	}
}

// youTrackIssueID reports whether urlStr is a YouTrack issue link on this
// server, returning the issue ID to open in-app.
func (m detailModel) youTrackIssueID(urlStr string) (string, bool) {
	baseURL, issueID := parseYouTrackURL(urlStr)
	if issueID == "" {
		return "", false
	}
	var serverURL string
	if m.client != nil {
		serverURL = m.client.GetConfiguredBaseURL()
	}
	if serverURL == "" || normalizeURL(serverURL) != normalizeURL(baseURL) {
		return "", false
	}
	return issueID, true
}

// openSelectedURL opens urlStr, navigating in-app for YouTrack issue links on
// this server and opening everything else via the configured browser/xdg.
func (m detailModel) openSelectedURL(urlStr string) (detailModel, tea.Cmd) {
	if issueID, ok := m.youTrackIssueID(urlStr); ok {
		m.mode = modeNormal
		return m, func() tea.Msg {
			return pushStateMsg{state: stateDetail, data: issueID}
		}
	}
	return m.openURL(urlStr)
}

func (m detailModel) openURL(urlStr string) (detailModel, tea.Cmd) {
	isGitLabMR := strings.Contains(urlStr, "/merge_requests/")
	var gitlabCmd string
	if m.cfg != nil {
		gitlabCmd = m.cfg.GitLabCommand
	}

	if isGitLabMR && gitlabCmd != "" {
		m.loading = true
		m.loadingText = "Launching GitLab TUI..."
		return m, m.openPopupCmd(gitlabCmd, urlStr)
	}

	browserCmd := config.DefaultOpenCommand()
	if m.cfg != nil && m.cfg.BrowserCommand != "" {
		browserCmd = m.cfg.BrowserCommand
	}
	m.loading = true
	m.loadingText = "Opening URL..."
	return m, openBrowserCmd(m.requestIdentity(), browserCmd, urlStr)
}

func (m detailModel) updateOpenURLMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "up", "k":
		m.openUrlCursor--
		if m.openUrlCursor < 0 {
			m.openUrlCursor = len(m.openUrls) - 1
		}
	case "down", "j":
		m.openUrlCursor++
		if m.openUrlCursor >= len(m.openUrls) {
			m.openUrlCursor = 0
		}
	case "enter":
		if len(m.openUrls) > 0 && m.openUrlCursor >= 0 && m.openUrlCursor < len(m.openUrls) {
			u := m.openUrls[m.openUrlCursor]
			m.mode = modeNormal
			return m.openSelectedURL(u)
		}
		m.mode = modeNormal
		return m, nil
	case "esc":
		m.mode = modeNormal
	default:
		// Ignore other keys inside URL select mode
	}
	return m, nil
}

func (m detailModel) updateClipboardURLMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "up", "k":
		m.yankUrlCursor--
		if m.yankUrlCursor < 0 {
			m.yankUrlCursor = len(m.yankUrls) - 1
		}
	case "down", "j":
		m.yankUrlCursor++
		if m.yankUrlCursor >= len(m.yankUrls) {
			m.yankUrlCursor = 0
		}
	case "enter":
		var copyCmd tea.Cmd
		if len(m.yankUrls) > 0 && m.yankUrlCursor >= 0 && m.yankUrlCursor < len(m.yankUrls) {
			text := m.yankUrls[m.yankUrlCursor]
			if err := clipboardWriteAll(text); err != nil {
				m.err = fmt.Errorf("failed to copy to clipboard: %w", err)
				m.errPopupShow = true
			} else {
				m.statusMessage = "Copied URL to clipboard!"
				m.statusMessageID++
				currentID := m.statusMessageID
				copyCmd = tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
					return clearStatusMsg{id: currentID}
				})
			}
		}
		m.mode = modeNormal
		return m, copyCmd
	case "esc":
		m.mode = modeNormal
	default:
		// Ignore other keys inside URL select mode
	}
	return m, nil
}

func (m detailModel) updateClipboardMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "i":
		var copyCmd tea.Cmd
		if m.issue != nil {
			text := m.issue.IDReadable
			if err := clipboardWriteAll(text); err != nil {
				m.err = fmt.Errorf("failed to copy to clipboard: %w", err)
				m.errPopupShow = true
			} else {
				m.statusMessage = "Copied issue ID to clipboard!"
				m.statusMessageID++
				currentID := m.statusMessageID
				copyCmd = tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
					return clearStatusMsg{id: currentID}
				})
			}
		}
		m.mode = modeNormal
		return m, copyCmd
	case "s":
		var copyCmd tea.Cmd
		if m.issue != nil {
			text := fmt.Sprintf("%s %s", m.issue.IDReadable, m.issue.Summary)
			if err := clipboardWriteAll(text); err != nil {
				m.err = fmt.Errorf("failed to copy to clipboard: %w", err)
				m.errPopupShow = true
			} else {
				m.statusMessage = "Copied ID and summary to clipboard!"
				m.statusMessageID++
				currentID := m.statusMessageID
				copyCmd = tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
					return clearStatusMsg{id: currentID}
				})
			}
		}
		m.mode = modeNormal
		return m, copyCmd
	case "d":
		var copyCmd tea.Cmd
		if m.issue != nil {
			text := m.issue.Description
			if err := clipboardWriteAll(text); err != nil {
				m.err = fmt.Errorf("failed to copy to clipboard: %w", err)
				m.errPopupShow = true
			} else {
				m.statusMessage = "Copied description to clipboard!"
				m.statusMessageID++
				currentID := m.statusMessageID
				copyCmd = tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
					return clearStatusMsg{id: currentID}
				})
			}
		}
		m.mode = modeNormal
		return m, copyCmd
	case "u":
		var copyCmd tea.Cmd
		var urls []string
		seen := make(map[string]bool)

		var baseURL string
		if m.client != nil {
			baseURL = client.GetConfiguredBaseURL()
		}
		if baseURL != "" {
			if !strings.HasSuffix(baseURL, "/") {
				baseURL += "/"
			}
		}

		// 1. Check description for any URL
		if m.issue != nil && m.issue.Description != "" {
			descUrls := extractURLs(m.issue.Description)
			for _, u := range descUrls {
				if !seen[u] {
					seen[u] = true
					urls = append(urls, u)
				}
			}
		}

		// 1b. Check all activities (comments and VCS changes) for URLs
		for _, act := range m.activities {
			if act.Type == "CommentActivityItem" {
				commentText := act.GetCommentText()
				if commentText != "" {
					for _, u := range extractURLs(commentText) {
						if !seen[u] {
							seen[u] = true
							urls = append(urls, u)
						}
					}
					for _, u := range m.extractVCSChangeURLs(commentText) {
						if !seen[u] {
							seen[u] = true
							urls = append(urls, u)
						}
					}
				}
			} else if act.Type == "VcsChangeActivityItem" {
				_, msgText, vcsURL := act.GetVcsChangeDetails()
				if msgText != "" {
					for _, u := range extractURLs(msgText) {
						if !seen[u] {
							seen[u] = true
							urls = append(urls, u)
						}
					}
					for _, u := range m.extractVCSChangeURLs(msgText) {
						if !seen[u] {
							seen[u] = true
							urls = append(urls, u)
						}
					}
				}
				if vcsURL != "" {
					if !seen[vcsURL] {
						seen[vcsURL] = true
						urls = append(urls, vcsURL)
					}
				}
			}
		}

		// 2. Add task URL
		if m.issue != nil && baseURL != "" {
			taskURL := baseURL + "issue/" + m.issue.IDReadable
			if !seen[taskURL] {
				seen[taskURL] = true
				urls = append(urls, taskURL)
			}
		}

		// 3. Add all tasks from Links section
		if m.issue != nil && baseURL != "" {
			for _, link := range m.issue.Links {
				for _, linked := range link.Issues {
					linkedURL := baseURL + "issue/" + linked.IDReadable
					if !seen[linkedURL] {
						seen[linkedURL] = true
						urls = append(urls, linkedURL)
					}
				}
			}
		}

		// 4. Add all attachment URLs
		if m.issue != nil && baseURL != "" {
			for _, att := range m.issue.Attachments {
				var attURL string
				if strings.HasPrefix(att.URL, "http://") || strings.HasPrefix(att.URL, "https://") {
					attURL = att.URL
				} else {
					trimmedURL := strings.TrimPrefix(att.URL, "/")
					attURL = baseURL + trimmedURL
				}
				if !seen[attURL] {
					seen[attURL] = true
					urls = append(urls, attURL)
				}
			}
		}

		if len(urls) == 0 {
			m.statusMessage = "No URLs found to yank!"
			m.statusMessageID++
			currentID := m.statusMessageID
			copyCmd = tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
				return clearStatusMsg{id: currentID}
			})
			m.mode = modeNormal
			return m, copyCmd
		} else if len(urls) == 1 {
			if err := clipboardWriteAll(urls[0]); err != nil {
				m.err = fmt.Errorf("failed to copy to clipboard: %w", err)
				m.errPopupShow = true
			} else {
				m.statusMessage = "Copied URL to clipboard!"
				m.statusMessageID++
				currentID := m.statusMessageID
				copyCmd = tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
					return clearStatusMsg{id: currentID}
				})
			}
			m.mode = modeNormal
			return m, copyCmd
		} else {
			m.yankUrls = urls
			m.yankUrlCursor = 0
			m.mode = modeYankUrlSelect
			return m, nil
		}
	case "c":
		var copyCmd tea.Cmd
		if m.activeViewport == 1 && len(m.activities) > 0 && m.commentsCursor >= 0 && m.commentsCursor < len(m.activities) {
			act := m.activities[m.commentsCursor]
			if act.Type == "CommentActivityItem" {
				text := act.GetCommentText()
				if err := clipboardWriteAll(text); err != nil {
					m.err = fmt.Errorf("failed to copy to clipboard: %w", err)
					m.errPopupShow = true
				} else {
					m.statusMessage = "Copied comment to clipboard!"
					m.statusMessageID++
					currentID := m.statusMessageID
					copyCmd = tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
						return clearStatusMsg{id: currentID}
					})
				}
			} else if act.Type == "VcsChangeActivityItem" {
				_, msgText, _ := act.GetVcsChangeDetails()
				if err := clipboardWriteAll(msgText); err != nil {
					m.err = fmt.Errorf("failed to copy to clipboard: %w", err)
					m.errPopupShow = true
				} else {
					m.statusMessage = "Copied VCS change to clipboard!"
					m.statusMessageID++
					currentID := m.statusMessageID
					copyCmd = tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
						return clearStatusMsg{id: currentID}
					})
				}
			}
		}
		m.mode = modeNormal
		return m, copyCmd
	case "esc":
		m.mode = modeNormal
	default:
		m.mode = modeNormal
	}
	return m, nil
}

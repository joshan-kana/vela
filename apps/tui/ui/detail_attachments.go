package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func extractURLs(text string) []string {
	matches := urlRegex.FindAllString(text, -1)
	var urls []string
	seen := make(map[string]bool)
	for _, u := range matches {
		// Clean trailing punctuation commonly present in text surrounding URLs
		for len(u) > 0 {
			last := u[len(u)-1]
			if last == '.' || last == ',' || last == ';' || last == '!' || last == '?' || last == ':' {
				u = u[:len(u)-1]
			} else if last == ')' && !strings.Contains(u, "(") {
				u = u[:len(u)-1]
			} else if last == ']' && !strings.Contains(u, "[") {
				u = u[:len(u)-1]
			} else {
				break
			}
		}
		if u != "" && !seen[u] {
			seen[u] = true
			urls = append(urls, u)
		}
	}
	return urls
}

func safeAttachmentFilename(name string) string {
	normalized := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if normalized == "" || normalized == "." || normalized == ".." {
		return "attachment"
	}
	return normalized
}

func (m *detailModel) downloadAndOpenFileCmd(att ytcli.Attachment) tea.Cmd {
	issueID := m.issueKey
	attachments := []ytcli.Attachment(nil)
	if m.issue != nil {
		if m.issue.IDReadable != "" {
			issueID = m.issue.IDReadable
		}
		attachments = append(attachments, m.issue.Attachments...)
	}
	client := m.client.Snapshot()
	request := m.requestIdentity()
	viewerSetting := ""
	if m.cfg != nil {
		viewerSetting = m.cfg.ImageViewer
	}

	return func() tea.Msg {
		if client == nil || client.GetConfiguredBaseURL() == "" {
			return openFileFinishedMsg{request: request, err: fmt.Errorf("YouTrack connection is not configured")}
		}
		result := func(err error) tea.Msg {
			return openFileFinishedMsg{request: request, err: err}
		}
		download := func(item ytcli.Attachment) (string, error) {
			path, err := attachmentCachePath(client.AccountStorageKey(), issueID, item)
			if err != nil {
				return "", err
			}
			pruneAttachmentCache(filepath.Dir(path))
			// Download on each open: an attachment can change without its name
			// changing, and different attachments can share the same name.
			if err := client.DownloadAttachment(item.URL, path); err != nil {
				return "", err
			}
			return path, nil
		}
		ext := strings.ToLower(filepath.Ext(att.Name))
		isImage := ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".bmp" || ext == ".webp"

		var cmd *exec.Cmd
		destPath := ""
		viewerParts, err := splitCommand(config.DefaultOpenCommand())
		if err != nil || len(viewerParts) == 0 {
			viewerParts = []string{"xdg-open"}
		}

		if isImage && viewerSetting != "" {
			var images []ytcli.Attachment
			selectedIndex := -1
			for _, item := range attachments {
				suffix := strings.ToLower(filepath.Ext(item.Name))
				if suffix != ".png" && suffix != ".jpg" && suffix != ".jpeg" &&
					suffix != ".gif" && suffix != ".bmp" && suffix != ".webp" {
					continue
				}
				if item.ID == att.ID && item.URL == att.URL {
					selectedIndex = len(images)
				}
				images = append(images, item)
			}
			if selectedIndex < 0 {
				selectedIndex = len(images)
				images = append(images, att)
			}

			var paths []string
			selectedPathIndex := -1
			for idx, item := range images {
				path, err := download(item)
				if err != nil {
					if idx == selectedIndex {
						return result(fmt.Errorf("failed to download attachment %s: %w", item.Name, err))
					}
					continue
				}
				if idx == selectedIndex {
					selectedPathIndex = len(paths)
					destPath = path
				}
				paths = append(paths, path)
			}
			if destPath == "" {
				return result(fmt.Errorf("selected attachment is unavailable"))
			}

			parts, err := splitCommand(viewerSetting)
			if err != nil {
				return result(fmt.Errorf("invalid image_viewer command: %w", err))
			}
			if len(parts) > 0 {
				viewerParts = parts
				viewerBase := filepath.Base(viewerParts[0])
				var args []string
				switch viewerBase {
				case "sxiv", "nsxiv":
					args = append(args, parts[1:]...)
					if selectedPathIndex >= 0 {
						args = append(args, "-n", strconv.Itoa(selectedPathIndex+1))
					}
					args = append(args, paths...)
				case "feh":
					args = append(args, parts[1:]...)
					args = append(args, "--start-at", destPath)
					args = append(args, paths...)
				case "imv":
					args = append(args, parts[1:]...)
					args = append(args, "-n", destPath)
					args = append(args, paths...)
				default:
					args = append(args, parts[1:]...)
					args = append(args, destPath)
					for index, path := range paths {
						if index != selectedPathIndex {
							args = append(args, path)
						}
					}
				}
				cmd = exec.Command(viewerParts[0], args...)
			} else {
				cmd = exec.Command(viewerParts[0], append(viewerParts[1:], destPath)...)
			}
		} else {
			var err error
			destPath, err = download(att)
			if err != nil {
				return result(fmt.Errorf("failed to download attachment: %w", err))
			}
			cmd = exec.Command(viewerParts[0], append(viewerParts[1:], destPath)...)
		}

		if err := cmd.Start(); err != nil {
			return result(fmt.Errorf("failed to open file with %s: %w", viewerParts[0], err))
		}
		go func() { _ = cmd.Wait() }()
		return openFileFinishedMsg{request: request, fileName: att.Name, filePath: destPath}
	}
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func (m detailModel) updateAttachmentDeleteMode(msg tea.KeyMsg, client *ytcli.Client) (res detailModel, cmd tea.Cmd) {

	switch msg.String() {
	case "y", "Y":
		if m.issue != nil && len(m.issue.Attachments) > 0 && m.attachmentsCursor >= 0 && m.attachmentsCursor < len(m.issue.Attachments) {
			m.loading = true
			m.loadingText = "Deleting attachment..."
			att := m.issue.Attachments[m.attachmentsCursor]
			return m, func() tea.Msg {
				err := client.DeleteAttachment(m.issue.IDReadable, att.ID)
				return detailActionFinishedMsg{requestKey: m.issueKey, requestVersion: m.requestVersion, requestServer: client.GetConfiguredBaseURL(), err: err}
			}
		}
		m.mode = modeNormal
	case "n", "N", "esc":
		m.mode = modeNormal
	}
	return m, nil
}

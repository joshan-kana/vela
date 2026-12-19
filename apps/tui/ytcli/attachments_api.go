package ytcli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// attachmentURLAllowed permits HTTPS, the configured server's own origin even
// when that server is plain HTTP (for example a LAN-hosted YouTrack), and
// loopback HTTP used by local development.
func attachmentURLAllowed(serverURL, target *url.URL) bool {
	if target == nil {
		return false
	}
	if target.Scheme == "https" {
		return true
	}
	if target.Scheme != "http" {
		return false
	}
	if serverURL != nil && serverURL.Scheme == "http" && strings.EqualFold(serverURL.Host, target.Host) {
		return true
	}
	switch target.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

func (c *Client) DownloadAttachment(attachmentURL string, destPath string) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	var downloadURL string
	if strings.HasPrefix(attachmentURL, "http://") || strings.HasPrefix(attachmentURL, "https://") {
		downloadURL = attachmentURL
	} else {
		baseURL := c.baseURL
		if !strings.HasSuffix(baseURL, "/") {
			baseURL += "/"
		}
		trimmedURL := strings.TrimPrefix(attachmentURL, "/")
		downloadURL = baseURL + trimmedURL
	}

	serverURL, err := url.Parse(c.baseURL)
	if err != nil {
		return err
	}
	targetURL, err := url.Parse(downloadURL)
	if err != nil {
		return err
	}
	allowed := func(u *url.URL) bool {
		return attachmentURLAllowed(serverURL, u)
	}
	if !allowed(targetURL) {
		return errors.New("attachment URL requires HTTPS outside local development")
	}
	req, err := http.NewRequest("GET", downloadURL, nil)
	if err != nil {
		return err
	}
	if targetURL.Scheme == serverURL.Scheme && strings.EqualFold(targetURL.Host, serverURL.Host) {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	client := &http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many attachment redirects")
			}
			if !allowed(request.URL) {
				return errors.New("attachment redirect requires HTTPS outside local development")
			}
			if request.URL.Scheme != serverURL.Scheme || !strings.EqualFold(request.URL.Host, serverURL.Host) {
				request.Header.Del("Authorization")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("download failed: status %d: %s", resp.StatusCode, string(body))
	}

	// Never truncate a previously downloaded file or follow a destination
	// symlink. Failed transfers leave the previous attachment intact.
	out, err := os.CreateTemp(filepath.Dir(destPath), ".yt-download-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(out.Name()) }()
	if err := out.Chmod(0600); err != nil {
		_ = out.Close()
		return err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), destPath)
}

// UploadAttachment uploads a file/image attachment to a YouTrack issue.
func (c *Client) UploadAttachment(issueID string, filename string, content []byte) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues/" + escapePathSegment(issueID) + "/attachments"

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return err
	}

	if _, err := part.Write(content); err != nil {
		return err
	}

	if err := writer.Close(); err != nil {
		return err
	}

	req, err := http.NewRequest("POST", apiURL, &body)
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{
		Timeout: 5 * time.Minute,
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		return parseAPIError(resp.StatusCode, respBody)
	}

	return nil
}

// DeleteAttachment deletes an attachment from a YouTrack issue.
func (c *Client) DeleteAttachment(issueID string, attachmentID string) error {
	c = c.Snapshot()
	if c.baseURL == "" || c.token == "" {
		return errors.New("missing YouTrack connection URL or token")
	}

	baseURL := c.baseURL
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	apiURL := baseURL + "api/issues/" + escapePathSegment(issueID) + "/attachments/" + escapePathSegment(attachmentID)

	req, err := c.newRequest("DELETE", apiURL, nil)
	if err != nil {
		return err
	}

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return err
	}

	if statusCode != http.StatusOK && statusCode != http.StatusNoContent && statusCode != http.StatusAccepted {
		return parseAPIError(statusCode, body)
	}

	return nil
}

// DeleteIssueLink deletes a link between two issues.

package ytcli

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestAttachmentRedirectNeverSharesYouTrackBearerWithOtherOrigin(t *testing.T) {
	var outsideAuthorization string
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		outsideAuthorization = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("attachment data"))
	}))
	defer outside.Close()
	var insideAuthorization string
	instance := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		insideAuthorization = r.Header.Get("Authorization")
		http.Redirect(w, r, outside.URL+"/asset", http.StatusFound)
	}))
	defer instance.Close()
	client := &Client{baseURL: instance.URL, token: "test-token"}
	target := filepath.Join(t.TempDir(), "asset.txt")
	if err := client.DownloadAttachment(instance.URL+"/attachment", target); err != nil {
		t.Fatal(err)
	}
	if insideAuthorization != "Bearer test-token" {
		t.Fatalf("same-server API request missing authentication: %q", insideAuthorization)
	}
	if outsideAuthorization != "" {
		t.Fatalf("credential escaped to attachment storage: %q", outsideAuthorization)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "attachment data" {
		t.Fatalf("redirected download failed: %q %v", data, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("download file must remain private: %v %v", info, err)
	}
}

func TestExternalAttachmentDoesNotReceiveBearer(t *testing.T) {
	var header string
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("public attachment"))
	}))
	defer external.Close()
	client := &Client{baseURL: "http://127.0.0.1:9991", token: "test-token"}
	target := filepath.Join(t.TempDir(), "external.txt")
	if err := client.DownloadAttachment(external.URL+"/attachment", target); err != nil {
		t.Fatal(err)
	}
	if header != "" {
		t.Fatal("bearer leaked to external attachment server")
	}
}

func TestAttachmentURLPolicyAllowsConfiguredPlainHTTPServer(t *testing.T) {
	server, err := url.Parse("http://youtrack.home:8080")
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		"http://youtrack.home:8080/api/files/1",
		"https://cdn.example.test/asset",
		"http://localhost:9000/asset",
	} {
		target, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !attachmentURLAllowed(server, target) {
			t.Errorf("expected %s to be allowed", raw)
		}
	}
	for _, raw := range []string{
		"http://evil.example.test/asset",
		"http://youtrack.home.evil.example.test:8080/asset",
		"ftp://youtrack.home:8080/asset",
	} {
		target, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if attachmentURLAllowed(server, target) {
			t.Errorf("expected %s to be rejected", raw)
		}
	}
	httpsServer, err := url.Parse("https://youtrack.example.test")
	if err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse("http://youtrack.example.test/asset")
	if err != nil {
		t.Fatal(err)
	}
	if attachmentURLAllowed(httpsServer, target) {
		t.Error("HTTPS server origin should not allow HTTP downgrade")
	}
}

package ytcli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/config"
)

func TestLaunchDirectoryNeverSuppliesCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("YOUTRACK_TOKEN", "")
	t.Setenv("YOUTRACK_BASE_URL", "")
	launch := t.TempDir()
	t.Chdir(launch)
	if err := os.WriteFile(filepath.Join(launch, ".env"), []byte("YOUTRACK_BASE_URL=https://wrong.example\nYOUTRACK_TOKEN=wrong-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if c := NewClient(); c.HasCredentials() {
		t.Fatal("credentials were loaded from the unrelated current directory")
	}
}

func TestEnvironmentCredentialsNeverPersistIntoSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("YOUTRACK_TOKEN", "runtime-only-secret")
	t.Setenv("YOUTRACK_BASE_URL", "https://runtime.example")
	c := NewClient()
	if c.token != "runtime-only-secret" {
		t.Fatal("explicit environment overrides were ignored")
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "runtime-only-secret") {
		t.Fatal("environment-provided credentials were persisted to disk")
	}
}

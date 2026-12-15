package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigurationWritesReplaceAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vela", "tui", "config.json")
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := &Config{URL: "https://example.youtrack.cloud", Token: "private", PageSize: 23}
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("secret file must be mode 0600: %v, %v", st, err)
	}
	cfg.Keybindings = map[string][]string{"detail.comment": {"x"}}
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	keys, err := ReadKeybindings()
	if err != nil || len(keys["detail.comment"]) != 1 || keys["detail.comment"][0] != "x" {
		t.Fatalf("persisted binding mismatch: %v, %v", keys, err)
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(files) != 2 || files[0].Name() != "config.json" || files[1].Name() != "config.json.lock" {
		t.Fatalf("temporary config files leaked or persistent advisory lock missing: %v, %v", files, err)
	}
}

func TestNeverReplaceDeclarativeConfigSymlink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	source := filepath.Join(t.TempDir(), "source.json")
	if err := os.WriteFile(source, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, path); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(&Config{PageSize: 10}); err == nil {
		t.Fatal("attempted to replace a declarative config symlink")
	}
	data, err := os.ReadFile(source)
	if err != nil || string(data) != "{}" {
		t.Fatal("declarative source was unexpectedly modified")
	}
}

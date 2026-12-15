package ytcli

import (
	"encoding/json"
	"github.com/joshan-kana/vela/apps/tui/config"
	"os"
	"testing"
)

func TestSavingAnotherLoginDoesNotDestroyPreviousServerAccount(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	client := NewClient()
	if err := client.SaveCredentials("https://fixture.example", "user-a"); err != nil {
		t.Fatal(err)
	}
	if err := client.SaveCredentials("https://fixture.example", "user-b"); err != nil {
		t.Fatal(err)
	}
	settings, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, server := range settings.Servers {
		found[server.Token] = true
	}
	if !found["user-a"] || !found["user-b"] {
		t.Fatalf("another account was replaced rather than retained (count=%d)", len(settings.Servers))
	}
}

func TestOptionalActionFailuresDoNotDiscardOrBlockCredentials(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.LoadLocalConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.URL = "https://fixture.example"
	cfg.Token = "first-token"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if !NewClient().HasCredentials() {
		t.Fatal("valid credentials did not load")
	}
	cfg.Actions = config.ActionsMap{"EX": {{Name: "Invalid", Shortcut: "x", Commands: []config.ActionCommand{{Type: "comment"}}}}}
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadConfig(); err == nil {
		t.Fatal("invalid quick action was silently accepted")
	}
	if client := NewClient(); !client.HasCredentials() || client.baseURL != cfg.URL || client.token != cfg.Token {
		t.Fatalf("invalid optional action caused loss of saved credentials: %+v", client)
	}
	if err := NewClient().SaveCredentials("https://other.example", "second-token"); err != nil {
		t.Fatalf("optional action prevented saving new credentials: %v", err)
	}
	local, err := config.LoadLocalConfig()
	if err != nil {
		t.Fatal(err)
	}
	if local.URL != "https://other.example" || local.Token != "second-token" || len(local.Actions["EX"]) != 1 {
		t.Fatal("saving another account erased prior preferences or saved credentials")
	}
}

func TestManagedActionFailuresDoNotDiscardOrBlockCredentials(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.LoadLocalConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.URL, cfg.Token = "https://fixture.example", "first-token"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	managed, err := config.ManagedPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managed, []byte(`{"actions":{"EX":[{"name":"Invalid","shortcut":"x","commands":[{"type":"comment"}]}]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadConfig(); err == nil {
		t.Fatal("invalid managed action was silently accepted")
	}
	if client := NewClient(); !client.HasCredentials() || client.baseURL != cfg.URL || client.token != cfg.Token {
		t.Fatal("managed action blocked authentication")
	}
	if err := NewClient().SaveCredentials("https://other.example", "second-token"); err != nil {
		t.Fatalf("managed action blocked saving credentials: %v", err)
	}
	if _, err := config.LoadConfig(); err == nil {
		t.Fatal("saving credentials incorrectly concealed invalid managed actions")
	}
}

func TestCorruptLocalConfigurationStillRefusesCredentialWrites(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := config.LoadLocalConfig(); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{ "url":`), 0600); err != nil {
		t.Fatal(err)
	}
	if NewClient().HasCredentials() {
		t.Fatal("malformed local JSON supplied unverified credentials")
	}
	if err := NewClient().SaveCredentials("https://fixture.example", "secret"); err == nil {
		t.Fatal("credential save overwrote corrupted local configuration")
	}
}

func TestInvalidOptionalSettingsStillAllowSavedCredentials(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.URL, cfg.Token = "https://fixture.example.test", "saved-token"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	for _, broken := range []string{`"actions":"bad shape"`, `"keybindings":false`, `"fields":42`, `"servers":"broken"`} {
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]json.RawMessage
		if err := json.Unmarshal(original, &values); err != nil {
			t.Fatal(err)
		}
		var setting map[string]json.RawMessage
		if err := json.Unmarshal([]byte("{"+broken+"}"), &setting); err != nil {
			t.Fatal(err)
		}
		for key, value := range setting {
			values[key] = value
		}
		data, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadConfig(); err == nil {
			t.Fatalf("invalid optional preference %s was accepted", broken)
		}
		client := NewClient()
		if !client.HasCredentials() || client.GetConfiguredBaseURL() != cfg.URL || client.token != cfg.Token {
			t.Fatalf("invalid optional setting %s hid valid credentials", broken)
		}
		if err := client.SaveCredentials("https://new.example.test", "new-token"); err == nil {
			t.Fatalf("credential save overwrote incompatible optional setting %s", broken)
		}
		if saved, err := os.ReadFile(path); err != nil || string(saved) != string(data) {
			t.Fatalf("credential save modified invalid settings: %v", err)
		}
		if err := os.WriteFile(path, original, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCredentialReaderRejectsInvalidCredentialFieldsAndJSON(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := config.LoadLocalConfig(); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"url":14,"token":"saved"}`, `{"url":"https://fixture.example","token":[]}`, `{"url":`} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := config.ReadCredentials(); err == nil {
			t.Fatalf("accepted invalid credential configuration %q", raw)
		}
		if NewClient().HasCredentials() {
			t.Fatal("invalid credentials were treated as usable")
		}
	}
}

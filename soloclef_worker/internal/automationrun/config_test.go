package automationrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/websearch"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// secretFile is a file holding a secret, as a deployment mounts one.
func secretFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func complete(t *testing.T) map[string]string {
	return map[string]string{
		Enabled: "true", AppRedisURL: "redis://valkey:6379/0",
		EmbeddingModel: "embed", EmbeddingDimension: "1024",
		QdrantCollection: "chunks", QdrantHNSWEf: "128", QdrantQuantized: "false",
		NCBITool: "soloclef", Brand: "Soloclef Notes", MaxSteps: "40",
		SecretKeyFile: secretFile(t, "fake-secret-key"), SandboxEnabled: "false",
		FiguresResvg: "/usr/local/bin/resvg", FiguresFontDir: "/usr/local/share/figures/fonts",
	}
}

// The deployment's own search keys are optional: none is a deployment
// where everyone adds their own. A file named must be there.
func TestTheServersSearchKeysAreOptional(t *testing.T) {
	cfg, err := LoadConfig(env(complete(t)))
	if err != nil || len(cfg.WebServerKeys) != 0 {
		t.Fatalf("none: %v %v", cfg.WebServerKeys, err)
	}
	settings := complete(t)
	settings[ExaAPIKeyFile] = secretFile(t, "server-exa-key")
	cfg, err = LoadConfig(env(settings))
	if err != nil || len(cfg.WebServerKeys) != 1 || cfg.WebServerKeys[websearch.Exa] != "server-exa-key" {
		t.Fatalf("Exa's: %v %v", cfg.WebServerKeys, err)
	}
	settings[TavilyAPIKeyFile] = "/nonexistent/tavily"
	if _, err := LoadConfig(env(settings)); err == nil || !strings.Contains(err.Error(), TavilyAPIKeyFile) {
		t.Errorf("a key file that is not there: %v", err)
	}
}

// The API tier's Valkey password is optional: unset, the URL is used as
// given; named, it is written into the URL; a file that cannot be used is
// named in the report, which never repeats the password.
func TestTheAppValkeyPasswordIsReadFromItsFile(t *testing.T) {
	cfg, err := LoadConfig(env(complete(t)))
	if err != nil || cfg.AppRedisURL != "redis://valkey:6379/0" {
		t.Fatalf("none: %q %v", cfg.AppRedisURL, err)
	}
	settings := complete(t)
	settings[AppRedisPasswordFile] = secretFile(t, "app-valkey-pw")
	cfg, err = LoadConfig(env(settings))
	if err != nil || cfg.AppRedisURL != "redis://default:app-valkey-pw@valkey:6379/0" {
		t.Fatalf("named: %q %v", cfg.AppRedisURL, err)
	}
	settings[AppRedisURL] = "redis://default:inline-secret@valkey:6379/0"
	_, err = LoadConfig(env(settings))
	if err == nil || !strings.Contains(err.Error(), AppRedisURL+" carries a password") {
		t.Errorf("two passwords: %v", err)
	}
	if err != nil && (strings.Contains(err.Error(), "inline-secret") || strings.Contains(err.Error(), "app-valkey-pw")) {
		t.Errorf("the report repeats a password: %v", err)
	}
	settings[AppRedisURL], settings[AppRedisPasswordFile] = "redis://valkey:6379/0", "/nonexistent/valkey"
	if _, err := LoadConfig(env(settings)); err == nil || !strings.Contains(err.Error(), AppRedisPasswordFile) {
		t.Errorf("a file that is not there: %v", err)
	}
}

func TestTheSwitchIsAlwaysRequiredAndTheRestOnlyWhenItIsOn(t *testing.T) {
	if _, err := LoadConfig(env(nil)); err == nil || !strings.Contains(err.Error(), Enabled) {
		t.Errorf("an unset switch: %v", err)
	}
	// Off, nothing else is read: a deployment without automations sets one
	// variable.
	if cfg, err := LoadConfig(env(map[string]string{Enabled: "false"})); err != nil || cfg.Enabled {
		t.Errorf("off: %+v %v", cfg, err)
	}
	cfg, err := LoadConfig(env(complete(t)))
	if err != nil || !cfg.Enabled || cfg.EmbeddingDimension != 1024 || cfg.QdrantHNSWEf != 128 || cfg.MaxSteps != 40 || cfg.NCBIEmail != "" {
		t.Errorf("on: %+v %v", cfg, err)
	}
}

// Everything missing is reported at once, by name, and nothing is given a
// default.
func TestEveryMissingSettingIsNamedAtOnce(t *testing.T) {
	_, err := LoadConfig(env(map[string]string{Enabled: "true", QdrantQuantized: "true", EmbeddingDimension: "many"}))
	if err == nil {
		t.Fatal("an incomplete configuration was accepted")
	}
	for _, name := range []string{AppRedisURL, EmbeddingModel, EmbeddingDimension, QdrantCollection, QdrantHNSWEf, QdrantRescore, QdrantOversampling, NCBITool, Brand, MaxSteps, SecretKeyFile, SandboxEnabled, FiguresResvg, FiguresFontDir} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the error does not name %s: %v", name, err)
		}
	}
	// How a search uses quantized vectors is asked only of a collection
	// that holds them.
	settings := complete(t)
	settings[QdrantQuantized], settings[QdrantRescore], settings[QdrantOversampling] = "true", "true", "2.5"
	if cfg, err := LoadConfig(env(settings)); err != nil || !cfg.QdrantRescore || cfg.QdrantOversampling != 2.5 {
		t.Errorf("quantized: %+v %v", cfg, err)
	}
}

// What a run reads an account's mail and Drive with, and makes artifacts
// with: each optional group is whole or absent, never half.
func TestTheConnectedAccountsAndArtifactSettings(t *testing.T) {
	settings := complete(t)
	cfg, err := LoadConfig(env(settings))
	if err != nil || cfg.SecretKey != "fake-secret-key" || cfg.MicrosoftMailClientID != "" || cfg.GoogleClientID != "" ||
		cfg.NextcloudURL != "" || cfg.SandboxEnabled || cfg.VisionModel != "" || len(cfg.PodcastVoices) != 0 ||
		cfg.FiguresResvg != "/usr/local/bin/resvg" || cfg.FiguresFontDir != "/usr/local/share/figures/fonts" {
		t.Fatalf("the least a deployment may say: %+v %v", cfg, err)
	}

	settings[MicrosoftMailClientID], settings[MicrosoftMailTenant] = "fake-client", "common"
	settings[MicrosoftMailClientSecretFile] = secretFile(t, "fake-microsoft-secret")
	settings[GoogleClientID], settings[GoogleClientSecretFile] = "fake.apps.googleusercontent.com", secretFile(t, "fake-google-secret")
	settings[NextcloudURL] = "https://cloud.example/nc"
	settings[VisionModel], settings[PodcastVoices] = "vision-model", " af_heart, am_adam ,"
	settings[SandboxEnabled], settings[SandboxURL], settings[SandboxAPIKeyFile] = "true", "http://sandbox:8080/", secretFile(t, "fake-sandbox-key")
	settings[SandboxCPU], settings[SandboxMemory] = "2", "6Gi"
	settings[SandboxIdleTTL], settings[SandboxCommandTimeout], settings[SandboxMaxPerAccount] = "600", "120", "3"
	cfg, err = LoadConfig(env(settings))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MicrosoftMailClientSecret != "fake-microsoft-secret" || cfg.MicrosoftMailTenant != "common" || cfg.GoogleClientSecret != "fake-google-secret" ||
		cfg.NextcloudURL != "https://cloud.example/nc" || strings.Join(cfg.PodcastVoices, "|") != "af_heart|am_adam" || !cfg.SandboxEnabled {
		t.Errorf("read as %+v", cfg)
	}
	if box := cfg.Sandbox; box.URL != "http://sandbox:8080" || box.APIKey != "fake-sandbox-key" || box.IdleTTL != 10*time.Minute ||
		box.CommandTimeout != 2*time.Minute || box.MaxPerAccount != 3 || box.CPU != "2" || box.Memory != "6Gi" {
		t.Errorf("the sandbox read as %+v", box)
	}

	for name, change := range map[string]func(map[string]string){
		"half a Microsoft registration":       func(s map[string]string) { delete(s, MicrosoftMailTenant) },
		"half a Google project":               func(s map[string]string) { delete(s, GoogleClientSecretFile) },
		"a Nextcloud that is not an address":  func(s map[string]string) { s[NextcloudURL] = "cloud.example" },
		"a sandbox with no address":           func(s map[string]string) { delete(s, SandboxURL) },
		"a sandbox with no memory limit":      func(s map[string]string) { delete(s, SandboxMemory) },
		"a secret key file that is not there": func(s map[string]string) { s[SecretKeyFile] = "/nonexistent/secret" },
		"an empty secret key file":            func(s map[string]string) { s[SecretKeyFile] = secretFile(t, "") },
	} {
		changed := map[string]string{}
		for key, value := range settings {
			changed[key] = value
		}
		change(changed)
		if _, err := LoadConfig(env(changed)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

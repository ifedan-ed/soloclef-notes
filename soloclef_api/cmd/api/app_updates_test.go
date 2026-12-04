package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/appupdates"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/testpostgres"
)

// appUpdatesDatabase names a throwaway Postgres. **Every account and every
// update in it is deleted** (internal/testpostgres).
const appUpdatesDatabase = "SOLOCLEF_API_TEST_APPUPDATES_DATABASE"

// signingFiles writes a key and a code signing certificate shaped like the
// app's (self-signed, Digital Signature, Code Signing) and returns their
// paths.
func signingFiles(t *testing.T) (keyPath, certPath string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "soloclef test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(48 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	p8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	keyPath, certPath = filepath.Join(dir, "key.pem"), filepath.Join(dir, "cert.pem")
	write(t, keyPath, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: p8})))
	write(t, certPath, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	return keyPath, certPath
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// exportFolder is a minimal `npx expo export` folder for iOS with its
// public app config beside it, asking updatesURL.
func exportFolder(t *testing.T, updatesURL string) (dir, configPath string) {
	t.Helper()
	dir = t.TempDir()
	write(t, filepath.Join(dir, "_expo/static/js/ios/entry-1.hbc"), "the bundle")
	write(t, filepath.Join(dir, "assets/0a328cd9c1afd0afe8e3b1ec5165b1b4"), "a picture")
	write(t, filepath.Join(dir, "metadata.json"), `{"version":0,"bundler":"metro","fileMetadata":{"ios":{"bundle":"_expo/static/js/ios/entry-1.hbc","assets":[{"path":"assets/0a328cd9c1afd0afe8e3b1ec5165b1b4","ext":"png"}]}}}`)
	configPath = filepath.Join(t.TempDir(), "app-config.json")
	write(t, configPath, `{"name":"Soloclef","version":"1.2.2","updates":{"url":"`+updatesURL+`"}}`)
	return dir, configPath
}

// The actions and flags are checked before the database is touched.
func TestAppUpdatesRefusesWhatItCannotRun(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		action string
		args   []string
		want   string
	}{
		{"publish-all", nil, "usage:"},
		{"publish", []string{"stray"}, `unexpected "stray"`},
		{"publish", nil, "-dir and -config are required"},
		{"delete", nil, "-id is required"},
	} {
		var out bytes.Buffer
		err := runAppUpdates(ctx, &out, nil, "https://notes.example", c.action, c.args, time.Now())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %v: %v, want %q", c.action, c.args, err, c.want)
		}
	}
	// A config that asks Expo's server is refused before any key is read.
	dir, cfg := exportFolder(t, "https://u.expo.dev/c5500914-b4c4-4c50-a647-45e607ec1c5b")
	err := runAppUpdates(ctx, &bytes.Buffer{}, nil, "https://notes.example", "publish",
		[]string{"-dir", dir, "-config", cfg, "-platform", "ios", "-channel", "production", "-runtime", "rt"}, time.Now())
	if err == nil || !strings.Contains(err.Error(), "not this server's") {
		t.Fatalf("a config for Expo: %v", err)
	}
}

// Publish, list, prune and delete against a real database: a publish to a
// runtime no build has asked about is refused unless -unseen-ok, a dry run
// stores nothing, and what is stored is served by the store.
func TestAppUpdatesPublishesListsAndPrunes(t *testing.T) {
	pool := testpostgres.Open(t, appUpdatesDatabase)
	testpostgres.Exec(t, pool, `TRUNCATE app_update_files, app_updates, app_update_assets, app_update_runtimes`)
	store := appupdates.NewStore(pool)
	ctx := context.Background()
	const public = "https://notes.example"
	keyPath, certPath := signingFiles(t)
	dir, cfg := exportFolder(t, public+appupdates.ManifestPath)
	run := func(action string, extra ...string) (string, error) {
		var out bytes.Buffer
		args := extra
		if action == "publish" {
			args = append([]string{"-dir", dir, "-config", cfg, "-platform", "ios", "-channel", "production", "-runtime", "rt1",
				"-keyid", "main", "-key", keyPath, "-certificate", certPath, "-message", "m", "-commit", "abc"}, extra...)
		}
		err := runAppUpdates(ctx, &out, store, public, action, args, time.Now())
		return out.String(), err
	}

	if _, err := run("publish"); err == nil || !strings.Contains(err.Error(), "no ios build on channel production has asked") {
		t.Fatalf("a runtime nobody asked about: %v", err)
	}
	out, err := run("publish", "-unseen-ok", "-dry")
	if err != nil || !strings.Contains(out, "Would publish update") {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	if _, ok, _ := store.Latest(ctx, "production", "ios", "rt1"); ok {
		t.Fatal("a dry run stored an update")
	}
	if err := store.Asked(ctx, "production", "ios", "rt1"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if out, err = run("publish"); err != nil || !strings.Contains(out, "Published update") {
			t.Fatalf("publish: %v\n%s", err, out)
		}
	}
	id := regexp.MustCompile(`Published update (\S+):`).FindStringSubmatch(out)[1]
	row, ok, err := store.Latest(ctx, "production", "ios", "rt1")
	if err != nil || !ok || row.ID != id || !strings.Contains(string(row.Body), public+appupdates.AssetPrefix) {
		t.Fatalf("latest: %v %v %+v", ok, err, row)
	}

	if out, err = run("list"); err != nil || !strings.Contains(out, "update "+id) || !strings.Contains(out, "abc") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if out, err = run("prune", "-keep", "1"); err != nil || !strings.Contains(out, "Removed 1 older updates and 0 files") {
		t.Fatalf("prune: %v\n%s", err, out)
	}
	if out, err = run("delete", "-id", id); err != nil || !strings.Contains(out, "Deleted "+id) {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	if out, err = run("prune", "-keep", "1"); err != nil || !strings.Contains(out, "0 older updates and 2 files") {
		t.Fatalf("prune after the delete: %v\n%s", err, out)
	}
}

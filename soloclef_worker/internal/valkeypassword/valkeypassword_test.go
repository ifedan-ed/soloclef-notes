package valkeypassword

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"

	"git.danvics.com/danvics/soloclef/soloclef_worker/internal/testredis"
)

const (
	urlSetting  = "SOLOCLEF_WORKER_REDIS_URL"
	fileSetting = "SOLOCLEF_WORKER_REDIS_PASSWORD_FILE"
)

// write puts content in a file of its own and returns the file's path.
func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Unset is "this server has no password": the URL is used exactly as given.
func TestNoFileLeavesTheURLAsGiven(t *testing.T) {
	got, err := Apply(urlSetting, "redis://valkey:6379/0", fileSetting, "  ")
	if err != nil || got != "redis://valkey:6379/0" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// The password is written for "default", percent-encoded, without the line
// ending the file was written with, and the rest of the URL is unchanged.
func TestThePasswordIsWrittenForTheDefaultUser(t *testing.T) {
	got, err := Apply(urlSetting, "redis://valkey:6379/3?dial_timeout=2s", fileSetting, write(t, "p@ss/w:rd?#\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	options, err := redis.ParseURL(got)
	if err != nil {
		t.Fatalf("go-redis cannot parse the result: %v", err)
	}
	if options.Username != "default" || options.Password != "p@ss/w:rd?#" || options.Addr != "valkey:6379" || options.DB != 3 {
		t.Errorf("user %q password %q addr %q db %d", options.Username, options.Password, options.Addr, options.DB)
	}
	if options.DialTimeout.String() != "2s" {
		t.Errorf("the URL's options were lost: %v", options.DialTimeout)
	}
}

// A user the URL names (an ACL user) is the one the password is for.
func TestAUserTheURLNamesIsKept(t *testing.T) {
	got, err := Apply(urlSetting, "redis://worker@valkey:6379/0", fileSetting, write(t, "pw\n"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(got)
	if password, _ := parsed.User.Password(); parsed.User.Username() != "worker" || password != "pw" {
		t.Errorf("got %q", got)
	}
}

func TestWhatCannotBeUsedIsRefusedWithoutRepeatingAPassword(t *testing.T) {
	directory := t.TempDir()
	for name, test := range map[string]struct{ address, path, want string }{
		"an absent file":  {"redis://valkey:6379/0", filepath.Join(directory, "absent"), fileSetting + " names"},
		"an empty file":   {"redis://valkey:6379/0", write(t, "\r\n"), "which is empty"},
		"a directory":     {"redis://valkey:6379/0", directory, "which cannot be read"},
		"no host":         {"not a url inline-secret", write(t, "from-the-file"), urlSetting + " must be a URL with a host"},
		"two passwords":   {"redis://default:inline-secret@valkey:6379/0", write(t, "from-the-file"), "give the password once"},
		"an unparsed URL": {"redis://valkey:6379/%zz inline-secret", write(t, "from-the-file"), urlSetting + " must be a URL"},
	} {
		got, err := Apply(urlSetting, test.address, fileSetting, test.path)
		if err == nil || got != "" || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, test.want)
			continue
		}
		if strings.Contains(err.Error(), "inline-secret") || strings.Contains(err.Error(), "from-the-file") {
			t.Errorf("%s: the error repeats a password: %v", name, err)
		}
	}
}

// Against the throwaway server SOLOCLEF_WORKER_TEST_REDIS names. When
// SOLOCLEF_WORKER_TEST_REDIS_PASSWORD is set the server was started with
// that --requirepass: the password lets the client in, and no password or
// a wrong one does not. When it is unset the server has no password, and a
// client given one as "default" is let in all the same, which is what lets
// the clients be given the password before the server is. Only PING is
// sent: nothing is written or emptied.
func TestAClientWithThePasswordIsLetIn(t *testing.T) {
	address := os.Getenv(testredis.Variable)
	if address == "" {
		t.Skipf("set %s to a throwaway Valkey", testredis.Variable)
	}
	serverPassword := os.Getenv("SOLOCLEF_WORKER_TEST_REDIS_PASSWORD")
	ping := func(password string) error {
		target := address
		if password != "" {
			var err error
			if target, err = Apply(urlSetting, address, fileSetting, write(t, password+"\n")); err != nil {
				t.Fatal(err)
			}
		}
		options, err := redis.ParseURL(target)
		if err != nil {
			t.Fatal(err)
		}
		client := redis.NewClient(options)
		defer func() { _ = client.Close() }()
		return client.Ping(context.Background()).Err()
	}
	if serverPassword == "" {
		if err := ping("any-password-before-the-server-has-one"); err != nil {
			t.Fatalf("a server with no password refused AUTH default: %v", err)
		}
		return
	}
	if err := ping(serverPassword); err != nil {
		t.Fatalf("the server's own password was refused: %v", err)
	}
	if err := ping(""); err == nil {
		t.Error("a client with no password was let in")
	}
	if err := ping(serverPassword + "-wrong"); err == nil {
		t.Error("a client with a wrong password was let in")
	}
}

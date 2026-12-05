// Package valkeypassword writes a Valkey server's password, read from the
// file a setting names, into that server's URL, so every client parsed from
// the URL afterwards authenticates with it.
//
// The password is for the user the URL names, or for "default" when it
// names none. AUTH (and HELLO 3 AUTH) as "default" is accepted both by a
// server that requires that password and by one that has no password yet,
// so a deployment can give its clients the password before its server.
//
// The API tier does the same for its own two URLs (soloclef_api
// internal/config); the two modules share no package for it.
package valkeypassword

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Apply returns address with the password from the file the setting
// fileSetting names written into it, for the URL setting urlSetting.
// path is that setting's value: empty means the server has no password and
// address is returned exactly as given. A file that cannot be read or is
// empty, a URL with no host, or a URL that carries a password of its own
// as well, is an error naming the settings. Neither the URL nor the
// password is ever in an error, because a URL given with a password in it
// must not reach a log.
//
// It is called once, at start: nothing here is read per request.
func Apply(urlSetting, address, fileSetting, path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return address, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("%s names %q, which cannot be read", fileSetting, path)
	}
	// The line ending `echo` or an editor leaves is not part of the
	// password; whitespace around it is dropped as every secret file's is.
	password := strings.TrimSpace(string(content))
	if password == "" {
		return "", fmt.Errorf("%s names %q, which is empty", fileSetting, path)
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("%s must be a URL with a host (redis://host:6379/0) when %s is set", urlSetting, fileSetting)
	}
	user := "default"
	if parsed.User != nil {
		if _, inline := parsed.User.Password(); inline {
			return "", fmt.Errorf("%s carries a password and %s is set: give the password once", urlSetting, fileSetting)
		}
		if named := parsed.User.Username(); named != "" {
			user = named
		}
	}
	parsed.User = url.UserPassword(user, password)
	return parsed.String(), nil
}

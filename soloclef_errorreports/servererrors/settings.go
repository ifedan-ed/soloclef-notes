package servererrors

import (
	"errors"
	"fmt"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_errorreports/dsn"
)

// Settings say whether a process reports its own errors and where to.
type Settings struct {
	// Enabled is <prefix>ERROR_REPORTS_ENABLED: required, exactly "true" or
	// "false". With false nothing else is read and nothing is sent.
	Enabled bool
	// DSN is the contents of the file <prefix>ERROR_REPORTS_SERVER_DSN_FILE
	// names: the collector's project for the server's own errors. A file,
	// so `docker inspect` does not print the key.
	DSN string
	// Environment is <prefix>ERROR_REPORTS_ENVIRONMENT, what every report is
	// filed under ("production", "staging").
	Environment string
}

// LoadSettings reads one process's settings under its own prefix
// ("SOLOCLEF_WORKER_", "SOLOCLEF_INDEX_"), or names every problem at once.
// The API reads the same three, and the relay's, in its own config package.
func LoadSettings(env func(string) string, prefix string) (Settings, error) {
	var problems []string
	get := func(name string) string { return strings.TrimSpace(env(prefix + name)) }

	var s Settings
	switch get("ERROR_REPORTS_ENABLED") {
	case "true":
		s.Enabled = true
	case "false":
		return s, nil
	case "":
		return s, fmt.Errorf("configuration: %sERROR_REPORTS_ENABLED is required (true or false)", prefix)
	default:
		return s, fmt.Errorf("configuration: %sERROR_REPORTS_ENABLED must be true or false", prefix)
	}

	if s.Environment = get("ERROR_REPORTS_ENVIRONMENT"); s.Environment == "" {
		problems = append(problems, prefix+"ERROR_REPORTS_ENVIRONMENT is required when "+prefix+"ERROR_REPORTS_ENABLED is true")
	}
	if path := get("ERROR_REPORTS_SERVER_DSN_FILE"); path == "" {
		problems = append(problems, prefix+"ERROR_REPORTS_SERVER_DSN_FILE is required when "+prefix+"ERROR_REPORTS_ENABLED is true")
	} else if value, problem := dsn.ReadFile(path); problem != "" {
		problems = append(problems, prefix+"ERROR_REPORTS_SERVER_DSN_FILE names "+path+", which "+problem)
	} else {
		s.DSN = value
	}
	if len(problems) > 0 {
		return Settings{}, errors.New("configuration: " + strings.Join(problems, "; "))
	}
	return s, nil
}

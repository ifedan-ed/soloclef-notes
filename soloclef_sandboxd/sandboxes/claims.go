package sandboxes

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// # The record of a claimed spare
//
// A sandbox made for its thread carries the thread's key, account and time
// to live in its labels, and Adopt reads them back after a restart. A spare
// is made before anyone asks for it, so its labels can only say "spare",
// and Docker's labels cannot be changed afterwards. When a spare is handed
// to a thread, the thread's facts are written here, in a file named by the
// container's id in a directory of the service's own (a volume): Adopt reads
// a spare-labelled container with a record as that thread's sandbox, and one
// without as a spare nobody was given.
//
// The record is written, and made durable, before the spare is handed out,
// so a crash at any later moment leaves a container whose owner is known. A
// crash before it leaves an unclaimed spare, which nobody has used and the
// next start removes. The record goes when its container does; any a crash
// left behind are removed at the next start.
//
// The directory is the service's alone: no sandbox mounts it, so nothing
// run in a sandbox can change which account its container counts against.

// claim is one record: what the labels of a sandbox made for its thread
// would have said.
type claim struct {
	Kind           Kind   `json:"kind"`
	Key            string `json:"key"`
	Account        string `json:"account"`
	IdleTTLSeconds int64  `json:"idleTtlSeconds"`
}

// claims is the directory of records.
type claims struct {
	dir string
}

// containerIDPattern is a container's id (the daemon's are hex): the only
// names records have, so a record's name can never be a path.
var containerIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,127}$`)

// recordSuffix marks a finished record; a file without it is one a crash
// left half-written, and is removed at the next start.
const recordSuffix = ".json"

// openClaims checks that the directory exists and can be written, so a
// volume mounted read-only, or not at all, stops the start instead of the
// first claim.
func openClaims(dir string) (*claims, error) {
	if dir == "" || !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("the claims directory %q must be an absolute path", dir)
	}
	probe, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return nil, fmt.Errorf("the claims directory %s cannot be written: %w", dir, err)
	}
	name := probe.Name()
	probe.Close()
	if err := os.Remove(name); err != nil {
		return nil, fmt.Errorf("the claims directory %s: %w", dir, err)
	}
	return &claims{dir: dir}, nil
}

func (c *claims) path(id string) (string, error) {
	if !containerIDPattern.MatchString(id) {
		return "", fmt.Errorf("%q is not a container's id", id)
	}
	return filepath.Join(c.dir, id+recordSuffix), nil
}

// save writes a record durably: beside its final name, synced, renamed over
// it, and the directory synced, so after a crash the record is either whole
// or absent.
func (c *claims) save(id string, record claim) error {
	final, err := c.path(id)
	if err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(c.dir, "."+id+".*")
	if err != nil {
		return fmt.Errorf("writing the claim of %s: %w", id, err)
	}
	_, err = temporary.Write(data)
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temporary.Name(), final)
	}
	if err != nil {
		_ = os.Remove(temporary.Name())
		return fmt.Errorf("writing the claim of %s: %w", id, err)
	}
	return syncDir(c.dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// remove deletes a record; one that is not there is not an error.
func (c *claims) remove(id string) error {
	final, err := c.path(id)
	if err != nil {
		return err
	}
	if err := os.Remove(final); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// load reads every record, by container id. A file that is not a whole
// record (a crash's half-written one, or anything unreadable) is removed:
// with no record, its container is an unclaimed spare and is removed too,
// which loses nothing a thread was told it had, since the claim is written
// before the thread is given the sandbox.
func (c *claims) load() (map[string]claim, error) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, fmt.Errorf("reading the claims: %w", err)
	}
	found := map[string]claim{}
	for _, entry := range entries {
		name := entry.Name()
		full := filepath.Join(c.dir, name)
		id, isRecord := strings.CutSuffix(name, recordSuffix)
		var record claim
		if isRecord && containerIDPattern.MatchString(id) {
			data, err := os.ReadFile(full)
			if err == nil && json.Unmarshal(data, &record) == nil {
				found[id] = record
				continue
			}
		}
		if err := os.RemoveAll(full); err != nil {
			return nil, fmt.Errorf("removing %s from the claims: %w", name, err)
		}
	}
	return found, nil
}

// idleTTL is the record's time to live as a duration.
func (r claim) idleTTL() time.Duration { return time.Duration(r.IdleTTLSeconds) * time.Second }

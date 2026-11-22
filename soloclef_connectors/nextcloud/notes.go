package nextcloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// Note is one note of the Notes app (its API, version 1).
type Note struct {
	ID int64 `json:"id"`
	// ETag is the version, as the Notes app writes it (without quotes); a
	// change sends it back so that a note changed meanwhile is refused.
	ETag     string `json:"etag"`
	Title    string `json:"title"`
	Category string `json:"category"`
	// Content is the note's Markdown; empty in a listing, which asks for
	// none.
	Content  string `json:"content"`
	Favorite bool   `json:"favorite"`
	ReadOnly bool   `json:"readonly"`
	// Modified is when it last changed, in seconds since 1970.
	Modified int64 `json:"modified"`
}

// NoteChange is what a change to a note sets: a nil field is left as it is.
type NoteChange struct {
	Title    *string `json:"title,omitempty"`
	Category *string `json:"category,omitempty"`
	Content  *string `json:"content,omitempty"`
}

// notesLimit bounds a notes listing held in memory, content and all.
const notesLimit = 16 << 20

// notesURL is the Notes API's address, with a note's id when one is given.
func (p *PIM) notesURL(id int64) string {
	address := strings.TrimRight(p.client.account.BaseURL, "/") + "/index.php/apps/notes/api/v1/notes"
	if id > 0 {
		address += "/" + strconv.FormatInt(id, 10)
	}
	return address
}

// notesCall makes one request of the Notes API and decodes the reply into
// out. A 404 on the listing is the app not being there; on one note, the
// note not being there.
func (p *PIM) notesCall(ctx context.Context, method, address, named string, header http.Header, body string, out any, write bool) (http.Header, error) {
	ctx, done := context.WithTimeout(ctx, p.client.timing.Listing)
	defer done()
	if header == nil {
		header = http.Header{}
	}
	header.Set("Accept", "application/json")
	if body != "" {
		header.Set("Content-Type", "application/json")
	}
	e := exchange{method: method, address: address, named: named, header: header, body: body,
		succeeded: func(status int) bool { return status == http.StatusOK || status == http.StatusCreated },
		later:     retryable}
	if write {
		e.later = writeLater
		e.refused = func(status int) error {
			if status == http.StatusPreconditionFailed {
				return ErrChanged
			}
			if status == http.StatusForbidden {
				return ErrReadOnly
			}
			return nil
		}
	}
	response, err := p.client.exchange(ctx, e)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, notesLimit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: reading the notes: %v", ErrUnavailable, err)
	}
	if len(raw) > notesLimit {
		return nil, fmt.Errorf("%w: the notes are more than %d bytes", ErrUnavailable, notesLimit)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return nil, fmt.Errorf("%w: the Notes app's reply is not its JSON: %v", ErrUnavailable, err)
	}
	return response.Header, nil
}

// Notes is every note of the account, with their content when content is
// true (a search reads it) and without when it is false (a listing).
func (p *PIM) Notes(ctx context.Context, content bool) ([]Note, error) {
	address := p.notesURL(0)
	if !content {
		address += "?exclude=content"
	}
	var notes []Note
	if _, err := p.notesCall(ctx, http.MethodGet, address, "the notes", nil, "", &notes, false); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNoNotesApp
		}
		return nil, err
	}
	if notes == nil {
		notes = []Note{}
	}
	return notes, nil
}

// Note is one note, content and all.
func (p *PIM) Note(ctx context.Context, id int64) (Note, error) {
	if id <= 0 {
		return Note{}, fmt.Errorf("%w: note %d", ErrNotFound, id)
	}
	var note Note
	_, err := p.notesCall(ctx, http.MethodGet, p.notesURL(id), "the note", nil, "", &note, false)
	return note, err
}

// CreateNote makes a new note. The Notes app names its file from the
// title, and makes the name unique itself, so a new note never replaces
// another.
func (p *PIM) CreateNote(ctx context.Context, title, category, content string) (Note, error) {
	body, err := json.Marshal(map[string]string{"title": title, "category": category, "content": content})
	if err != nil {
		return Note{}, err
	}
	var note Note
	_, err = p.notesCall(ctx, http.MethodPost, p.notesURL(0), "the new note", nil, string(body), &note, true)
	if errors.Is(err, ErrNotFound) {
		return Note{}, ErrNoNotesApp
	}
	return note, err
}

// UpdateNote changes a note in the version read (etag): a note changed
// since is ErrChanged and stays as it is.
func (p *PIM) UpdateNote(ctx context.Context, id int64, etag string, change NoteChange) (Note, error) {
	if etag == "" {
		return Note{}, errors.New("nextcloud: a change to a note names the version it changes")
	}
	body, err := json.Marshal(change)
	if err != nil {
		return Note{}, err
	}
	var note Note
	_, err = p.notesCall(ctx, http.MethodPut, p.notesURL(id), "the note",
		http.Header{"If-Match": {`"` + strings.Trim(etag, `"`) + `"`}}, string(body), &note, true)
	return note, err
}

// NoteURL is the address at which a person opens a note in Nextcloud's
// Notes app.
func NoteURL(serverURL string, id int64) string {
	return strings.TrimRight(serverURL, "/") + "/index.php/apps/notes/note/" + strconv.FormatInt(id, 10)
}

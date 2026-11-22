package searchconnectors

import (
	"errors"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// Connection is one row of search_source_connectors, with its config decoded.
type Connection struct {
	ID   int64
	Name string
	Type string
	// Enabled is the account's switch for this connection. Off keeps the
	// row and its credentials; the chat and the indexing schedule leave it
	// alone.
	Enabled       bool
	IsIndexable   bool
	LastIndexedAt *time.Time
	// Config is the column as readColumn reads it: any JSON value.
	Config                   any
	EnableVisionLLM          bool
	PeriodicIndexingEnabled  bool
	IndexingFrequencyMinutes *int64
	NextScheduledAt          *time.Time
	// UserID is the owner: the account whose credentials the row holds.
	UserID    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IsServer reports whether the row is an MCP server.
func (c Connection) IsServer() bool {
	return c.Type == serverTypeTag
}

// errRowRefused is a row the database holds that the read refuses
// (validated). Every read checks it, so it is the route's own 500.
var errRowRefused = errors.New("searchconnectors: the read model refuses this row")

// errNotAnObject is a set value that is not an object where the route reads
// keys out of it. It is the route's own 500, as errRowRefused is.
var errNotAnObject = errors.New("searchconnectors: a json value is not the object the route reads it as")

// validated checks the three things a read refuses about a row:
//
//   - the config must be an object -- the column is NOT NULL but holds any
//     JSON, the scalar `null` included;
//   - for a mailbox connection, `accounts` must be absent, null or a list
//     whose every entry is an object with a set `_encrypted`, so no
//     plaintext credential is ever shown;
//   - periodic indexing, over the connection's own columns, which are
//     vestigial for every type but MCP and are validated all the same.
//
// It returns the config, which from here on is known to be an object.
func validated(connection Connection) (*wirejson.Object, error) {
	config, isObject := connection.Config.(*wirejson.Object)
	if !isObject {
		return nil, errRowRefused
	}
	if connection.Type == mailboxType {
		// Every stored account must be sealed.
		switch accounts := config.GetOrNil("accounts").(type) {
		case nil:
		case []any:
			for _, entry := range accounts {
				account, isAccount := entry.(*wirejson.Object)
				if !isAccount || !truthy(account.GetOrNil("_encrypted")) {
					return nil, errRowRefused
				}
			}
		default:
			return nil, errRowRefused
		}
	}
	if connection.PeriodicIndexingEnabled {
		if !connection.IsIndexable || connection.IndexingFrequencyMinutes == nil ||
			*connection.IndexingFrequencyMinutes <= 0 {
			return nil, errRowRefused
		}
	}
	return config, nil
}

// shownConfig is the row validated over its whole stored config, and then
// only the public part of that config shown (public_config.go). The order
// matters: a row the read refuses is refused whatever a reader would have
// been shown of it.
func shownConfig(connection Connection) (*wirejson.Object, error) {
	config, err := validated(connection)
	if err != nil {
		return nil, err
	}
	return publicConfig(connection, config)
}

// renderConnection is one connection as the list, the read by id and the
// switch all answer it. The indexing fields are the row's own columns: with
// one owner there is one schedule, and nothing overrides it.
func renderConnection(connection Connection, config *wirejson.Object) ([]byte, error) {
	written, err := writeMapping(config)
	if err != nil {
		return nil, err
	}

	var body fields
	for _, field := range []struct {
		name  string
		value any
	}{
		{"created_at", wirejson.DateTimeZ(connection.CreatedAt)},
		{"id", connection.ID},
		{"name", connection.Name},
		{"connector_type", connection.Type},
		{"enabled", connection.Enabled},
		{"is_indexable", connection.IsIndexable},
		{"last_indexed_at", momentOrNull(connection.LastIndexedAt)},
		{"config", written},
		{"enable_vision_llm", connection.EnableVisionLLM},
		{"periodic_indexing_enabled", connection.PeriodicIndexingEnabled},
		{"indexing_frequency_minutes", numberOrNull(connection.IndexingFrequencyMinutes)},
		{"next_scheduled_at", momentOrNull(connection.NextScheduledAt)},
		{"user_id", connection.UserID},
	} {
		if text, rendered := field.value.([]byte); rendered {
			body.raw(field.name, text)
			continue
		}
		if err := body.set(field.name, field.value); err != nil {
			return nil, err
		}
	}
	return body.close(), nil
}

func momentOrNull(moment *time.Time) any {
	if moment == nil {
		return nil
	}
	return wirejson.DateTimeZ(*moment)
}

func numberOrNull(number *int64) any {
	if number == nil {
		return nil
	}
	return *number
}

// renderServer writes that answer, the one step that happens after the
// route's own work is done. The outermost keys of `server_config` are the
// three field names, so no outermost key can hold a surrogate; everything
// below them is any JSON (asAnswered).
func renderServer(connection Connection, masked *wirejson.Object) ([]byte, error) {
	written, err := writeMapping(masked)
	if err != nil {
		return nil, err
	}
	var body fields
	for _, field := range []struct {
		name  string
		value any
	}{
		{"id", connection.ID},
		{"name", connection.Name},
		{"connector_type", connection.Type},
		{"server_config", written},
		{"enabled", connection.Enabled},
		{"user_id", connection.UserID},
		{"created_at", wirejson.DateTimeZ(connection.CreatedAt)},
		{"updated_at", wirejson.DateTimeZ(connection.UpdatedAt)},
	} {
		if text, rendered := field.value.([]byte); rendered {
			body.raw(field.name, text)
			continue
		}
		if err := body.set(field.name, field.value); err != nil {
			return nil, err
		}
	}
	return body.close(), nil
}

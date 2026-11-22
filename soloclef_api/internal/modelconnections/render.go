package modelconnections

import (
	"errors"
	"math"
	"strings"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/ownmodels"
)

// ListedConnection is one row of `connections` as list_connections reads it,
// with the models its `selectinload` attached.
//
// It is named apart from the generated `Connection`, which is the row as the
// statement returned it; this is the row as the route holds it.
type ListedConnection struct {
	ID       int64
	Provider string
	BaseURL  *string
	// HasAPIKey is whether a non-empty key is saved, asked of the database
	// (queries.sql). There is no field for the key
	// itself, because the API never reads it. See the package comment,
	// "The key".
	HasAPIKey bool
	// Extra is connections.extra as the column's text. It may hold
	// credentials (credentialBags); what is rendered of it does not.
	Extra []byte
	// Scope is "user" for every row this package lists: the operator's
	// "global" connections have no owner and are never an account's.
	Scope     string
	UserID    *string
	Enabled   bool
	CreatedAt time.Time
	Models    []ListedModel
}

// ListedModel is one row of `models`.
type ListedModel struct {
	ID                      int64
	ConnectionID            int64
	ModelID                 string
	DisplayName             *string
	Source                  string
	SupportsChat            *bool
	MaxInputTokens          *int64
	SupportsImageInput      *bool
	SupportsTools           *bool
	SupportsImageGeneration *bool
	// CapabilitiesOverride and Catalog are the two jsonb columns as text.
	CapabilitiesOverride []byte
	Enabled              bool
	Catalog              []byte
	CreatedAt            time.Time
}

// errNotAnObject is a jsonb column that is answered as an object holding
// something that is not one. The answer cannot be built, and it is the
// sanitised 500.
var errNotAnObject = errors.New("modelconnections: a jsonb column the model types as an object is not one")

// AttachModels hands each connection its models, which is what
// `selectinload(Connection.models)` does with the rows of its own statement.
//
// The models arrive ordered by id and are appended in that order, so each
// connection's list is ordered by id -- the relationship's `order_by`. A model
// whose connection is not in the list cannot be returned by the statement and
// is dropped rather than guessed a home.
func AttachModels(connections []ListedConnection, models []ListedModel) {
	position := make(map[int64]int, len(connections))
	for index := range connections {
		position[connections[index].ID] = index
	}
	for _, model := range models {
		index, known := position[model.ConnectionID]
		if !known {
			continue
		}
		connections[index].Models = append(connections[index].Models, model)
	}
}

// BuildConnections is the list comprehension list_connections returns. One row
// that cannot be rendered fails the whole list, as an exception inside a
// comprehension does.
func BuildConnections(rows []ListedConnection) ([]any, error) {
	items := make([]any, 0, len(rows))
	for _, row := range rows {
		item, err := buildConnection(row)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// buildConnection renders a stored connection, with its fields in the order
// clients have always been sent them.
func buildConnection(row ListedConnection) (*wirejson.Object, error) {
	// `models=[_model_read(model) for model in models]` is evaluated while the
	// arguments are gathered, before the model looks at `extra`. Both
	// failures are the same 500, so the order cannot be seen; it is kept
	// because it is the route's.
	models := make([]any, 0, len(row.Models))
	for _, held := range row.Models {
		model, err := buildModel(held)
		if err != nil {
			return nil, err
		}
		models = append(models, model)
	}

	// `extra=_public_extra(conn.extra)`. That is `conn.extra or {}` first:
	// anything falsy is the empty object, and what is left must be an object
	// -- _public_extra hands on a value that is not one untouched, and the
	// model refuses it. Then the object goes out without its credential bags.
	extra, err := decodeColumn(row.Extra)
	if err != nil {
		return nil, err
	}
	if !truthy(extra) {
		extra = wirejson.NewObject()
	}
	extraObject, err := objectForModel(extra)
	if err != nil {
		return nil, err
	}
	extraObject = withoutCredentialBags(extraObject)
	// The names of the headers the connection sends, never their values
	// (ownmodels/headers.go): kept in `extra` beside the sealed text and
	// answered here as a field of their own.
	headerNames := ownmodels.HeaderNamesOf(row.Extra)

	item := wirejson.NewObject()
	item.Set("id", row.ID)
	item.Set("provider", row.Provider)
	item.Set("base_url", optionalText(row.BaseURL))
	// No "api_key". ConnectionRead has no such field: the stored key is not
	// answered, to anybody (package comment, "The key").
	item.Set("extra", extraObject)
	// The text the column holds: "user".
	item.Set("scope", row.Scope)
	// A uuid.UUID is written as its canonical text.
	item.Set("user_id", optionalText(row.UserID))
	item.Set("enabled", row.Enabled)
	// `has_api_key=bool(conn.api_key)`: None and the empty string are false,
	// and every other string is true -- a single space included. The
	// statement asked exactly that of the column.
	item.Set("has_api_key", row.HasAPIKey)
	names := make([]any, len(headerNames))
	for index, name := range headerNames {
		names[index] = name
	}
	item.Set("header_names", names)
	item.Set("models", models)
	// The datetime ends in "Z", as the connection answers have always written it.
	item.Set("created_at", wirejson.DateTimeZ(row.CreatedAt))
	return item, nil
}

// credentialBags are the keys of `extra` that are never answered.
//
// A connection's headers are kept in `extra`, sealed, with their names
// beside them (ownmodels.ExtraKeys). The sealed text is a credential's, and
// the names are answered as `header_names`, so neither key is answered
// inside `extra`.
//
// litellm_params and kwargs are where connections to providers no longer
// offered kept a credential that is not a plain API key: Bedrock's access
// key, secret and bearer token,
// Vertex AI's whole service-account file. A write can no longer put one
// there (connection_body.go, namesRetiredBag), but a row made before may
// still hold one, and such a row is still listed (write_routes.go, "A row
// of a provider that is gone"), so they stay left out.
//
// Each key is left out whole. They are not filtered name by name inside,
// because anything may be put in them and a list of "the secret names"
// would always be one short.
var credentialBags = map[string]bool{"litellm_params": true, "kwargs": true, "headers_sealed": true, "header_names": true}

// withoutCredentialBags is a copy of `extra` without credentialBags, every
// other key kept in its place. Only the top level is looked at: a key of
// the same name further down is not one of them.
func withoutCredentialBags(extra *wirejson.Object) *wirejson.Object {
	public := wirejson.NewObject()
	for _, key := range extra.Keys() {
		if credentialBags[key] {
			continue
		}
		public.Set(key, extra.GetOrNil(key))
	}
	return public
}

// buildModel is `ModelRead.model_validate(model)`, in the model's field order.
func buildModel(row ListedModel) (*wirejson.Object, error) {
	// No `or {}` here, unlike `extra`: the attribute is handed to the model
	// as it is, so a column holding null, a list or a zero is refused.
	override, err := decodeColumn(row.CapabilitiesOverride)
	if err != nil {
		return nil, err
	}
	overrideObject, err := objectForModel(override)
	if err != nil {
		return nil, err
	}
	catalog, err := decodeColumn(row.Catalog)
	if err != nil {
		return nil, err
	}
	catalogObject, err := objectForModel(catalog)
	if err != nil {
		return nil, err
	}

	item := wirejson.NewObject()
	item.Set("id", row.ID)
	item.Set("connection_id", row.ConnectionID)
	item.Set("model_id", row.ModelID)
	item.Set("display_name", optionalText(row.DisplayName))
	item.Set("source", row.Source)
	item.Set("supports_chat", optionalTruth(row.SupportsChat))
	item.Set("max_input_tokens", optionalNumber(row.MaxInputTokens))
	item.Set("supports_image_input", optionalTruth(row.SupportsImageInput))
	item.Set("supports_tools", optionalTruth(row.SupportsTools))
	item.Set("supports_image_generation", optionalTruth(row.SupportsImageGeneration))
	item.Set("capabilities_override", overrideObject)
	item.Set("enabled", row.Enabled)
	item.Set("catalog", catalogObject)
	item.Set("created_at", wirejson.DateTimeZ(row.CreatedAt))
	return item, nil
}

// decodeColumn decodes a jsonb column. The three columns read here are NOT
// NULL, so an empty text is a row this package was handed wrongly; it is
// read as nil, which each caller then treats as it treats the JSON null.
func decodeColumn(raw []byte) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	return wirejson.Decode(raw)
}

// objectForModel is an object field of the answer given a decoded column:
// the object, with every number in it as the answer writes one, or
// errNotAnObject.
func objectForModel(value any) (*wirejson.Object, error) {
	object, isObject := value.(*wirejson.Object)
	if !isObject {
		return nil, errNotAnObject
	}
	rendered, _ := freeFormValue(object).(*wirejson.Object)
	return rendered, nil
}

// freeFormValue is a free-form value as the answer writes it:
//
//   - a float is written in its shortest form, so `0.0000001` is `1e-7`
//     and not `1e-07` (wirejson.DecimalFloat).
//   - a float that is infinite is written `null`. It is reachable: jsonb
//     holds a number as a decimal of any size, and one of four hundred
//     digits and a ".5" decodes as an infinite float. One odd value in a
//     free-form object must not fail the answer, and the float formatter
//     refuses an infinity, so it is replaced here, before the formatter
//     sees it. (A NaN cannot arrive: jsonb has none.)
//
// An integer is not a float at any width: it is decoded exactly and every
// digit is written, so it stays the text it came as.
func freeFormValue(value any) any {
	return wirejson.DecimalFloats(withoutInfinities(value))
}

// withoutInfinities copies a decoded value with every infinite float replaced
// by null, and leaves everything else -- key order included -- as it is.
func withoutInfinities(value any) any {
	switch held := value.(type) {
	case float64:
		if math.IsInf(held, 0) {
			return nil
		}
		return held
	case []any:
		copied := make([]any, 0, len(held))
		for _, item := range held {
			copied = append(copied, withoutInfinities(item))
		}
		return copied
	case *wirejson.Object:
		copied := wirejson.NewObject()
		for _, key := range held.Keys() {
			copied.Set(key, withoutInfinities(held.GetOrNil(key)))
		}
		return copied
	}
	return value
}

// truthy says whether a decoded value counts as present, so that an empty
// `extra` of any type is read as `{}`: null, false, zero in either number
// form, and the empty string, list and object are false, and everything
// else is true.
//
// internal/artifacts has the same function for the same reason. It is
// unexported there and this package may not reach into it; the place for one
// copy is internal/wirejson, beside the value model it is a question about.
func truthy(value any) bool {
	switch held := value.(type) {
	case nil:
		return false
	case bool:
		return held
	case string:
		return held != ""
	case wirejson.RawInt:
		// An integer kept as its text. It is zero when it has no digit other
		// than 0, whatever its sign.
		return strings.Trim(strings.TrimPrefix(string(held), "-"), "0") != ""
	case float64:
		return held != 0
	case []any:
		return len(held) > 0
	case *wirejson.Object:
		return held.Len() > 0
	}
	// wirejson.Decode produces nothing else. Reading an unknown value as
	// true sends it on to objectForModel, which refuses it, rather than
	// quietly answering an empty object for it.
	return true
}

// The three kinds of nullable column: null, or the value.

func optionalText(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func optionalNumber(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func optionalTruth(value *bool) any {
	if value == nil {
		return nil
	}
	return *value
}

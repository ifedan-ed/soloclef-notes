package accesstokens

import (
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/apikeyscopes"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// BuildList renders the list route's list[PATRead] in PATRead's field order and
// in the order the query returned the rows, which the query itself pins.
func BuildList(tokens []Token) []any {
	rendered := make([]any, 0, len(tokens))
	for _, token := range tokens {
		entry := wirejson.NewObject()
		entry.Set("id", token.ID)
		entry.Set("label", token.Label)
		entry.Set("prefix", token.Prefix)
		entry.Set("expires_at", momentOrNil(token.ExpiresAt))
		entry.Set("last_used_at", momentOrNil(token.LastUsedAt))
		entry.Set("created_at", wirejson.DateTimeZ(token.CreatedAt))
		setScope(entry, token.Scope)
		rendered = append(rendered, entry)
	}
	return rendered
}

func momentOrNil(value *time.Time) any {
	if value == nil {
		return nil
	}
	return wirejson.DateTimeZ(*value)
}

// setScope renders a scope as the list, the create and the current route
// all answer it: "access" and the tool groups, always a list (empty for an
// all-access key) so a reader never has to tell null from empty.
func setScope(entry *wirejson.Object, scope apikeyscopes.Scope) {
	access, tools := scope.Stored()
	listed := make([]any, len(tools))
	for i, tool := range tools {
		listed[i] = tool
	}
	entry.Set("access", access)
	entry.Set("tools", listed)
}

package prompts

import "git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"

// Build renders one prompt as the apps read it.
//
// The key order is id, name, prompt, mode, version, created_at. Nothing is
// shared, so no answer says whether a prompt is (is_public, always false
// since 2026-11-13, went once no installed phone bundle required it).
//
// created_at is RFC 3339 with a `Z`, six fraction digits for a half second
// and **none** at all for a whole one (wirejson.DateTimeZ;
// testdata/library.json pins both).
func Build(prompt Prompt) *wirejson.Object {
	rendered := wirejson.NewObject()
	rendered.Set("id", prompt.ID)
	rendered.Set("name", prompt.Name)
	rendered.Set("prompt", prompt.Prompt)
	rendered.Set("mode", prompt.Mode)
	rendered.Set("version", prompt.Version)
	rendered.Set("created_at", wirejson.DateTimeZ(prompt.CreatedAt))
	return rendered
}

// BuildList renders the prompts in the order the query returned the rows,
// which that query pins with a tie-break (queries.sql).
func BuildList(prompts []Prompt) []any {
	rendered := make([]any, 0, len(prompts))
	for _, prompt := range prompts {
		rendered = append(rendered, Build(prompt))
	}
	return rendered
}

// deleted is the delete's `{"success":true}`.
func deleted() *wirejson.Object {
	rendered := wirejson.NewObject()
	rendered.Set(deletedKey, true)
	return rendered
}

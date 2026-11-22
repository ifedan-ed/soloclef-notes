package markdownmemory

import "git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"

// Build renders the memory answer, whose two fields are the document and
// this deployment's limits — the same body on every memory route, and the
// same body for a no-op as for a write, because a request carrying one of
// the NO_UPDATE sentinels (save.go) is answered with the stored document
// and a 200.
func Build(memory string) *wirejson.Object {
	limits := wirejson.NewObject()
	limits.Set("soft", SoftLimit)
	limits.Set("hard", HardLimit)

	rendered := wirejson.NewObject()
	rendered.Set("memory_md", memory)
	rendered.Set("limits", limits)
	return rendered
}

package keyscope_test

import (
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keyscope"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/toolmanifest"
)

var everyGroup = []string{"notes_search", "documents_read", "documents_write", "pubmed", "arxiv", "preprints"}

// Every tool this server publishes belongs to a group, so a key given every
// group can call every tool; a tool added without a group would be out of
// reach of every limited key, and this says so.
func TestEveryPublishedToolBelongsToAGroup(t *testing.T) {
	every := keyscope.Scope{Access: "write", Groups: everyGroup}
	for _, tool := range toolmanifest.Expected {
		if !every.Allows(tool) {
			t.Errorf("%s is in no group", tool)
		}
	}
}

// A read-only key with every read group calls the reads and none of the
// four tools that change documents.
func TestReadGroupsOpenNoChange(t *testing.T) {
	reads := keyscope.Scope{Access: "read", Groups: []string{"notes_search", "documents_read", "pubmed", "arxiv", "preprints"}}
	for _, tool := range []string{"soloclef_add_document", "soloclef_upload_file", "soloclef_update_document", "soloclef_delete_document"} {
		if reads.Allows(tool) {
			t.Errorf("a read-only key may call %s", tool)
		}
	}
	for _, tool := range []string{"soloclef_search_knowledge_base", "soloclef_get_document", "soloclef_preprint_search"} {
		if !reads.Allows(tool) {
			t.Errorf("a read-only key may not call %s", tool)
		}
	}
}

// A level the API does not answer opens nothing; all access opens everything.
func TestOnlyKnownLevelsOpenTools(t *testing.T) {
	if (keyscope.Scope{Access: "admin", Groups: everyGroup}).Allows("soloclef_pubmed_search") {
		t.Error("an unknown level opened a tool")
	}
	if (keyscope.Scope{}).Allows("soloclef_pubmed_search") {
		t.Error("an empty scope opened a tool")
	}
	if !(keyscope.Scope{Access: "all"}).Allows("soloclef_delete_document") {
		t.Error("all access did not open a tool")
	}
}

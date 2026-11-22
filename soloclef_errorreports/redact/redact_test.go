package redact

import "testing"

func TestTextTakesOutWhatAReportMayNotCarry(t *testing.T) {
	for in, want := range map[string]string{
		"GET https://notes.example.test/search?q=private+words failed": "GET https://notes.example.test/search?… failed",
		"fetch /api/v1/documents?title=secret: 500":                    "fetch /api/v1/documents?… 500",
		"no account for ann@example.test":                              "no account for [email]",
		"refused key sc_pat_AbCdEf123_-xyz":                            "refused key sc_pat_…",
		"Authorization: Bearer abc.def.ghi":                            "Authorization: Bearer …",
		"token eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sig-nature_x ends": "token [token] ends",
		// A share link's token in a path, and the app's hand-off code.
		"/public/q8Zr3PbX0vKmT2nLwY5cA7dEf9GhJk1M/artifacts/3": "/public/[token]/artifacts/3",
		"/api/v1/app/handoff/Zx81bPq0LmNo3RsT4uVwXy2a":         "/api/v1/app/handoff/[token]",
	} {
		if got := Text(in); got != want {
			t.Errorf("Text(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestTextKeepsWhatFindsTheCode(t *testing.T) {
	for _, kept := range []string{
		// A bundler's chunk name: lower-case hex.
		"at render (https://notes.example.test/_next/static/chunks/page-3f2a9b1c4d5e6f708a9b.js:1:2345)",
		"/dashboard/notebook-research-results",
		"TypeError: undefined is not an object (evaluating 'note.title')",
		"index.android.bundle:1:84213",
	} {
		if got := Text(kept); got != kept {
			t.Errorf("Text changed %q to %q", kept, got)
		}
	}
}

func TestURLKeepsOnlyTheAddress(t *testing.T) {
	for in, want := range map[string]string{
		"https://ann:pw@notes.example.test/dashboard/3?tab=notes#top": "https://notes.example.test/dashboard/3",
		"/dashboard/3?tab=notes":                                     "/dashboard/3",
		"https://notes.example.test/public/q8Zr3PbX0vKmT2nLwY5cA7dE": "https://notes.example.test/public/[token]",
		"%zz?x=1": "%zz",
	} {
		if got := URL(in); got != want {
			t.Errorf("URL(%q) = %q, want %q", in, got, want)
		}
	}
}

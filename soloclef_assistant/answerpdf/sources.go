package answerpdf

import "strconv"

// Source is one entry of the list the PDF ends with.
type Source struct {
	// Name is what the source is: a document's title with its page, a
	// page's address, or what an email or an app result says it is.
	Name string
	// Href is where it can be opened from outside the app: only a web
	// address has one. A document in the library does not: the PDF is read
	// away from the account, where a link into it would open nothing.
	Href string
}

// Passage is a cited passage's document as the caller may see it.
type Passage struct {
	Title string
	// Page is the page the passage starts on; zero when unknown.
	Page int64
}

// UnnamedSource is said for a cited passage whose document could not be
// named: deleted since, or not the caller's. The number stays, so the text
// and the list agree. The same words as the web's copy (cited-source.ts).
const UnnamedSource = "Source title unavailable"

// Sources names numbered citations in number order. passages holds the
// documents of the cited passages the caller owns, by chunk id; a passage
// missing from it is UnnamedSource.
func Sources(citations []Citation, passages map[int64]Passage) []Source {
	out := make([]Source, len(citations))
	for i, c := range citations {
		switch c.Kind {
		case KindWeb:
			out[i] = Source{Name: c.URL, Href: c.URL}
		case KindMail:
			out[i] = Source{Name: "Email: " + c.Label}
		case KindApp:
			out[i] = Source{Name: "Connected app: " + c.Label}
		default:
			passage, found := passages[c.ChunkID]
			switch {
			case !found || passage.Title == "":
				out[i] = Source{Name: UnnamedSource}
			case passage.Page > 0:
				out[i] = Source{Name: passage.Title + ", p. " + strconv.FormatInt(passage.Page, 10)}
			default:
				out[i] = Source{Name: passage.Title}
			}
		}
	}
	return out
}

// ChunkIDs are the passages a numbering cites, each once, for the one
// query that names them.
func ChunkIDs(citations []Citation) []int64 {
	var ids []int64
	for _, c := range citations {
		if c.Kind == KindPassage {
			ids = append(ids, c.ChunkID)
		}
	}
	return ids
}

package answerpdf

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	figures "github.com/ifedan-ed/figures-go"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/addsources"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/automationdrafts"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/deliverables"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/mailtools"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader"
	"git.danvics.com/danvics/soloclef/soloclef_studio/figurekit"
)

// An answer is more than its text: the chat draws some tool calls as cards
// between the paragraphs (soloclef_web's BODY_TOOLS), and an answer that
// says "the chart below" means one of them. ReadAnswer reads a saved
// answer's parts in order and keeps, between the texts, what those cards
// showed:
//
//   - a draw_figure figure is drawn again from the call's own arguments by
//     the same trusted code that drew the card (figurekit), checked by
//     figures-go's sanitiser, and embedded as a vector image; a comparison
//     table is set as a real table instead, from the same checked spec;
//   - a card that shows what the answer rests on or made (pages read,
//     sources added, Nextcloud items, a saved deliverable) is one short
//     line;
//   - anything else (a call still running, refused, or a process step such
//     as a search) shows nothing, as in the chat.
//
// Nothing is fetched and nothing from the card's stored SVG is used: the
// figure's bytes are the ones the code drew a moment ago.

// Part is one part of an answer, in the order the reader saw them: its
// text, or something a card drew.
type Part struct {
	// Text is a text part's Markdown; empty for a drawn part.
	Text string
	// Drawn is what a card showed; nil for a text part.
	Drawn *Drawn
}

// Drawn is one card's content as it is printed: exactly one field is set.
type Drawn struct {
	Figure *Figure
	Table  *Table
	// Note is one short line about a card that is not drawn in full.
	Note string
}

// Figure is a figure drawn as an SVG.
type Figure struct {
	// SVG is the light figure, sanitised, its text set in the fixed faces
	// (figureFaces). The title and the caption are drawn inside it.
	SVG []byte
	Alt string
	// Width and Height are its size in its own units, for its shape.
	Width, Height float64
}

// Table is a comparison table figure, set as a table.
type Table struct {
	Title, Caption string
	// Corner heads the features' column; Columns head the others.
	Corner  string
	Columns []string
	Rows    []TableRow
}

// TableRow is one feature compared across the columns.
type TableRow struct {
	Feature string
	Cells   []TableCell
}

// TableCell is one cell: words, a mark (a tick, a cross, a wave) or both,
// and the tone figures-go colours it by.
type TableCell struct {
	Text string
	// Mark is "yes", "no", "partial" or "".
	Mark string
	// Tone is "good", "warn", "bad", "accent", "neutral" or "".
	Tone string
}

// The limits on what an answer embeds. A figure is drawn by trusted code
// and is small (figures-go keeps at most figures.MaxSVGBytes of each), and
// the model is told to draw at most one or two an answer; the limits only
// stop a thread full of them from making one PDF heavy to typeset.
const (
	// MaxFigures is the most figures one PDF embeds. Each one past it is a
	// line saying so.
	MaxFigures = 12
	// MaxFigureBytes is the largest SVG embedded, and MaxFiguresBytes all
	// of them together.
	MaxFigureBytes  = figures.MaxSVGBytes
	MaxFiguresBytes = 2 << 20
)

// figureFaces is the font list every figure's text is set in. figures-go
// measures its labels with Helvetica's widths and draws them in FreeSans
// (its fonts/README); FreeSans is in the typesetter's font directory, so
// the labels fit their boxes as on the screen. DejaVu Sans is for what
// FreeSans lacks. No other family is ever named, so a figure's text can
// only come from the fixed font directory.
const figureFaces = "FreeSans, DejaVu Sans"

// ReadAnswer is a saved answer's parts as the PDF prints them, in order.
// Content that is not a list of parts (a row written by something else)
// has none.
func ReadAnswer(content []byte) []Part {
	var saved []struct {
		Type     string          `json:"type"`
		Text     string          `json:"text"`
		ToolName string          `json:"toolName"`
		Args     json.RawMessage `json:"args"`
		Result   json.RawMessage `json:"result"`
		State    string          `json:"state"`
	}
	if len(content) == 0 || json.Unmarshal(content, &saved) != nil {
		return nil
	}
	var out []Part
	embedded, embeddedBytes := 0, 0
	for _, p := range saved {
		switch {
		case p.Type == "text":
			out = append(out, Part{Text: p.Text})
		case p.Type != "tool-call" || p.State == "aborted" || len(p.Result) == 0 || string(p.Result) == "null":
			// A call the turn ended without finishing draws nothing.
		case p.ToolName == figurekit.ToolName:
			drawn := drawFigure(p.Args, p.Result, &embedded, &embeddedBytes)
			if drawn != nil {
				out = append(out, Part{Drawn: drawn})
			}
		default:
			if note := cardNote(p.ToolName, p.Result); note != "" {
				out = append(out, Part{Drawn: &Drawn{Note: note}})
			}
		}
	}
	return out
}

// drawFigure is a draw_figure card as printed. The card's result says only
// whether the figure was drawn (a refused call's card is {"error":…} and
// shows nothing); the figure itself is drawn again from the arguments.
func drawFigure(args, result json.RawMessage, embedded, embeddedBytes *int) *Drawn {
	var card struct {
		Title string `json:"title"`
		SVG   string `json:"svg"`
	}
	if json.Unmarshal(result, &card) != nil || card.SVG == "" {
		return nil
	}
	if *embedded >= MaxFigures {
		return &Drawn{Note: figureLeftOut(card.Title)}
	}
	f, err := figurekit.Render(args)
	if err != nil {
		// The arguments drew this figure when the answer was written; a
		// later figures-go that refuses them, or saved arguments that
		// were cut, leave a line rather than a guess at the picture.
		return &Drawn{Note: figureLeftOut(card.Title)}
	}
	if f.Type == "comparison_table" {
		if table, ok := comparisonTable(f.Spec); ok {
			return &Drawn{Table: table}
		}
	}
	svg, err := figureSVG([]byte(f.SVG))
	if err != nil || len(svg) > MaxFigureBytes || *embeddedBytes+len(svg) > MaxFiguresBytes {
		return &Drawn{Note: figureLeftOut(f.Title)}
	}
	*embedded++
	*embeddedBytes += len(svg)
	return &Drawn{Figure: &Figure{SVG: svg, Alt: f.Alt, Width: f.Width, Height: f.Height}}
}

func figureLeftOut(title string) string {
	if title = oneLine(title, 90); title == "" {
		return "A figure is not included here."
	}
	return "Figure not included here: " + title
}

// fontFamily is the font-family attribute as figures-go's sanitiser writes
// it: its value escaped, so a quote inside a label never ends it early.
var fontFamily = regexp.MustCompile(`font-family="[^"]*"`)

// figureSVG is a figure's SVG as it is embedded: put through figures-go's
// allow-list sanitiser again (elements and attributes rebuilt from
// scratch; no images, links, styles, scripts or url() outside the
// picture), its faces set to figureFaces, and checked once more to point at
// nothing outside itself. Render's own output passes the sanitiser
// unchanged; running it here means the PDF depends on that list, not on
// every drawing routine behind it.
func figureSVG(svg []byte) ([]byte, error) {
	clean, err := figures.Sanitise(svg)
	if err != nil {
		return nil, err
	}
	clean = fontFamily.ReplaceAll(clean, []byte(`font-family="`+figureFaces+`"`))
	lower := bytes.ToLower(clean)
	if bytes.Contains(lower, []byte("href")) || bytes.Contains(lower, []byte("<image")) ||
		bytes.Contains(lower, []byte("<style")) || bytes.Contains(lower, []byte("@import")) ||
		bytes.Count(lower, []byte("url(")) != bytes.Count(lower, []byte("url(#")) {
		return nil, errors.New("answerpdf: a figure points outside itself")
	}
	return clean, nil
}

// comparisonTable reads a comparison table's checked spec (figures-go's
// canonical arguments, after Render accepted them).
func comparisonTable(spec json.RawMessage) (*Table, bool) {
	var checked struct {
		Title   string `json:"title"`
		Caption string `json:"caption"`
		Spec    struct {
			Corner  string   `json:"corner"`
			Columns []string `json:"columns"`
			Rows    []struct {
				Feature string            `json:"feature"`
				Cells   []json.RawMessage `json:"cells"`
			} `json:"rows"`
		} `json:"spec"`
	}
	if json.Unmarshal(spec, &checked) != nil || len(checked.Spec.Columns) == 0 {
		return nil, false
	}
	t := &Table{Title: checked.Title, Caption: checked.Caption, Corner: checked.Spec.Corner, Columns: checked.Spec.Columns}
	for _, row := range checked.Spec.Rows {
		r := TableRow{Feature: row.Feature}
		for i := range checked.Spec.Columns {
			var cell TableCell
			if i < len(row.Cells) {
				cell = tableCell(row.Cells[i])
			}
			r.Cells = append(r.Cells, cell)
		}
		t.Rows = append(t.Rows, r)
	}
	return t, true
}

// tableCell is one cell: text, or {text, mark, tone}. A bare "yes", "no"
// or "partial" is a mark, as figures-go draws it.
func tableCell(raw json.RawMessage) TableCell {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		if m := strings.ToLower(text); m == "yes" || m == "no" || m == "partial" {
			return TableCell{Mark: m}
		}
		return TableCell{Text: text}
	}
	var c TableCell
	var fields struct {
		Text string `json:"text"`
		Mark string `json:"mark"`
		Tone string `json:"tone"`
	}
	if json.Unmarshal(raw, &fields) == nil {
		c = TableCell{Text: fields.Text, Mark: fields.Mark, Tone: fields.Tone}
		if m := strings.ToLower(c.Text); c.Mark == "" && (m == "yes" || m == "no" || m == "partial") {
			c.Mark, c.Text = m, ""
		}
	}
	return c
}

// The tools of soloclef_web's BODY_TOOLS that no Go package names any
// more: messages saved before they were retired still hold their cards.
const (
	legacyReportTool = "generate_report"
	legacyResumeTool = "generate_resume"
)

// maxNoteItems is how many items a line names before "and n more".
const maxNoteItems = 4

// cardNote is the line for a card the PDF does not draw in full, or "" for
// a call that has no card in the answer.
func cardNote(tool string, result json.RawMessage) string {
	switch {
	case tool == pagereader.ToolName || tool == pagereader.BrowserToolName:
		var card struct {
			Pages []struct {
				URL    string `json:"url"`
				Status string `json:"status"`
			} `json:"pages"`
		}
		if json.Unmarshal(result, &card) != nil {
			return ""
		}
		var read []string
		for _, p := range card.Pages {
			if p.Status == "success" {
				read = append(read, p.URL)
			}
		}
		return listed("Read: ", read)
	case tool == addsources.ToolName:
		var card struct {
			Items []struct {
				Status string `json:"status"`
				Title  string `json:"title"`
			} `json:"items"`
		}
		if json.Unmarshal(result, &card) != nil {
			return ""
		}
		var added []string
		for _, item := range card.Items {
			if item.Title != "" && (item.Status == addsources.StatusAdded || item.Status == addsources.StatusAlready) {
				added = append(added, item.Title)
			}
		}
		return listed("Added to the notebook's sources: ", added)
	case tool == deliverables.SaveTool:
		var saved struct {
			Status string `json:"status"`
			Title  string `json:"title"`
		}
		if json.Unmarshal(result, &saved) != nil || saved.Status != "saved" || saved.Title == "" {
			return ""
		}
		return "Saved in Studio: " + oneLine(saved.Title, 120)
	case tool == deliverables.PodcastTool:
		var card struct {
			Status string `json:"status"`
			Title  string `json:"title"`
		}
		if json.Unmarshal(result, &card) != nil || card.Status == "failed" || card.Title == "" {
			return ""
		}
		return "Podcast: " + oneLine(card.Title, 120)
	case tool == deliverables.VideoTool:
		return "A video, made in the chat."
	case tool == legacyReportTool || tool == legacyResumeTool:
		return "A document, made in the chat."
	case tool == mailtools.DraftTool:
		return "An email draft, kept in the chat."
	case tool == automationdrafts.ToolName:
		return "An automation draft, kept in the chat."
	case strings.Contains(tool, "nextcloud"):
		// Only the contacts, calendar and notes tools have a card; any
		// other Nextcloud result has no "kind" and makes no line.
		return nextcloudNote(result)
	}
	return ""
}

// nextcloudNote is the line for a Nextcloud card: names and times only, as
// the card shows them.
func nextcloudNote(result json.RawMessage) string {
	var card struct {
		Kind  string `json:"kind"`
		Items []struct {
			Title string `json:"title"`
			Start string `json:"start"`
		} `json:"items"`
		Change *struct {
			Done  string `json:"done"`
			Kind  string `json:"kind"`
			Title string `json:"title"`
		} `json:"change"`
	}
	if json.Unmarshal(result, &card) != nil || card.Kind == "" {
		return ""
	}
	if card.Change != nil {
		done := map[string]string{"created": "Created", "updated": "Updated", "deleted": "Deleted"}[card.Change.Done]
		if done == "" {
			return ""
		}
		return "Nextcloud: " + done + " " + oneLine(card.Change.Kind, 20) + " “" + oneLine(card.Change.Title, 90) + "”"
	}
	heading := map[string]string{
		"calendars": "Nextcloud calendars: ", "events": "Nextcloud events: ", "event": "Nextcloud event: ",
		"contacts": "Nextcloud contacts: ", "contact": "Nextcloud contact: ", "notes": "Nextcloud notes: ", "note": "Nextcloud note: ",
	}[card.Kind]
	if heading == "" {
		return ""
	}
	var named []string
	for _, item := range card.Items {
		name := item.Title
		if item.Start != "" {
			name += " (" + item.Start + ")"
		}
		named = append(named, name)
	}
	return listed(heading, named)
}

// listed is a heading and up to maxNoteItems names, "; " between them, or
// "" when there is nothing to name.
func listed(heading string, names []string) string {
	var kept []string
	for _, n := range names {
		if n = oneLine(n, 120); n != "" {
			kept = append(kept, n)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	more := ""
	if len(kept) > maxNoteItems {
		more = " and " + strconv.Itoa(len(kept)-maxNoteItems) + " more"
		kept = kept[:maxNoteItems]
	}
	return heading + strings.Join(kept, "; ") + more
}

// oneLine is text on one line, cut to at most limit characters.
func oneLine(text string, limit int) string {
	text = strings.Join(strings.Fields(stripMarks(text)), " ")
	if utf8.RuneCountInString(text) > limit {
		return string([]rune(text)[:limit-1]) + "…"
	}
	return text
}

// Sizes for a figure on the page, in millimetres. The text column of an A4
// page with the template's margins is 166 mm wide and 253 mm tall. A
// figure is figureWidth wide, about the share of the column the chat's
// card takes of the message (560 of some 720 pixels), so its labels sit a
// little larger than the text as they do on the screen; one that would
// then be taller than figureHeight is narrowed to keep its shape and stay
// on one page with room for a line of text.
const (
	figureWidth  = 130.0
	figureHeight = 220.0
)

// figurePath is where the n-th figure (from 1) is in the run's root.
func figurePath(n int) string { return "/figure-" + strconv.Itoa(n) + ".svg" }

// writeDrawn writes one drawn part. n is the figure's number when it is a
// figure: its file is figurePath(n), written by Render.
func writeDrawn(out *strings.Builder, d *Drawn, n int) {
	switch {
	case d.Figure != nil:
		width := figureWidth
		if f := d.Figure; f.Width > 0 && f.Height > 0 && figureWidth*f.Height/f.Width > figureHeight {
			width = figureHeight * f.Width / f.Height
		}
		out.WriteString("answer-figure(" + typstString(figurePath(n)) +
			", width: " + strconv.FormatFloat(width, 'f', 1, 64) + "mm, alt: " + typstString(d.Figure.Alt) + ")\n")
	case d.Table != nil:
		writeComparison(out, d.Table)
	case d.Note != "":
		out.WriteString("answer-note(" + typstString(d.Note) + ")\n")
	}
}

// writeComparison writes a comparison table: the features' column, then a
// column for each option. Its marks and tones are names from fixed sets,
// and anything else is written as none.
func writeComparison(out *strings.Builder, t *Table) {
	out.WriteString("answer-comparison(title: " + typstString(t.Title) + ", caption: " + typstString(t.Caption) +
		", columns: " + strconv.Itoa(len(t.Columns)+1) + ",\n")
	out.WriteString("table.header(" + typstString(t.Corner) + ", ")
	for _, c := range t.Columns {
		out.WriteString(typstString(c) + ", ")
	}
	out.WriteString("),\n")
	for _, row := range t.Rows {
		out.WriteString(typstString(row.Feature) + ", ")
		for _, c := range row.Cells {
			out.WriteString("answer-cell(" + typstString(c.Text) + ", mark: " + oneOf(c.Mark, "yes", "no", "partial") +
				", tone: " + oneOf(c.Tone, "good", "warn", "bad", "accent") + "), ")
		}
		out.WriteString("\n")
	}
	out.WriteString(")\n")
}

// oneOf is value as a Typst string when it is one of allowed, else none.
func oneOf(value string, allowed ...string) string {
	for _, a := range allowed {
		if value == a {
			return typstString(a)
		}
	}
	return "none"
}

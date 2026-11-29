package answerpdf

import (
	"encoding/json"
	"strings"
	"testing"

	figures "github.com/ifedan-ed/figures-go"

	"git.danvics.com/danvics/soloclef/soloclef_agent/event"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/figuretool"
)

// savedPart is one part of a saved message, in the parts contract
// (soloclef_api/internal/chat/parts).
type savedPart map[string]any

// textPart is a saved text part.
func textPart(text string) savedPart { return savedPart{"type": "text", "text": text} }

// figurePart is a finished draw_figure call as the chat saves it: its
// arguments, and the card figuretool.Card made from them.
func figurePart(t testing.TB, args string) savedPart {
	t.Helper()
	card, ok := figuretool.Card(event.Event{Tool: figuretool.ToolName, Args: args})
	if !ok {
		t.Fatal("no figure card")
	}
	return savedPart{"type": "tool-call", "toolCallId": "c1", "toolName": figuretool.ToolName,
		"args": json.RawMessage(args), "result": card}
}

func toolPart(name string, result any) savedPart {
	return savedPart{"type": "tool-call", "toolCallId": "c2", "toolName": name, "args": map[string]any{}, "result": result}
}

func saved(t testing.TB, parts ...savedPart) []byte {
	t.Helper()
	raw, err := json.Marshal(parts)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// example is figures-go's worked example of a type: real arguments.
func example(t testing.TB, kind string) string {
	t.Helper()
	args, ok := figures.Example(kind)
	if !ok {
		t.Fatalf("no example of %s", kind)
	}
	return args
}

func TestReadAnswerKeepsWhatTheCardsDrew(t *testing.T) {
	content := saved(t,
		textPart("The chart below shows the thresholds."),
		figurePart(t, example(t, "bar_chart")),
		textPart("And the table compares them."),
		figurePart(t, example(t, "comparison_table")),
		toolPart("web_crawl", map[string]any{"status": "completed", "pages": []any{
			map[string]any{"url": "https://example.org/a", "status": "success", "content_preview": "text"},
			map[string]any{"url": "https://example.org/b", "status": "failed", "error": "404"},
		}}),
		toolPart("search_knowledge_base", map[string]any{"length": 1200}),
		savedPart{"type": "tool-call", "toolName": figuretool.ToolName, "args": json.RawMessage(example(t, "bar_chart")), "state": "aborted"},
		toolPart(figuretool.ToolName, map[string]any{"error": "The figure was not drawn."}),
		toolPart("list_nextcloud_events", map[string]any{"status": "completed", "kind": "events", "items": []any{
			map[string]any{"title": "Ward round", "start": "2026-11-24 08:00"}}}),
		textPart("Done."),
	)
	parts := ReadAnswer(content)
	if len(parts) != 7 {
		t.Fatalf("%d parts: %+v", len(parts), parts)
	}
	if parts[0].Text != "The chart below shows the thresholds." || parts[2].Text != "And the table compares them." || parts[6].Text != "Done." {
		t.Errorf("texts out of order: %+v", parts)
	}
	f := parts[1].Drawn.Figure
	if f == nil || !strings.HasPrefix(string(f.SVG), "<svg") || f.Width <= 0 || f.Height <= 0 || f.Alt == "" {
		t.Fatalf("figure %+v", parts[1].Drawn)
	}
	if !strings.Contains(string(f.SVG), `font-family="`+figureFaces+`"`) || strings.Contains(string(f.SVG), "system-ui") {
		t.Error("the figure's faces are not the fixed ones")
	}
	table := parts[3].Drawn.Table
	if table == nil || table.Title != "Nephritic vs nephrotic syndrome" || len(table.Columns) != 2 || len(table.Rows) != 6 {
		t.Fatalf("table %+v", parts[3].Drawn)
	}
	if c := table.Rows[0].Cells[0]; c.Mark != "yes" || c.Text != "Red cell casts" {
		t.Errorf("first cell %+v", c)
	}
	if c := table.Rows[1].Cells[1]; c.Tone != "bad" || c.Text != "Over 40 mg/m²/h" {
		t.Errorf("a toned cell %+v", c)
	}
	if parts[4].Drawn.Note != "Read: https://example.org/a" {
		t.Errorf("page reader %q", parts[4].Drawn.Note)
	}
	if parts[5].Drawn.Note != "Nextcloud events: Ward round (2026-11-24 08:00)" {
		t.Errorf("nextcloud %q", parts[5].Drawn.Note)
	}
}

func TestFiguresAreCapped(t *testing.T) {
	var parts []savedPart
	for i := 0; i < MaxFigures+2; i++ {
		parts = append(parts, figurePart(t, example(t, "bar_chart")))
	}
	read := ReadAnswer(saved(t, parts...))
	figures := 0
	for _, p := range read {
		if p.Drawn.Figure != nil {
			figures++
		}
	}
	if figures != MaxFigures || read[len(read)-1].Drawn.Note != "Figure not included here: WHO fast-breathing thresholds by age" {
		t.Errorf("%d figures, last %+v", figures, read[len(read)-1].Drawn)
	}
}

func TestAFigureIsDrawnFromItsArguments(t *testing.T) {
	// The stored card's SVG is never used: a card whose SVG says something
	// else still prints the figure its arguments draw.
	part := figurePart(t, example(t, "bar_chart"))
	part["result"] = map[string]any{"title": "x", "svg": `<svg><image href="file:///etc/passwd"/></svg>`, "svg_dark": "<svg/>"}
	read := ReadAnswer(saved(t, part))
	if len(read) != 1 || read[0].Drawn.Figure == nil || strings.Contains(string(read[0].Drawn.Figure.SVG), "passwd") {
		t.Fatalf("%+v", read)
	}
	// Arguments that no longer draw leave a line.
	part["args"] = json.RawMessage(`{"type":"bar_chart"}`)
	read = ReadAnswer(saved(t, part))
	if len(read) != 1 || read[0].Drawn.Note != "Figure not included here: x" {
		t.Fatalf("%+v", read)
	}
}

func TestFigureSVGPointsNowhere(t *testing.T) {
	for name, svg := range map[string]string{
		"an image":       `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://example.org/x.png"/></svg>`,
		"a style":        `<svg xmlns="http://www.w3.org/2000/svg"><style>@import url(https://x)</style></svg>`,
		"an outside url": `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="url(https://x/#a)"/></svg>`,
		"a use":          `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><use xlink:href="other.svg#a"/></svg>`,
		"a font":         `<svg xmlns="http://www.w3.org/2000/svg"><text font-family="Comic Sans">a</text></svg>`,
	} {
		out, err := figureSVG([]byte(svg))
		if err != nil {
			continue
		}
		lower := strings.ToLower(string(out))
		if strings.Contains(lower, "href") || strings.Contains(lower, "<image") || strings.Contains(lower, "<style") ||
			strings.Contains(lower, "url(h") || strings.Contains(lower, "comic") {
			t.Errorf("%s: %s", name, out)
		}
	}
}

func TestComposeWritesDrawnParts(t *testing.T) {
	read := ReadAnswer(saved(t, textPart("Before."), figurePart(t, example(t, "bar_chart")),
		figurePart(t, example(t, "comparison_table")), toolPart("add_sources", map[string]any{"items": []any{
			map[string]any{"status": "added", "title": "A paper"}, map[string]any{"status": "not_added", "ref": "x"}}}),
		textPart("After.")))
	body := string(Compose(Document{Parts: Number(read).Parts}))[len(template):]
	for _, want := range []string{
		`answer-figure("/figure-1.svg", width: 130.0mm, alt: "Bar chart`,
		`answer-comparison(title: "Nephritic vs nephrotic syndrome"`,
		`answer-cell("Red cell casts", mark: "yes", tone: none)`,
		`answer-cell("Over 40 mg/m²/h", mark: none, tone: "bad")`,
		`answer-note("Added to the notebook's sources: A paper")`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in\n%s", want, body)
		}
	}
	if strings.Index(body, `"Before."`) > strings.Index(body, "answer-figure") || strings.Index(body, `"After."`) < strings.Index(body, "answer-note") {
		t.Error("the parts are out of order")
	}
}

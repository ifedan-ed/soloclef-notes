package answerpdf

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/cite"
	"git.danvics.com/danvics/soloclef/soloclef_studio/sandbox"
)

func TestNumberFollowsTheChips(t *testing.T) {
	mail := cite.MailSource("Ann Smith · Invoice 4411").Ref
	cases := []struct {
		name  string
		texts []string
		text  string
		cites []Citation
	}{
		{"nothing cited", []string{"Plain."}, "Plain.", nil},
		{"first appearance, reused", []string{"A [citation:9]. B [citation:3]. C [citation:9]."},
			"A &#91;1&#93;. B &#91;2&#93;. C &#91;1&#93;.",
			[]Citation{{Kind: KindPassage, ChunkID: 9}, {Kind: KindPassage, ChunkID: 3}}},
		{"a comma marker is one number per id", []string{"x [citation:5, 6]"},
			"x &#91;1&#93;&#91;2&#93;",
			[]Citation{{Kind: KindPassage, ChunkID: 5}, {Kind: KindPassage, ChunkID: 6}}},
		{"legacy and negative ids go with their space", []string{"see [citation:doc-4]. and [citation:-2]!"},
			"see. and!", nil},
		{"code is skipped", []string{"`[citation:1]` then [citation:2]\n\n```\n[citation:3]\n```"},
			"`[citation:1]` then &#91;1&#93;\n\n```\n[citation:3]\n```",
			[]Citation{{Kind: KindPassage, ChunkID: 2}}},
		{"parts are numbered across, blank ones dropped", []string{"a [citation:7]", "  ", "b [citation:https://example.org/x]"},
			"a &#91;1&#93;\n\nb &#91;2&#93;",
			[]Citation{{Kind: KindPassage, ChunkID: 7}, {Kind: KindWeb, URL: "https://example.org/x"}}},
		{"an email names itself", []string{"mail [citation:" + mail + "]"},
			"mail &#91;1&#93;",
			[]Citation{{Kind: KindMail, Label: "Ann Smith · Invoice 4411"}}},
		{"an addressless marker that does not decode is dropped", []string{"x [citation:src_mail_A]"}, "x", nil},
		{"Chinese brackets and a zero-width space", []string{"y 【​citation:12】"},
			"y &#91;1&#93;", []Citation{{Kind: KindPassage, ChunkID: 12}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Number(c.texts)
			if got.Text != c.text {
				t.Errorf("text\n got %q\nwant %q", got.Text, c.text)
			}
			if !reflect.DeepEqual(got.Citations, c.cites) {
				t.Errorf("citations\n got %+v\nwant %+v", got.Citations, c.cites)
			}
		})
	}
}

func TestSourcesAreNamed(t *testing.T) {
	citations := []Citation{
		{Kind: KindPassage, ChunkID: 1},
		{Kind: KindPassage, ChunkID: 2},
		{Kind: KindPassage, ChunkID: 3},
		{Kind: KindWeb, URL: "https://example.org"},
		{Kind: KindMail, Label: "Ann"},
		{Kind: KindApp, Label: "Linear issue 4"},
	}
	got := Sources(citations, map[int64]Passage{1: {Title: "Notes", Page: 4}, 2: {Title: "Book"}})
	want := []Source{
		{Name: "Notes, p. 4"}, {Name: "Book"}, {Name: UnnamedSource},
		{Name: "https://example.org", Href: "https://example.org"},
		{Name: "Email: Ann"}, {Name: "Connected app: Linear issue 4"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if ids := ChunkIDs(citations); !reflect.DeepEqual(ids, []int64{1, 2, 3}) {
		t.Errorf("chunk ids %v", ids)
	}
}

func TestMathsAndDollarsForPandoc(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"a price stays text", "It costs $3 or $5.", `It costs \$3 or \$5.`},
		{"inline maths takes single dollars", "Area $$ \\pi r^2 $$ here", `Area $\pi r^2$ here`},
		{"displayed maths stays displayed", "Then\n\n$$\nx = 1\n$$\n\ndone", "Then\n\n$$x = 1$$\n\ndone"},
		{"a displayed formula loses blank lines", "$$\na\n\nb\n$$", "$$a\nb$$"},
		{"the other forms are tidied first", "\\(a\\) and \\[b\\]", "$a$ and $b$"},
		{"code keeps its dollars", "`$x` and\n```\necho $HOME\n```\n", "`$x` and\n```\necho $HOME\n```\n"},
		{"a tilde fence is code too", "~~~\n$ ls\n~~~\n", "~~~\n$ ls\n~~~\n"},
		{"an escaped dollar stays one", `\$4`, `\$4`},
		{"an unclosed pair is text", "$$ open", `\$\$ open`},
		{"backticked maths is maths", "so `$$a+b$$` holds", "so $a+b$ holds"},
		{"a sandbox link keeps its words", "[Download it](sandbox:/workspace/a.json)", "Download it"},
		{"a glued heading gets its line", "done.## Next", "done.\n\n## Next"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := forPandoc(tidy(c.in)); got != c.want {
				t.Errorf("got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestComposeWritesTheTitleDateAndSources(t *testing.T) {
	markdown, metadata := Compose(Document{
		Question: "Why is 2*3*4 = 24?\n  and $5",
		Date:     time.Date(2026, 3, 9, 23, 0, 0, 0, time.UTC),
		Answer:   "### Because\n\nIt is &#91;1&#93;.",
		Sources:  []Source{{Name: "Arithmetic [2nd ed]"}, {Name: "https://example.org/a b", Href: "https://example.org/a b"}},
	})
	var meta map[string]string
	if err := json.Unmarshal(metadata, &meta); err != nil {
		t.Fatal(err)
	}
	if meta["title"] != `Why is 2\*3\*4 \= 24\? and \$5` || meta["date"] != "9 March 2026" {
		t.Errorf("metadata %v", meta)
	}
	want := "### Because\n\nIt is &#91;1&#93;.\n\n### Sources\n\n" +
		"1. Arithmetic \\[2nd ed\\]\n" +
		"2. [https\\:\\/\\/example\\.org\\/a b](<https://example.org/a%20b>)\n\n"
	if string(markdown) != want {
		t.Errorf("markdown\n got %q\nwant %q", markdown, want)
	}
}

func TestComposeShortensALongQuestion(t *testing.T) {
	question := strings.Repeat("word ", 100)
	markdown, metadata := Compose(Document{Question: question, Answer: "Yes."})
	var meta map[string]string
	_ = json.Unmarshal(metadata, &meta)
	if !strings.HasSuffix(meta["title"], "…") || len([]rune(meta["title"])) > titleLimit+1 {
		t.Errorf("title %q", meta["title"])
	}
	if !strings.HasPrefix(string(markdown), "> word word") {
		t.Errorf("the whole question should open the body: %q", markdown[:40])
	}
	_, metadata = Compose(Document{Answer: "Yes."})
	_ = json.Unmarshal(metadata, &meta)
	if meta["title"] != "Answer" {
		t.Errorf("untitled %q", meta["title"])
	}
}

func TestSourcesHeadingFollowsTheAnswer(t *testing.T) {
	cases := map[string]int{"no headings": 2, "# One\n## Two": 1, "### Three\n```\n# not one\n```": 3}
	for answer, want := range cases {
		if got := topHeading(answer); got != want {
			t.Errorf("%q: got %d want %d", answer, got, want)
		}
	}
}

func TestReferenceIsADocx(t *testing.T) {
	data, err := referenceDocx()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range archive.File {
		names = append(names, file.Name)
	}
	for _, want := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml", "word/styles.xml", "word/footer1.xml", "word/_rels/document.xml.rels"} {
		if !strings.Contains(strings.Join(names, "\n"), want) {
			t.Errorf("%s missing from %v", want, names)
		}
	}
}

// scriptedBench answers each step as a test says.
type scriptedBench struct {
	output  string
	pdf     []byte
	written map[string][]byte
	ran     []string
}

func (b *scriptedBench) Run(_ context.Context, command string) (sandbox.Result, error) {
	b.ran = append(b.ran, command)
	if strings.Contains(command, "pandoc") {
		return sandbox.Result{Output: b.output}, nil
	}
	return sandbox.Result{}, nil
}

func (b *scriptedBench) ReadFile(context.Context, string, int64) ([]byte, error) { return b.pdf, nil }

func (b *scriptedBench) WriteFile(_ context.Context, path string, data []byte) error {
	b.written[path] = data
	return nil
}

func TestRenderSteps(t *testing.T) {
	ok := &scriptedBench{pdf: []byte("%PDF-1.7 ..."), written: map[string][]byte{}}
	pdf, err := Render(context.Background(), ok, Document{Answer: "Hi"})
	if err != nil || string(pdf) != "%PDF-1.7 ..." {
		t.Fatalf("pdf %q err %v", pdf, err)
	}
	if len(ok.written) != 4 {
		t.Errorf("written %v", ok.written)
	}
	if last := ok.ran[len(ok.ran)-1]; !strings.HasPrefix(last, "rm -rf -- '/tmp/soloclef-answer-") {
		t.Errorf("the directory is not removed last: %q", last)
	}

	refused := &scriptedBench{output: "bad\n" + markFailed + "pandoc\n", written: map[string][]byte{}}
	if _, err := Render(context.Background(), refused, Document{Answer: "Hi"}); !errors.Is(err, ErrRender) || !strings.Contains(err.Error(), `"pandoc"`) {
		t.Errorf("a failed step: %v", err)
	}
	notPDF := &scriptedBench{pdf: []byte("<html>"), written: map[string][]byte{}}
	if _, err := Render(context.Background(), notPDF, Document{Answer: "Hi"}); !errors.Is(err, ErrRender) {
		t.Errorf("not a PDF: %v", err)
	}
}

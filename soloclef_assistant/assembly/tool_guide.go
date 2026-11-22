package assembly

import (
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/academic"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/websearch"
)

// sourceGuide is what the prompt says each outside source is for, in the
// order it lists them. The tools' own descriptions say how to call them;
// this says when, so that the model reaches for the right one without the
// person naming it. A tool not offered to the turn is not mentioned.
var sourceGuide = []struct{ tool, use string }{
	{websearch.Exa.ToolName(), "searches the web (Exa): current events, facts that change, products, organisations, anything the documents and papers do not cover."},
	{websearch.Tavily.ToolName(), "searches the web (Tavily): the same kinds of question as a web search, from a different index."},
	{academic.PubMedTool, "searches PubMed: peer-reviewed biomedical and health research, with full text where PubMed Central has it."},
	{academic.ArxivTool, "searches arXiv: preprints in physics, mathematics, computer science, statistics and related fields."},
	{academic.PreprintTool, "searches bioRxiv and medRxiv: biology and medicine preprints, which are not peer reviewed."},
	{pagereader.ToolName, "reads web pages in full: an address the user gave, or a result whose snippet is not enough."},
	{pagereader.BrowserToolName, "opens a page in a real browser that runs its JavaScript: use it when web_crawl says a page is drawn by JavaScript or has little or no text, not as the first way to read a page."},
}

// toolsBlock is the prompt's <tools> block: which outside sources the turn
// has and what each is for. The person chose the tools once, in the
// composer's menu, and does not name one per message, so the model is told
// in so many words that choosing is its job.
func toolsBlock(offered map[string]bool) string {
	var lines []string
	for _, source := range sourceGuide {
		if offered[source.tool] {
			lines = append(lines, "- "+source.tool+" "+source.use)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "<tools>\nBesides the user's documents you have these sources. Decide yourself which a request needs and call them without being asked; the user does not pick tools per message. Use several when a question spans them, and search again with other words when the first results miss.\n" +
		strings.Join(lines, "\n") +
		"\nSay which kind of source a claim rests on when it matters (a preprint is not peer reviewed; a web page is not a paper). Reading a page sends a request to its address: read one when the answer needs it, not to browse.\n</tools>\n\n"
}

// groundingFallback is what the grounding block says to do when the
// documents do not answer: with outside sources, use them; without, ask
// before answering from general knowledge.
func groundingFallback(outside bool) string {
	if outside {
		return "If the documents do not hold enough to answer, use your other sources (the <tools> block) rather than guessing. If nothing you can search answers it, say so plainly and ask: \"Would you like me to answer from my general knowledge instead?\" Answer from general knowledge only after a clear yes, and say that you are doing so."
	}
	return "If the documents do not hold enough to answer, say so plainly and ask: \"Would you like me to answer from my general knowledge instead?\" Answer from general knowledge only after a clear yes, and say that you are doing so."
}

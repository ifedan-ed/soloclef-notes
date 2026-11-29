import katex from "katex";
// Chemistry: \ce{…} and \pu{…}, which the chat writes and the answer PDF prints.
import "katex/contrib/mhchem";

/**
 * A formula as KaTeX's HTML, for an element to draw as it renders. Plate's
 * useEquationElement draws it into the element after mounting, so a note's
 * maths came in a frame after its text. A formula KaTeX cannot read shows
 * its TeX in red (throwOnError: false), as in the chat.
 */
export function katexHtml(tex: string, displayMode: boolean): string {
	return katex.renderToString(tex, { displayMode, throwOnError: false });
}

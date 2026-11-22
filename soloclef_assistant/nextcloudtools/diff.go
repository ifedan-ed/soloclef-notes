package nextcloudtools

import (
	"strconv"
	"strings"
)

// DiffLine is one line of a comparison: Op is " " for a line kept, "-" for
// one taken out, "+" for one put in, and "…" for a run of kept lines left
// out of the card (Text then says how many).
type DiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// The bounds of a comparison: a card shows a change, not a document.
const (
	// mostDiffLines is the longest text compared line by line; a longer
	// one is shown as its two ends instead (the LCS table is the square of
	// it).
	mostDiffLines = 1500
	// diffContext is how many kept lines are shown around a change.
	diffContext = 2
	// mostShownLines bounds the lines a card is sent.
	mostShownLines = 200
)

// lineDiff compares two texts line by line, with the kept lines far from
// any change folded away. ok is false when either text is too long to
// compare, and the caller shows the two texts clipped instead.
func lineDiff(before, after string) ([]DiffLine, bool) {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	if len(a) > mostDiffLines || len(b) > mostDiffLines {
		return nil, false
	}
	// The longest common subsequence, from the end, so the walk below goes
	// forwards.
	table := make([][]int32, len(a)+1)
	for i := range table {
		table[i] = make([]int32, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else {
				table[i][j] = max(table[i+1][j], table[i][j+1])
			}
		}
	}
	var all []DiffLine
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			all = append(all, DiffLine{Op: " ", Text: a[i]})
			i, j = i+1, j+1
		// A line taken out is shown before the line put in its place.
		case i < len(a) && (j == len(b) || table[i+1][j] >= table[i][j+1]):
			all = append(all, DiffLine{Op: "-", Text: a[i]})
			i++
		default:
			all = append(all, DiffLine{Op: "+", Text: b[j]})
			j++
		}
	}
	// Keep the lines near a change; fold each other run of kept lines into
	// one marker.
	near := make([]bool, len(all))
	for index, line := range all {
		if line.Op == " " {
			continue
		}
		for k := max(0, index-diffContext); k <= min(len(all)-1, index+diffContext); k++ {
			near[k] = true
		}
	}
	var shown []DiffLine
	folded := 0
	flush := func() {
		if folded > 0 {
			shown = append(shown, DiffLine{Op: "…", Text: foldedText(folded)})
			folded = 0
		}
	}
	for index, line := range all {
		if line.Op == " " && !near[index] {
			folded++
			continue
		}
		flush()
		shown = append(shown, line)
	}
	flush()
	if len(shown) > mostShownLines {
		shown = append(shown[:mostShownLines], DiffLine{Op: "…", Text: "more changes not shown"})
	}
	return shown, true
}

func foldedText(lines int) string {
	if lines == 1 {
		return "1 line unchanged"
	}
	return strconv.Itoa(lines) + " lines unchanged"
}

// textChange is a long text's field change: line by line when it can be
// compared, else both ends clipped.
func textChange(field, before, after string) FieldChange {
	if lines, ok := lineDiff(before, after); ok && before != "" && after != "" {
		return FieldChange{Field: field, Lines: lines}
	}
	b, _ := clip(before, 2000)
	a, _ := clip(after, 2000)
	return FieldChange{Field: field, Before: b, After: a}
}

package preview

import "strings"

// Line kinds of a text difference.
const (
	lineRemoved = "-"
	lineAdded   = "+"
	// lineGap stands for unchanged lines between two changes. They are not
	// kept: they can hold what is particular to one node, and the nodes
	// that share a change would no longer share a difference.
	lineGap = "~"
)

// Line is one line of a text difference.
type Line struct {
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
}

// maxDiffCells bounds the table used to align two texts. Past it the
// differing part is given as removed and added in full.
const maxDiffCells = 4 << 20

// diffLines returns the changed lines from a to b.
func diffLines(a, b string) []Line {
	old, cur := splitLines(a), splitLines(b)
	start := 0
	for start < len(old) && start < len(cur) && old[start] == cur[start] {
		start++
	}
	end := 0
	for end < len(old)-start && end < len(cur)-start && old[len(old)-1-end] == cur[len(cur)-1-end] {
		end++
	}
	old, cur = old[start:len(old)-end], cur[start:len(cur)-end]
	var out []Line
	if len(old)*len(cur) > maxDiffCells {
		return appendAll(appendAll(out, lineRemoved, old), lineAdded, cur)
	}

	// common[i][j]: the longest common run of lines from old[i:], cur[j:].
	width := len(cur) + 1
	common := make([]int32, (len(old)+1)*width)
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(cur) - 1; j >= 0; j-- {
			if old[i] == cur[j] {
				common[i*width+j] = common[(i+1)*width+j+1] + 1
			} else {
				common[i*width+j] = max(common[(i+1)*width+j], common[i*width+j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(old) || j < len(cur) {
		switch {
		case i < len(old) && j < len(cur) && old[i] == cur[j]:
			if len(out) > 0 && out[len(out)-1].Kind != lineGap {
				out = append(out, Line{Kind: lineGap})
			}
			i++
			j++
		case j == len(cur) || (i < len(old) && common[(i+1)*width+j] >= common[i*width+j+1]):
			out = append(out, Line{Kind: lineRemoved, Text: old[i]})
			i++
		default:
			out = append(out, Line{Kind: lineAdded, Text: cur[j]})
			j++
		}
	}
	return out
}

func appendAll(out []Line, kind string, lines []string) []Line {
	for _, l := range lines {
		out = append(out, Line{Kind: kind, Text: l})
	}
	return out
}

// splitLines splits s into lines, telling a last line without a newline
// from one with.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if lines[len(lines)-1] == "" {
		return lines[:len(lines)-1]
	}
	lines[len(lines)-1] += "\n\\ No newline at end of file"
	return lines
}

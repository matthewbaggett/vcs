package lint

import (
	"regexp"
	"slices"
	"strings"

	"github.com/matthewbaggett/vale/v3/pkg/vale"
)

// Vale checks a text with the Vale facade, in process.
type Vale struct {
	c      *vale.Client
	ignore []*regexp.Regexp
	allow  []string
}

// NewVale builds a Vale checker. An empty ConfigPath makes Vale search for a .vale.ini.
func NewVale(o vale.Options) (*Vale, error) {
	c, err := vale.New(o)
	if err != nil {
		return nil, err
	}
	return &Vale{c: c}, nil
}

// SetIgnore sets the patterns that Vale reads as code. Each match in a text goes into a code
// span, so Vale skips it. The columns of the findings stay those of the original text.
func (v *Vale) SetIgnore(res []*regexp.Regexp) { v.ignore = res }

// SetAllow sets the rules and words that the checker excepts.
func (v *Vale) SetAllow(entries []string) { v.allow = entries }

// Name returns the name of the checker.
func (*Vale) Name() string { return "vale" }

// shortTextWords is the word count below which a text is too short for a readability score.
const shortTextWords = 20

// Check scans a Markdown text. Each alert is a finding, whatever its severity.
// A short text skips the Readability rules, because its score is noise.
func (v *Vale) Check(text string) ([]Finding, error) {
	marked, back := markIgnored(text, v.hidden())
	r, err := v.c.LintString(marked, ".md")
	return v.findings(text, back, r, err)
}

// CheckAs scans a text as if it were the file with this path. The sections of the .vale.ini
// that name a path or a glob then apply, as they do in a run on the file.
func (v *Vale) CheckAs(name, text string) ([]Finding, error) {
	marked, back := markIgnored(text, v.hidden())
	r, err := v.c.LintStringAs(marked, name)
	return v.findings(text, back, r, err)
}

func (v *Vale) findings(text string, back func(line, col int) int, r *vale.Result, err error) ([]Finding, error) {
	if err != nil {
		return nil, err
	}
	short := len(strings.Fields(text)) < shortTextWords
	var out []Finding
	for _, alerts := range r.Files {
		for _, a := range alerts {
			if short && strings.HasPrefix(a.Check, "Readability.") {
				continue
			}
			col := 0
			if len(a.Span) > 0 {
				col = back(a.Line, a.Span[0])
			}
			out = append(out, Finding{Checker: "vale", Line: a.Line, Column: col, Rule: a.Check, Message: a.Message})
		}
	}
	return dropAllowed(out, v.allow), nil
}

// hidden gives each pattern that Vale reads as code.
func (v *Vale) hidden() []*regexp.Regexp {
	return append(slices.Clone(v.ignore), allowExprs(v.allow)...)
}

// markIgnored wraps each match of a pattern in backticks, line by line, so Markdown reads it as
// a code span. It returns the new text and a function that maps a column of the new text back
// to the column of the original. With no pattern it returns the text as it was.
func markIgnored(text string, res []*regexp.Regexp) (string, func(line, col int) int) {
	if len(res) == 0 {
		return text, func(_, col int) int { return col }
	}
	lines := strings.Split(text, "\n")
	// added[i] holds the new columns, on line i+1, of each backtick that the wrap put in.
	added := make([][]int, len(lines))
	for i, ln := range lines {
		var spans [][2]int
		for _, re := range res {
			for _, m := range re.FindAllStringIndex(ln, -1) {
				if m[1] > m[0] {
					spans = append(spans, [2]int{m[0], m[1]})
				}
			}
		}
		spans = mergeSpans(spans)
		var b strings.Builder
		last := 0
		for _, sp := range spans {
			b.WriteString(ln[last:sp[0]])
			added[i] = append(added[i], len(b.String())+1)
			b.WriteByte('`')
			b.WriteString(ln[sp[0]:sp[1]])
			b.WriteByte('`')
			added[i] = append(added[i], len(b.String()))
			last = sp[1]
		}
		b.WriteString(ln[last:])
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n"), func(line, col int) int {
		if line < 1 || line > len(added) {
			return col
		}
		out := col
		for _, c := range added[line-1] {
			if c < col {
				out--
			}
		}
		return out
	}
}

// mergeSpans sorts byte spans and joins the ones that touch or overlap.
func mergeSpans(sp [][2]int) [][2]int {
	if len(sp) < 2 {
		return sp
	}
	for i := 1; i < len(sp); i++ {
		for j := i; j > 0 && sp[j][0] < sp[j-1][0]; j-- {
			sp[j], sp[j-1] = sp[j-1], sp[j]
		}
	}
	out := [][2]int{sp[0]}
	for _, s := range sp[1:] {
		last := &out[len(out)-1]
		if s[0] <= last[1] {
			if s[1] > last[1] {
				last[1] = s[1]
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

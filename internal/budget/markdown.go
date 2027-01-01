package budget

import (
	"fmt"
	"strings"
)

// Markdown writes the result in words, for a terminal or a GitHub job summary.
// failing are the findings that fail the check; known are findings that the
// baseline already had.
func Markdown(r *Report, failing, known []Finding, baseline bool) string {
	var b strings.Builder
	sources := map[string]bool{}
	names := 0
	for _, s := range r.Spans {
		sources[s.Service+"\x00"+s.Scope] = true
		names += len(s.Names)
	}
	fmt.Fprintf(&b, "## span-budget\n\n")
	if r.Counts.Spans == 0 && r.Counts.Points == 0 {
		b.WriteString("Nothing arrived. Check that the program sends OTLP over HTTP to the address that span-budget gave it.\n")
		return b.String()
	}
	switch {
	case len(failing) == 0 && baseline:
		b.WriteString("**Passed.** This change adds no names with IDs in them.\n\n")
	case len(failing) == 0:
		b.WriteString("**Passed.** No span name or metric attribute carries an ID.\n\n")
	case len(failing) == 1:
		b.WriteString("**Failed.** One place puts IDs into names. Each ID makes a new name, so a backend has to keep and index one more series for every user, order or request.\n\n")
	default:
		fmt.Fprintf(&b, "**Failed.** %d places put IDs into names. Each ID makes a new name, so a backend has to keep and index one more series for every user, order or request.\n\n", len(failing))
	}
	writeList(&b, failing)
	if len(known) > 0 {
		fmt.Fprintf(&b, "Already in the baseline, so not counted: %d.\n\n", len(known))
		writeList(&b, known)
	}
	distinct := "1 name"
	if names != 1 {
		distinct = fmt.Sprintf("%d different names", names)
	}
	fmt.Fprintf(&b, "Received %s with %s, and %s, in %s.\n",
		count(r.Counts.Spans, "span"), distinct, count(r.Counts.Points, "metric point"), count(r.Counts.Requests, "OTLP request"))
	return b.String()
}

// writeList ends with a blank line: in Markdown, a line right after a list
// item would otherwise become part of that item.
func writeList(b *strings.Builder, findings []Finding) {
	for _, f := range findings {
		writeFinding(b, f)
	}
	if len(findings) > 0 {
		b.WriteString("\n")
	}
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func writeFinding(b *strings.Builder, f Finding) {
	switch f.Kind {
	case SpanIDs:
		fmt.Fprintf(b, "- **%s**: %d span names that differ only by an ID, like `%s`. Shape: `%s`.\n",
			f.Where(), f.Count, strings.Join(f.Examples, "`, `"), f.Shape)
	case MetricIDs:
		fmt.Fprintf(b, "- **%s**: %d values that differ only by an ID, like `%s`. Shape: `%s`.\n",
			f.Where(), f.Count, strings.Join(f.Examples, "`, `"), f.Shape)
	case SpanTooMany:
		fmt.Fprintf(b, "- **%s**: %d different span names, more than allowed.\n", f.Where(), f.Count)
	case MetricTooMany:
		fmt.Fprintf(b, "- **%s**: %d different values, more than allowed.\n", f.Where(), f.Count)
	}
}

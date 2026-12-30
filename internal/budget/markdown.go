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
	for _, f := range failing {
		writeFinding(&b, f)
	}
	if len(known) > 0 {
		fmt.Fprintf(&b, "Already in the baseline, so not counted: %d.\n\n", len(known))
		for _, f := range known {
			writeFinding(&b, f)
		}
	}
	fmt.Fprintf(&b, "Received %d spans with %d different names, and %d metric points, in %d OTLP requests.\n",
		r.Counts.Spans, names, r.Counts.Points, r.Counts.Requests)
	return b.String()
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

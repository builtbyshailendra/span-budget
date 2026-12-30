// Package budget turns what was received into a report, and finds names that
// carry IDs: span names, or metric attribute values, that differ only by an ID.
package budget

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/builtbyshailendra/span-budget/internal/collect"
	"github.com/builtbyshailendra/span-budget/internal/shape"
)

// Report is what one run received. It is saved as JSON, so that a later run
// can be compared with it.
type Report struct {
	Spans   []SpanNames  `json:"spans"`
	Metrics []AttrValues `json:"metrics"`
	Counts  Counts       `json:"counts"`
}

// Counts says how much telemetry arrived.
type Counts struct {
	Spans    int `json:"spans"`
	Points   int `json:"metric_points"`
	Requests int `json:"otlp_requests"`
}

// SpanNames are the span names of one source, with how often each was seen.
type SpanNames struct {
	collect.Source
	Names map[string]int `json:"names"`
}

// AttrValues are the values that one metric attribute took.
type AttrValues struct {
	collect.Source
	Metric    string   `json:"metric"`
	Attribute string   `json:"attribute"`
	Values    []string `json:"values"`
	Overflow  int      `json:"values_not_kept,omitempty"`
}

// FromData builds a report.
func FromData(d *collect.Data) *Report {
	r := &Report{Spans: []SpanNames{}, Metrics: []AttrValues{}}
	r.Counts = Counts{d.Count.Spans, d.Count.Points, d.Count.Requests}
	for _, src := range d.Sources() {
		if names, ok := d.Spans[src]; ok {
			r.Spans = append(r.Spans, SpanNames{src, names})
		}
		for _, m := range sortedKeys(d.Metrics[src]) {
			for _, a := range sortedKeys(d.Metrics[src][m]) {
				vs := d.Metrics[src][m][a]
				r.Metrics = append(r.Metrics, AttrValues{src, m, a, sortedKeys(vs.Seen), vs.Overflow})
			}
		}
	}
	return r
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Load reads a report saved by Save.
func Load(path string) (*Report, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r Report
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &r, nil
}

// Save writes the report as JSON.
func (r *Report) Save(path string) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Rules say when a finding is made.
type Rules struct {
	// MinSame is how many different names with the same shape, and an ID in
	// it, make a finding.
	MinSame int
	// MaxNames is the most span names that one source may have. 0 means no limit.
	MaxNames int
	// MaxValues is the most values that one metric attribute may have. 0 means no limit.
	MaxValues int
}

// Finding is one problem.
type Finding struct {
	Kind      string   `json:"kind"`
	Service   string   `json:"service"`
	Scope     string   `json:"scope"`
	Metric    string   `json:"metric,omitempty"`
	Attribute string   `json:"attribute,omitempty"`
	Shape     string   `json:"shape,omitempty"`
	Count     int      `json:"count"`
	Examples  []string `json:"examples"`
}

// Kinds of findings.
const (
	SpanIDs       = "span names with IDs"
	SpanTooMany   = "too many span names"
	MetricIDs     = "metric attribute with IDs"
	MetricTooMany = "too many metric attribute values"
)

// Key identifies a finding, so that the same problem can be found in an
// earlier report.
func (f Finding) Key() string {
	return strings.Join([]string{f.Kind, f.Service, f.Scope, f.Metric, f.Attribute, f.Shape}, "\x00")
}

// Where says in words where the finding is.
func (f Finding) Where() string {
	src := collect.Source{Service: f.Service, Scope: f.Scope}.String()
	if f.Metric != "" {
		return fmt.Sprintf("%s, metric %s, attribute %s", src, f.Metric, f.Attribute)
	}
	return src
}

// Find returns the findings in a report.
func Find(r *Report, rules Rules) []Finding {
	var out []Finding
	for _, s := range r.Spans {
		names := sortedKeys(s.Names)
		for _, g := range byShape(names, rules.MinSame) {
			out = append(out, Finding{Kind: SpanIDs, Service: s.Service, Scope: s.Scope,
				Shape: g.shape, Count: len(g.members), Examples: first(g.members, 3)})
		}
		if rules.MaxNames > 0 && len(names) > rules.MaxNames {
			out = append(out, Finding{Kind: SpanTooMany, Service: s.Service, Scope: s.Scope,
				Count: len(names), Examples: first(names, 3)})
		}
	}
	for _, m := range r.Metrics {
		for _, g := range byShape(m.Values, rules.MinSame) {
			out = append(out, Finding{Kind: MetricIDs, Service: m.Service, Scope: m.Scope, Metric: m.Metric,
				Attribute: m.Attribute, Shape: g.shape, Count: len(g.members), Examples: first(g.members, 3)})
		}
		if n := len(m.Values) + m.Overflow; rules.MaxValues > 0 && n > rules.MaxValues {
			out = append(out, Finding{Kind: MetricTooMany, Service: m.Service, Scope: m.Scope, Metric: m.Metric,
				Attribute: m.Attribute, Count: n, Examples: first(m.Values, 3)})
		}
	}
	return out
}

type group struct {
	shape   string
	members []string
}

// byShape groups names by their shape, and returns the groups whose shape
// holds an ID and that have at least min members.
func byShape(names []string, min int) []group {
	if min < 2 {
		min = 2
	}
	m := map[string][]string{}
	for _, n := range names {
		s := shape.Of(n)
		// A name that is already its own shape, like a route template, holds no ID.
		if s != n && shape.HasID(s) {
			m[s] = append(m[s], n)
		}
	}
	var out []group
	for _, s := range sortedKeys(m) {
		if len(m[s]) >= min {
			out = append(out, group{s, m[s]})
		}
	}
	return out
}

func first(xs []string, n int) []string {
	if len(xs) > n {
		xs = xs[:n]
	}
	return append([]string{}, xs...)
}

// New returns the findings that the baseline doesn't have.
func New(findings, baseline []Finding) []Finding {
	old := map[string]bool{}
	for _, f := range baseline {
		old[f.Key()] = true
	}
	var out []Finding
	for _, f := range findings {
		if !old[f.Key()] {
			out = append(out, f)
		}
	}
	return out
}

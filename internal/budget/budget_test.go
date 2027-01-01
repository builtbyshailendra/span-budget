package budget

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/builtbyshailendra/span-budget/internal/collect"
)

func report(names ...string) *Report {
	m := map[string]int{}
	for _, n := range names {
		m[n]++
	}
	return &Report{Spans: []SpanNames{{collect.Source{Service: "shop", Scope: "http"}, m}}, Counts: Counts{Spans: len(names)}}
}

func TestFindSpanIDs(t *testing.T) {
	r := report("GET /users/1", "GET /users/2", "GET /users/3", "GET /health", "GET /users/{id}")
	got := Find(r, Rules{MinSame: 3})
	if len(got) != 1 || got[0].Kind != SpanIDs || got[0].Shape != "GET /users/{id}" || got[0].Count != 3 {
		t.Fatalf("got %+v", got)
	}
}

func TestFindNeedsMinSame(t *testing.T) {
	r := report("GET /users/1", "GET /users/2")
	if got := Find(r, Rules{MinSame: 3}); len(got) != 0 {
		t.Fatalf("two names should not be a finding, got %+v", got)
	}
}

func TestFindRouteNamesPass(t *testing.T) {
	r := report("GET /users/{user_id}", "POST /orders", "GET /v1/items", "GET /oauth2/callback")
	if got := Find(r, Rules{MinSame: 2}); len(got) != 0 {
		t.Fatalf("route names should pass, got %+v", got)
	}
}

func TestFindNamesFromCodePass(t *testing.T) {
	r := report("OAuth2LoginHandler", "OAuth2CallbackHandler", "OAuth2RefreshHandler")
	r.Metrics = []AttrValues{{
		Source: collect.Source{Service: "shop", Scope: "app"}, Metric: "errors", Attribute: "error.type",
		Values: []string{"OAuth2AuthenticationException", "Http2StreamException", "Base64DecodingException"},
	}}
	if got := Find(r, Rules{MinSame: 3}); len(got) != 0 {
		t.Fatalf("names from code should pass, got %+v", got)
	}
}

func TestFindMetricIDs(t *testing.T) {
	r := &Report{Metrics: []AttrValues{{
		Source: collect.Source{Service: "shop", Scope: "app"}, Metric: "orders", Attribute: "user",
		Values: []string{"u-1001", "u-1002", "u-1003", "u-1004"},
	}, {
		Source: collect.Source{Service: "shop", Scope: "app"}, Metric: "orders", Attribute: "region",
		Values: []string{"eu", "us", "ap"},
	}}}
	got := Find(r, Rules{MinSame: 3})
	if len(got) != 1 || got[0].Attribute != "user" || got[0].Count != 4 {
		t.Fatalf("got %+v", got)
	}
}

func TestFindLimits(t *testing.T) {
	r := report("a", "b", "c")
	got := Find(r, Rules{MinSame: 3, MaxNames: 2})
	if len(got) != 1 || got[0].Kind != SpanTooMany || got[0].Count != 3 {
		t.Fatalf("got %+v", got)
	}
}

func TestBaselineOnlyNewFail(t *testing.T) {
	old := Find(report("GET /users/1", "GET /users/2", "GET /users/3"), Rules{MinSame: 3})
	now := Find(report("GET /users/1", "GET /users/2", "GET /users/3", "GET /carts/7", "GET /carts/8", "GET /carts/9"), Rules{MinSame: 3})
	got := New(now, old)
	if len(got) != 1 || got[0].Shape != "GET /carts/{id}" {
		t.Fatalf("got %+v", got)
	}
}

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.json")
	r := report("GET /users/1", "GET /users/2", "GET /users/3")
	if err := r.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(Find(back, Rules{MinSame: 3})) != 1 {
		t.Fatal("finding lost after save and load")
	}
}

func TestMarkdown(t *testing.T) {
	r := report("GET /users/1", "GET /users/2", "GET /users/3")
	f := Find(r, Rules{MinSame: 3})
	md := Markdown(r, f, nil, false)
	for _, want := range []string{"**Failed.**", "shop / http", "GET /users/{id}"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown misses %q:\n%s", want, md)
		}
	}
	if md := Markdown(&Report{}, nil, nil, false); !strings.Contains(md, "Nothing arrived") {
		t.Errorf("empty report: %s", md)
	}
}

// In a GitHub job summary, a line right after a list item joins that item.
func TestMarkdownListsEndBeforeTheNextParagraph(t *testing.T) {
	r := report("GET /users/1", "GET /users/2", "GET /users/3")
	r.Counts.Requests = 3
	f := Find(r, Rules{MinSame: 3})
	for _, md := range []string{Markdown(r, f, nil, false), Markdown(r, nil, f, true)} {
		for _, line := range []string{"Received ", "Already in the baseline"} {
			i := strings.Index(md, line)
			if i > 0 && !strings.HasSuffix(md[:i], "\n\n") {
				t.Errorf("%q follows a list without a blank line:\n%s", line, md)
			}
		}
	}
}

func TestMarkdownCountsReadAsWords(t *testing.T) {
	r := report("GET /health")
	r.Counts.Requests = 1
	md := Markdown(r, nil, nil, false)
	if want := "Received 1 span with 1 name, and 0 metric points, in 1 OTLP request."; !strings.Contains(md, want) {
		t.Errorf("want %q in:\n%s", want, md)
	}
}

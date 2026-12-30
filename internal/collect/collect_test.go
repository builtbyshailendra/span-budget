package collect

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"testing"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

func traces(service string, names ...string) *coltrace.ExportTraceServiceRequest {
	var spans []*trace.Span
	for _, n := range names {
		spans = append(spans, &trace.Span{Name: n})
	}
	return &coltrace.ExportTraceServiceRequest{ResourceSpans: []*trace.ResourceSpans{{
		Resource: &resource.Resource{Attributes: []*common.KeyValue{{
			Key: "service.name", Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: service}},
		}}},
		ScopeSpans: []*trace.ScopeSpans{{Scope: &common.InstrumentationScope{Name: "http"}, Spans: spans}},
	}}}
}

func TestProtobufAndGzip(t *testing.T) {
	d := New()
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()

	body, _ := proto.Marshal(traces("shop", "GET /users/1", "GET /users/2"))
	resp, err := http.Post(srv.URL+"/v1/traces", "application/x-protobuf", bytes.NewReader(body))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("plain post: %v %v", err, resp)
	}

	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	zw.Write(body)
	zw.Close()
	req, _ := http.NewRequest("POST", srv.URL+"/v1/traces", &zipped)
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("Content-Encoding", "gzip")
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("gzip post: %v %v", err, resp)
	}

	src := Source{Service: "shop", Scope: "http"}
	if d.Count.Spans != 4 || d.Count.Requests != 2 || d.Spans[src]["GET /users/1"] != 2 {
		t.Fatalf("got %+v %+v", d.Count, d.Spans)
	}
}

func TestJSON(t *testing.T) {
	d := New()
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()
	body := `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"shop"}}]},
	  "scopeSpans":[{"scope":{"name":"http"},"spans":[{"name":"GET /users/7","someNewField":1}]}]}]}`
	resp, err := http.Post(srv.URL+"/v1/traces", "application/json", bytes.NewBufferString(body))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("json post: %v %v", err, resp)
	}
	if d.Spans[Source{Service: "shop", Scope: "http"}]["GET /users/7"] != 1 {
		t.Fatalf("got %+v", d.Spans)
	}
}

func TestBadBody(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/v1/traces", "application/x-protobuf", bytes.NewBufferString("not protobuf"))
	if err != nil || resp.StatusCode != 400 {
		t.Fatalf("want 400, got %v %v", err, resp)
	}
}

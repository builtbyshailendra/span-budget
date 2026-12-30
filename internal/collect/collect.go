// Package collect receives OTLP over HTTP and keeps only what a budget needs:
// which span names were seen, and which values each metric attribute took.
package collect

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"

	colmetric "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// MaxValues is how many different values are kept for one metric attribute.
// Beyond it, values are only counted.
const MaxValues = 10000

// Source names who sent the telemetry: the service and the instrumentation
// scope, for example "shop" and "opentelemetry.instrumentation.asgi".
type Source struct {
	Service string `json:"service"`
	Scope   string `json:"scope"`
}

func (s Source) String() string {
	if s.Scope == "" {
		return s.Service
	}
	return s.Service + " / " + s.Scope
}

// Data is everything that was received.
type Data struct {
	mu      sync.Mutex
	Spans   map[Source]map[string]int                // span name -> spans
	Metrics map[Source]map[string]map[string]*Values // metric -> attribute -> values
	Count   struct{ Spans, Points, Requests int }
}

// Values are the different values of one metric attribute.
type Values struct {
	Seen     map[string]bool
	Overflow int // values not kept because MaxValues was reached
}

// New returns empty Data.
func New() *Data {
	return &Data{Spans: map[Source]map[string]int{}, Metrics: map[Source]map[string]map[string]*Values{}}
}

// Handler serves /v1/traces and /v1/metrics, in protobuf or JSON, plain or gzip.
func (d *Data) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/traces", func(w http.ResponseWriter, r *http.Request) {
		var req coltrace.ExportTraceServiceRequest
		if !decode(w, r, &req) {
			return
		}
		d.addTraces(&req)
		respond(w, r, &coltrace.ExportTraceServiceResponse{})
	})
	mux.HandleFunc("/v1/metrics", func(w http.ResponseWriter, r *http.Request) {
		var req colmetric.ExportMetricsServiceRequest
		if !decode(w, r, &req) {
			return
		}
		d.addMetrics(&req)
		respond(w, r, &colmetric.ExportMetricsServiceResponse{})
	})
	mux.HandleFunc("/v1/logs", func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func isJSON(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
}

func decode(w http.ResponseWriter, r *http.Request, m proto.Message) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return false
	}
	var body io.Reader = r.Body
	if r.Header.Get("Content-Encoding") == "gzip" {
		z, err := gzip.NewReader(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return false
		}
		defer z.Close()
		body = z
	}
	b, err := io.ReadAll(io.LimitReader(body, 64<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	if isJSON(r) {
		err = protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(b, m)
	} else {
		err = proto.Unmarshal(b, m)
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("can't read OTLP: %v", err), http.StatusBadRequest)
		return false
	}
	return true
}

func respond(w http.ResponseWriter, r *http.Request, m proto.Message) {
	if isJSON(r) {
		b, _ := protojson.Marshal(m)
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
		return
	}
	b, _ := proto.Marshal(m)
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.Write(b)
}

func service(r *resource.Resource) string {
	for _, a := range r.GetAttributes() {
		if a.Key == "service.name" {
			return value(a.Value)
		}
	}
	return "unknown_service"
}

func value(v *common.AnyValue) string {
	switch x := v.GetValue().(type) {
	case *common.AnyValue_StringValue:
		return x.StringValue
	case *common.AnyValue_IntValue:
		return fmt.Sprint(x.IntValue)
	case *common.AnyValue_BoolValue:
		return fmt.Sprint(x.BoolValue)
	case *common.AnyValue_DoubleValue:
		return fmt.Sprint(x.DoubleValue)
	case nil:
		return ""
	default:
		b, _ := protojson.Marshal(v)
		return string(b)
	}
}

func (d *Data) addTraces(req *coltrace.ExportTraceServiceRequest) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Count.Requests++
	for _, rs := range req.ResourceSpans {
		svc := service(rs.Resource)
		for _, ss := range rs.ScopeSpans {
			src := Source{svc, ss.GetScope().GetName()}
			if d.Spans[src] == nil {
				d.Spans[src] = map[string]int{}
			}
			for _, s := range ss.Spans {
				d.Spans[src][s.Name]++
				d.Count.Spans++
			}
		}
	}
}

func (d *Data) addMetrics(req *colmetric.ExportMetricsServiceRequest) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Count.Requests++
	for _, rm := range req.ResourceMetrics {
		svc := service(rm.Resource)
		for _, sm := range rm.ScopeMetrics {
			src := Source{svc, sm.GetScope().GetName()}
			if d.Metrics[src] == nil {
				d.Metrics[src] = map[string]map[string]*Values{}
			}
			for _, m := range sm.Metrics {
				if d.Metrics[src][m.Name] == nil {
					d.Metrics[src][m.Name] = map[string]*Values{}
				}
				for _, attrs := range points(m) {
					d.Count.Points++
					for _, a := range attrs {
						vs := d.Metrics[src][m.Name][a.Key]
						if vs == nil {
							vs = &Values{Seen: map[string]bool{}}
							d.Metrics[src][m.Name][a.Key] = vs
						}
						v := value(a.Value)
						switch {
						case vs.Seen[v]:
						case len(vs.Seen) < MaxValues:
							vs.Seen[v] = true
						default:
							vs.Overflow++
						}
					}
				}
			}
		}
	}
}

func points(m *metrics.Metric) [][]*common.KeyValue {
	var out [][]*common.KeyValue
	switch x := m.Data.(type) {
	case *metrics.Metric_Gauge:
		for _, p := range x.Gauge.DataPoints {
			out = append(out, p.Attributes)
		}
	case *metrics.Metric_Sum:
		for _, p := range x.Sum.DataPoints {
			out = append(out, p.Attributes)
		}
	case *metrics.Metric_Histogram:
		for _, p := range x.Histogram.DataPoints {
			out = append(out, p.Attributes)
		}
	case *metrics.Metric_ExponentialHistogram:
		for _, p := range x.ExponentialHistogram.DataPoints {
			out = append(out, p.Attributes)
		}
	case *metrics.Metric_Summary:
		for _, p := range x.Summary.DataPoints {
			out = append(out, p.Attributes)
		}
	}
	return out
}

// Sources returns every source that sent spans or metrics, sorted.
func (d *Data) Sources() []Source {
	d.mu.Lock()
	defer d.mu.Unlock()
	seen := map[Source]bool{}
	for s := range d.Spans {
		seen[s] = true
	}
	for s := range d.Metrics {
		seen[s] = true
	}
	out := make([]Source, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

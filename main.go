// span-budget fails a build when a change puts IDs into span names or metric
// attributes. It receives OTLP over HTTP while your tests run, then looks for
// names that differ only by an ID, like "GET /users/41" and "GET /users/42".
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/builtbyshailendra/span-budget/internal/budget"
	"github.com/builtbyshailendra/span-budget/internal/collect"
)

const usage = `span-budget fails a build when a change puts IDs into span names or metric attributes.

  span-budget run [flags] -- COMMAND [ARGS...]
      Runs COMMAND with OTEL_EXPORTER_OTLP_ENDPOINT pointing at span-budget,
      then checks what arrived.
  span-budget serve [flags]
      Receives OTLP on --listen until it is stopped (Ctrl-C or SIGTERM),
      then writes --report and checks it. For tests that run in containers.
  span-budget check [flags] REPORT
      Checks a report written earlier.
  span-budget version
      Prints the version, or the commit it was built from.

Flags:
`

type options struct {
	rules    budget.Rules
	baseline string
	report   string
	listen   string
	grace    time.Duration
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		flags(nil).PrintDefaults()
		os.Exit(2)
	}
	var o options
	fs := flags(&o)
	cmd, args := os.Args[1], os.Args[2:]
	fs.Parse(args)
	var code int
	var err error
	switch cmd {
	case "run":
		code, err = run(o, fs.Args())
	case "serve":
		code, err = serve(o)
	case "check":
		if fs.NArg() != 1 {
			err = errors.New("check needs one report")
			break
		}
		var r *budget.Report
		if r, err = budget.Load(fs.Arg(0)); err == nil {
			code, err = check(o, r)
		}
	case "version", "-version", "--version":
		info, ok := debug.ReadBuildInfo()
		fmt.Println(versionString(info, ok))
		return
	case "help", "-h", "--help":
		fmt.Fprint(os.Stdout, usage)
		fs.SetOutput(os.Stdout)
		fs.PrintDefaults()
		return
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "span-budget:", err)
		os.Exit(2)
	}
	os.Exit(code)
}

func flags(o *options) *flag.FlagSet {
	if o == nil {
		o = &options{}
	}
	fs := flag.NewFlagSet("span-budget", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), usage)
		fs.PrintDefaults()
	}
	fs.IntVar(&o.rules.MinSame, "min-same", 3, "how many names that differ only by an ID make a finding")
	fs.IntVar(&o.rules.MaxNames, "max-names", 0, "most span names one instrumentation may use (0: no limit)")
	fs.IntVar(&o.rules.MaxValues, "max-values", 0, "most values one metric attribute may take (0: no limit)")
	fs.StringVar(&o.baseline, "baseline", "", "an earlier report: only findings that it doesn't have fail")
	fs.StringVar(&o.report, "report", "span-budget.json", "where run and serve write the report")
	fs.StringVar(&o.listen, "listen", "127.0.0.1:4318", "where serve receives OTLP over HTTP")
	fs.DurationVar(&o.grace, "grace", 2*time.Second, "how long run waits for late exports after COMMAND ends")
	return fs
}

func run(o options, argv []string) (int, error) {
	if len(argv) == 0 {
		return 0, errors.New("run needs a command after --")
	}
	data := collect.New()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	srv := &http.Server{Handler: data.Handler()}
	go srv.Serve(ln)
	endpoint := "http://" + ln.Addr().String()
	fmt.Fprintf(os.Stderr, "span-budget: receiving OTLP on %s\n", endpoint)

	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.Env = append(os.Environ(),
		"OTEL_EXPORTER_OTLP_ENDPOINT="+endpoint,
		"OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf",
		"OTEL_TRACES_EXPORTER=otlp",
		"OTEL_METRICS_EXPORTER=otlp",
		"OTEL_LOGS_EXPORTER=none",
		"OTEL_BSP_SCHEDULE_DELAY=200",
		"OTEL_METRIC_EXPORT_INTERVAL=1000",
	)
	runErr := c.Run()
	time.Sleep(o.grace)
	srv.Shutdown(context.Background())

	code, err := finish(o, data)
	if err != nil {
		return code, err
	}
	var exit *exec.ExitError
	if errors.As(runErr, &exit) {
		fmt.Fprintf(os.Stderr, "span-budget: %s ended with exit code %d\n", argv[0], exit.ExitCode())
		return exit.ExitCode(), nil
	}
	if runErr != nil {
		return 0, runErr
	}
	return code, nil
}

func serve(o options) (int, error) {
	data := collect.New()
	ln, err := net.Listen("tcp", o.listen)
	if err != nil {
		return 0, err
	}
	srv := &http.Server{Handler: data.Handler()}
	go srv.Serve(ln)
	fmt.Fprintf(os.Stderr, "span-budget: receiving OTLP on http://%s until stopped\n", ln.Addr())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	return finish(o, data)
}

func finish(o options, data *collect.Data) (int, error) {
	r := budget.FromData(data)
	if err := r.Save(o.report); err != nil {
		return 0, err
	}
	fmt.Fprintf(os.Stderr, "span-budget: report written to %s\n", o.report)
	return check(o, r)
}

func check(o options, r *budget.Report) (int, error) {
	found := budget.Find(r, o.rules)
	failing, known := found, []budget.Finding(nil)
	if o.baseline != "" {
		base, err := budget.Load(o.baseline)
		if err != nil {
			return 0, err
		}
		failing = budget.New(found, budget.Find(base, o.rules))
		known = budget.New(found, failing)
	}
	md := budget.Markdown(r, failing, known, o.baseline != "")
	fmt.Print(md)
	if path := os.Getenv("GITHUB_STEP_SUMMARY"); path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			f.WriteString(md + "\n")
			f.Close()
		}
	}
	if r.Counts.Spans == 0 && r.Counts.Points == 0 {
		return 1, nil
	}
	if len(failing) > 0 {
		return 1, nil
	}
	return 0, nil
}

// versionString names the release when installed with go install @vX.Y.Z,
// and the commit when built from a checkout.
func versionString(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return "span-budget (unknown version)"
	}
	if info.Main.Version != "(devel)" && info.Main.Version != "" {
		return "span-budget " + info.Main.Version
	}
	v := "span-budget (devel)"
	var rev string
	var modified bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if len(rev) > 11 {
		rev = rev[:11]
	}
	if rev != "" {
		v += " " + rev
	}
	if modified {
		v += ", with uncommitted changes"
	}
	return v
}

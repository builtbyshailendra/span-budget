#!/usr/bin/env bash
# The same app and the same 50 requests, with and without one change in OpenTelemetry's ASGI middleware.
# Run it from the root of this repository. It needs Go, Python 3.13 and git, and takes a few minutes.
set -euo pipefail

CORE=b2fb5f13069864099672bd8f4c2cd0c4613f018c    # open-telemetry/opentelemetry-python
BASE=761a478ead01b676ed727fc2a717bb0049dc90c4    # open-telemetry/opentelemetry-python-contrib
CHANGE=e473854fe254816cb092c88d05e024e3f0745bd8  # builtbyshailendra/opentelemetry-python-contrib: BASE and one commit
RUNS=${RUNS:-3}
PYTHON=${PYTHON:-python3.13}

core() { echo "opentelemetry-$1 @ git+https://github.com/open-telemetry/opentelemetry-python@$CORE#subdirectory=$2"; }
contrib() { echo "opentelemetry-$1 @ git+https://github.com/$2/opentelemetry-python-contrib@$3#subdirectory=$4"; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go build -o "$work/span-budget" .

setup() {  # folder, owner and commit of the ASGI middleware
  "$PYTHON" -m venv "$work/$1"
  "$work/$1/bin/pip" install --quiet httpx==0.29.0 fastapi==0.170.7 \
    "$(core api opentelemetry-api)" \
    "$(core sdk opentelemetry-sdk)" \
    "$(core semantic-conventions opentelemetry-semantic-conventions)" \
    "$(core proto opentelemetry-proto)" \
    "$(core exporter-otlp-proto-common exporter/opentelemetry-exporter-otlp-proto-common)" \
    "$(core exporter-otlp-common exporter/opentelemetry-exporter-otlp-common)" \
    "$(core exporter-http-transport exporter/opentelemetry-exporter-http-transport)" \
    "$(core exporter-otlp-proto-http exporter/opentelemetry-exporter-otlp-proto-http)" \
    "$(contrib instrumentation open-telemetry $BASE opentelemetry-instrumentation)" \
    "$(contrib util-http open-telemetry $BASE util/opentelemetry-util-http)" \
    "$(contrib instrumentation-fastapi open-telemetry $BASE instrumentation/opentelemetry-instrumentation-fastapi)" \
    "$(contrib instrumentation-asgi "$2" "$3" instrumentation/opentelemetry-instrumentation-asgi)"
  "$work/$1/bin/pip" freeze > "$work/$1.txt"
}
setup before open-telemetry "$BASE"
setup after builtbyshailendra "$CHANGE"

echo "What differs between the two environments:"
diff "$work/before.txt" "$work/after.txt" || true
echo

for mode in default http http/dup; do
  for app in asgi_app fastapi_app; do
    for side in before after; do
      for run in $(seq "$RUNS"); do
        out="$work/$side.md"
        OTEL_SEMCONV_STABILITY_OPT_IN=${mode#default} "$work/span-budget" run --report "$work/$side.json" -- \
          "$work/$side/bin/python" "examples/python/$app.py" > "$out" 2> "$work/$side.err" && result=passes || result=fails
        echo "$mode | $app | $side | run $run | $(grep -o '[0-9]* spans with [0-9]* different names' "$out") | $result"
      done
    done
  done
done

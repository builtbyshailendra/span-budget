# span-budget

span-budget fails a build when a change puts IDs into span names or metric attributes.

A span name like `GET /users/42` is a new name for every user. So is a metric label like `user="u-1001"`. Tracing and metrics backends keep and index each distinct name, so these names make storage and bills grow with traffic, and they make dashboards hard to read. The usual fix is a route template, like `GET /users/{user_id}`. The problem is easy to add and hard to see in review, because the code looks fine. It only shows when you look at the telemetry it sends.

span-budget looks at that telemetry. It receives OTLP over HTTP while your tests run. Then it groups the names by shape: it replaces numbers, UUIDs, long hex strings and long mixed tokens with `{id}`. When three or more names have the same shape with an `{id}` in it, that is a finding, and the step fails.

## What it found in real OpenTelemetry packages

The two programs in [`examples/python`](examples/python) send the same 50 requests, `GET /users/1` to `GET /users/50`.

- [`asgi_app.py`](examples/python/asgi_app.py) uses only OpenTelemetry's ASGI middleware. The middleware doesn't know the route, so it puts the path in the span name.
- [`fastapi_app.py`](examples/python/fastapi_app.py) uses OpenTelemetry's FastAPI instrumentation, which knows the route.

| Program | Spans | Different span names | span-budget |
|---|---|---|---|
| ASGI middleware alone | 150 | 100 | fails: `GET /users/{id}` and `GET /users/{id} http send`, 50 names each |
| FastAPI instrumentation | 150 | 2 | passes |

The package versions are in [`requirements.txt`](examples/python/requirements.txt). The `proof` job in [`ci.yml`](.github/workflows/ci.yml) runs both programs three times on GitHub's `ubuntu-24.04` runners on every push and pull request, and checks these numbers each time. I also ran them three times in a Linux container, with the same numbers.

This compares two instrumentations, not a problem and its fix. For that, [`experiments/asgi-default-name`](experiments/asgi-default-name) changes one commit in the ASGI middleware and nothing else: the 100 names become 2.

## Use it in GitHub Actions

```yaml
- uses: builtbyshailendra/span-budget@606511a7ec941d8dc3346f8bd1e168cb895218b6
  with:
    run: pytest
```

`run` is the command that runs your tests. span-budget sets `OTEL_EXPORTER_OTLP_ENDPOINT` and the other `OTEL_` variables for it, so an app that uses the OpenTelemetry SDK's environment settings sends its telemetry to span-budget without code changes. The result goes into the job summary.

If your app already has names with IDs, save a report from `main` in the repository and pass it as `baseline`. Then only new findings fail:

```yaml
- uses: builtbyshailendra/span-budget@606511a7ec941d8dc3346f8bd1e168cb895218b6
  with:
    run: pytest
    baseline: span-budget.json
```

Other inputs: `min-same` (default 3), `max-names`, `max-values` and `report`. See [`action.yml`](action.yml).

## Use it on your machine

You need Go.

```sh
go install github.com/builtbyshailendra/span-budget@606511a7ec941d8dc3346f8bd1e168cb895218b6
span-budget run -- pytest
```

For tests that run in containers, start a receiver and point the containers at it. It checks the names when you stop it with Ctrl-C or SIGTERM:

```sh
span-budget serve --listen 0.0.0.0:4318 --report out.json
```

`span-budget check --baseline old.json new.json` compares two reports. `span-budget version` prints the release, or the commit it was built from.

Exit codes: 0 when nothing is wrong, 1 when there are findings or nothing arrived, 2 when span-budget itself can't run. In `run`, a failing test command wins, and span-budget exits with its code.

## What it can't do

- It only sees what your tests send. A code path that no test runs is not checked.
- It only takes OTLP over HTTP (port 4318 style), in protobuf or JSON. It doesn't take OTLP over gRPC, Zipkin or Jaeger.
- It finds IDs by their look: numbers, UUIDs, hex of 8 or more characters, and tokens of 16 or more characters that mix letters and digits. It misses IDs that are plain words, like user names or email addresses. It can also flag a number that is not an ID, like the year in `GET /reports/2025`; raise `min-same` or use a baseline then.
- A long name from code with one number in it, like `OAuth2LoginHandler`, is not taken for an ID. Now and then a random ID looks like that too. In a test with random IDs of 16 to 27 characters, five of them were enough for a finding in at least 98 of 100 tries.
- It needs at least `min-same` different values to see a pattern. A test that sends one user ID shows nothing.
- It keeps at most 10,000 values per metric attribute.
- It reads span names and metric attributes only. It doesn't look at span attributes or logs.

## How it relates to OpenTelemetry Weaver

[Weaver](https://github.com/open-telemetry/weaver)'s `live-check` checks telemetry against a semantic convention registry, one sample at a time. span-budget counts distinct names across all samples, which is what makes high cardinality visible. The two can run side by side.

## License

MIT

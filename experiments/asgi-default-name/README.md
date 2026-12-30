# One change in the ASGI middleware, measured

[`examples/python`](../../examples/python) compares two ways to instrument an app. This compares one of them with itself: the same app, the same 50 requests and the same packages, except for one commit in OpenTelemetry's ASGI middleware.

**The change:** if the middleware doesn't know the route, an HTTP span gets the method as its name (`GET`), not the method and the path (`GET /users/1`). OpenTelemetry's [HTTP conventions](https://github.com/open-telemetry/semantic-conventions/blob/v1.45.0/docs/http/http-spans.md#name) ask for that, because a path can have an ID in it.

| App | Without the change | With it |
|---|---|---|
| [`asgi_app.py`](../../examples/python/asgi_app.py), the ASGI middleware alone | 150 spans, 100 names, span-budget fails | 150 spans, 2 names, span-budget passes |
| [`fastapi_app.py`](../../examples/python/fastapi_app.py), which should not change | 150 spans, 2 names, passes | 150 spans, 2 names, passes |

I ran each app three times on each side, in all three modes of `OTEL_SEMCONV_STABILITY_OPT_IN` (not set, `http` and `http/dup`), on 31 December 2026 with Python 3.13.18 on Linux. All 36 runs gave these numbers.

## What was compared

| Packages | Commit |
|---|---|
| API, SDK and exporter, on both sides | [`open-telemetry/opentelemetry-python@b2fb5f1`](https://github.com/open-telemetry/opentelemetry-python/commit/b2fb5f13069864099672bd8f4c2cd0c4613f018c) |
| Instrumentations, on both sides | [`open-telemetry/opentelemetry-python-contrib@761a478`](https://github.com/open-telemetry/opentelemetry-python-contrib/commit/761a478ead01b676ed727fc2a717bb0049dc90c4) |
| ASGI middleware with the change | [`builtbyshailendra/opentelemetry-python-contrib@e473854`](https://github.com/builtbyshailendra/opentelemetry-python-contrib/commit/e473854fe254816cb092c88d05e024e3f0745bd8), which is `761a478` and one commit |

`pip freeze` shows one line that differs between the two sides: the ASGI middleware.

## Run it again

From the root of this repository, with Go, Python 3.13 and git:

```sh
experiments/asgi-default-name/compare.sh
```

It prints what differs between the two environments, and then one line for each run. It took three minutes here.

## What this doesn't show

- The change is a commit in my fork. It isn't merged or released. OpenTelemetry tracks the problem in [issue 5456](https://github.com/open-telemetry/opentelemetry-python-contrib/issues/5456). That's why this is not part of the CI here.
- The app has one route. With the change, all routes behind the bare middleware share the name `GET`. The path stays in the span's attributes (`http.target` and `http.url`, or `url.path`). To tell routes apart by name, use an instrumentation that knows the route, or give the middleware your own `default_span_details`.
- Names of WebSocket spans still have the path in them.

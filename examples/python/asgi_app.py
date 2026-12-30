"""A plain ASGI app behind OpenTelemetry's ASGI middleware, asked for 50 users."""

import asyncio

import httpx
from opentelemetry.instrumentation.asgi import OpenTelemetryMiddleware

import telemetry


async def app(scope, receive, send):
    await send({"type": "http.response.start", "status": 200, "headers": [(b"content-type", b"text/plain")]})
    await send({"type": "http.response.body", "body": b"ok"})


async def main() -> None:
    client = httpx.AsyncClient(transport=httpx.ASGITransport(app=OpenTelemetryMiddleware(app)), base_url="http://shop")
    async with client:
        for user in range(1, 51):
            response = await client.get(f"/users/{user}")
            response.raise_for_status()


if __name__ == "__main__":
    telemetry.setup("asgi-shop")
    asyncio.run(main())
    telemetry.shutdown()

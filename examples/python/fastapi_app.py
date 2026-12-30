"""The same 50 requests to a FastAPI app with OpenTelemetry's FastAPI instrumentation."""

import asyncio

import httpx
from fastapi import FastAPI
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor

import telemetry

telemetry.setup("fastapi-shop")
app = FastAPI()


@app.get("/users/{user_id}")
async def user(user_id: int) -> dict:
    return {"id": user_id}


FastAPIInstrumentor.instrument_app(app)


async def main() -> None:
    client = httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://shop")
    async with client:
        for user_id in range(1, 51):
            response = await client.get(f"/users/{user_id}")
            response.raise_for_status()


if __name__ == "__main__":
    asyncio.run(main())
    telemetry.shutdown()

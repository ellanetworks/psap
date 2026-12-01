---
description: RESTful API reference for Ella PSAP.
---

# API

## Authentication

The API has no authentication. Run Ella PSAP on a test network.

## Responses

Ella PSAP's API responses are JSON objects. A successful response carries a `result`:

```json
{
    "result": "Result content"
}
```

A failed response carries an `error`:

```json
{
    "error": "Error message"
}
```

`GET /api/v1/livez` answers 204 with no body. `GET /api/v1/readyz` answers 200 when ready and 503 when not, with the same body in both cases. `GET /api/v1/metrics` returns text in the [Prometheus exposition format](https://prometheus.io/docs/instrumenting/exposition_formats/#text-format-details), `GET /api/v1/openapi.yaml` returns YAML, and unknown paths and methods answer in plain text.

Request bodies are JSON. Unknown fields are rejected.

## OpenAPI Specification

The full API is described by an [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0) specification embedded in the binary. Fetch it from any running Ella PSAP instance:

```
GET /api/v1/openapi.yaml
```

## Status codes

- 200 - Success.
- 204 - No content.
- 400 - Bad request.
- 404 - Not found.
- 405 - Method not allowed.
- 500 - Internal server error.
- 503 - Not ready. See [Check readiness](status.md#check-readiness).

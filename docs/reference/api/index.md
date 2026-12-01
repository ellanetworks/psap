---
description: RESTful API reference for Ella PSAP.
---

# API

The RESTful API of Ella PSAP, under `/api/v1`.

## Authentication

The API has no authentication.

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

## OpenAPI Specification

An [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0) specification describes the full API:

```
GET /api/v1/openapi.yaml
```

## Status codes

HTTP status codes the API answers with.

- 200 - Success.
- 201 - Created.
- 204 - No content.
- 400 - Bad request.
- 404 - Not found.
- 405 - Method not allowed.
- 409 - Conflict.
- 500 - Internal server error.
- 503 - Not ready. See [Check readiness](status.md#check-readiness).

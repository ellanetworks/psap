---
description: RESTful API reference for viewing the status and health of Ella PSAP.
---

# Status

## Get the Status

This path returns the version of Ella PSAP.

| Method | Path             |
| ------ | ---------------- |
| GET    | `/api/v1/status` |

### Response Fields

| Field      | Type   | Description |
| ---------- | ------ | ----------- |
| `version`  | string | Version. |
| `revision` | string | Git commit of the build. Empty in development builds. |

### Sample Response

```json
{
    "result": {
        "version": "v0.0.1",
        "revision": ""
    }
}
```

## Check Liveness

This path answers while the process serves HTTP.

| Method | Path            |
| ------ | --------------- |
| GET    | `/api/v1/livez` |

It answers `204 No Content`.

## Check Readiness

This path returns whether Ella PSAP is ready to receive traffic. The response has `Cache-Control: no-store`.

| Method | Path             |
| ------ | ---------------- |
| GET    | `/api/v1/readyz` |

### Checks

| Name       | Passes when |
| ---------- | ----------- |
| `database` | The database answers. |

### Response Fields

| Field             | Type    | Description |
| ----------------- | ------- | ----------- |
| `ready`           | boolean | Whether every check passes. |
| `checks`          | array   | The result of each check. |
| `checks[].name`   | string  | The name of the check. |
| `checks[].ok`     | boolean | Whether the check passes. |
| `checks[].detail` | string  | Why the check fails. Empty when it passes. |

### Sample Response

```json
{
    "result": {
        "ready": true,
        "checks": [
            {
                "name": "database",
                "ok": true,
                "detail": ""
            }
        ]
    }
}
```

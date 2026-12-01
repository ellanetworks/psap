---
description: RESTful API reference for the settings of Ella PSAP.
---

# Settings

## Get the Retention

This path returns how long Ella PSAP keeps its records.

| Method | Path                          |
| ------ | ----------------------------- |
| GET    | `/api/v1/settings/retention`  |

### Response Fields

| Field          | Type    | Description |
| -------------- | ------- | ----------- |
| `max_age_days` | integer | Records older than this many days are deleted. |
| `max_calls`    | integer | Beyond this many calls, the oldest are deleted. |

### Sample Response

```json
{
    "result": {
        "max_age_days": 7,
        "max_calls": 10000
    }
}
```

## Update the Retention

| Method | Path                          |
| ------ | ----------------------------- |
| PUT    | `/api/v1/settings/retention`  |

### Parameters

| Name           | Type    | Description |
| -------------- | ------- | ----------- |
| `max_age_days` | integer | From 1 to 3650. |
| `max_calls`    | integer | From 1 to 1000000. |

### Sample Request

```json
{
    "max_age_days": 30,
    "max_calls": 10000
}
```

### Sample Response

```json
{
    "result": {
        "max_age_days": 30,
        "max_calls": 10000
    }
}
```

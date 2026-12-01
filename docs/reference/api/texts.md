---
description: RESTful API reference for the texts of Ella PSAP.
---

# Texts

## Get the Text Retention

Returns how long Ella PSAP keeps texts.

| Method | Path                      |
| ------ | ------------------------- |
| GET    | `/api/v1/texts/retention` |

### Response Fields

| Field          | Type    | Description |
| -------------- | ------- | ----------- |
| `max_age_days` | integer | Texts older than this many days are deleted. |

### Sample Response

```json
{
    "result": {
        "max_age_days": 7
    }
}
```

## Update the Text Retention

Sets how long Ella PSAP keeps texts.

| Method | Path                      |
| ------ | ------------------------- |
| PUT    | `/api/v1/texts/retention` |

### Request Body

| Field          | Type    | Required | Description |
| -------------- | ------- | -------- | ----------- |
| `max_age_days` | integer | Yes      | From 1 to 3650. |

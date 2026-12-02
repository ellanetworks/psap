---
description: RESTful API reference for initializing Ella PSAP.
---

# Initialize

The creation of the first user.

## Initialize Ella PSAP

Creates the first Admin user of a new Ella PSAP and logs them in.

| Method | Path           |
| ------ | -------------- |
| POST   | `/api/v1/init` |

### Request Body

| Field      | Type   | Required | Description |
| ---------- | ------ | -------- | ----------- |
| `email`    | string | Yes      | Email address. ASCII letters are stored in lower case. |
| `password` | string | Yes      | 8 to 72 bytes. |

### Response Fields

| Field     | Type   | Description |
| --------- | ------ | ----------- |
| `message` | string | `System initialized successfully`. |
| `token`   | string | Access token, valid for 15 minutes. |

### Sample Request

```json
{
    "email": "admin@example.com",
    "password": "correct horse"
}
```

### Sample Response

```json
{
    "result": {
        "message": "System initialized successfully",
        "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
    }
}
```

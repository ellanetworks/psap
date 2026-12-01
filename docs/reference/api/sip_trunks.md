---
description: RESTful API reference for the SIP trunks of Ella PSAP.
---

# SIP Trunks

The networks Ella PSAP accepts emergency calls from, over [SIP](../sip.md).

## List SIP Trunks

Returns every SIP trunk.

| Method | Path                |
| ------ | ------------------- |
| GET    | `/api/v1/sip-trunks` |

### Response Fields

| Field | Type | Description |
| ----- | ---- | ----------- |
| `items` | array | The SIP trunks, by name. |
| `items[].name` | string | Name of the trunk. |
| `items[].enabled` | boolean | Whether Ella PSAP accepts requests from the trunk. |
| `items[].inbound_cidrs` | array | The networks the trunk's requests come from, in CIDR notation. |
| `items[].created_at` | string | Time the trunk was added. |

### Sample Response

```json
{
    "result": {
        "items": [
            {
                "name": "ella-ims",
                "enabled": true,
                "inbound_cidrs": ["10.90.3.0/24"],
                "created_at": "2026-12-01T12:00:00.000Z"
            }
        ]
    }
}
```

## Add a SIP Trunk

Adds a SIP trunk, and accepts requests from it at once when it is enabled.

| Method | Path                |
| ------ | ------------------- |
| POST   | `/api/v1/sip-trunks` |

### Request Body

| Field | Type | Required | Description |
| ----- | ---- | -------- | ----------- |
| `name` | string | Yes | 1 to 63 lowercase letters, digits and inner hyphens. |
| `enabled` | boolean | No | Default: `true`. |
| `inbound_cidrs` | array | Yes | 1 to 16 distinct networks in CIDR notation. |

The response is the trunk, with status `201 Created`. A name in use, or a 17th trunk, answers `409 Conflict`.

### Sample Request

```json
{
    "name": "ella-ims",
    "inbound_cidrs": ["10.90.3.0/24"]
}
```

## Get a SIP Trunk

Returns one SIP trunk, with the fields of [List SIP Trunks](#list-sip-trunks).

| Method | Path                       |
| ------ | -------------------------- |
| GET    | `/api/v1/sip-trunks/{name}` |

## Update a SIP Trunk

Replaces a SIP trunk's settings, with the body of [Add a SIP Trunk](#add-a-sip-trunk) except `name`.

| Method | Path                       |
| ------ | -------------------------- |
| PUT    | `/api/v1/sip-trunks/{name}` |

## Delete a SIP Trunk

Deletes a SIP trunk. Calls in progress from it continue.

| Method | Path                       |
| ------ | -------------------------- |
| DELETE | `/api/v1/sip-trunks/{name}` |

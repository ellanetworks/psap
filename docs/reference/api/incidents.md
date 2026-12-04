---
description: RESTful API reference for the incidents of Ella PSAP.
---

# Incidents

The emergencies Ella PSAP handles, each with its [calls](calls.md), [texts](texts.md) and [AML reports](aml.md).

## List Incidents

Returns the incidents that match a state, a number or a search, with a summary of their calls and texts.

| Method | Path                |
| ------ | ------------------- |
| GET    | `/api/v1/incidents` |

### Query Parameters

| Parameter | Type | Description |
| --------- | ---- | ----------- |
| `state` | string | `open`, `closed` for the closed incidents that were not merged, or `merged`. Default: all. |
| `number` | string | Only the incidents with a call or a text from or to this number, with or without `+`. |
| `start` | string | Only the incidents that started at or after this RFC 3339 time. |
| `end` | string | Only the incidents that started at or before this RFC 3339 time. Not before `start`. |
| `q` | string | Only the incidents whose ID, number or SIP `Call-ID` matches. Part of an ID or a number matches; digits alone match a number. Up to 200 characters. |
| `order` | string | `asc`, oldest first, or `desc`, newest first. Default: `asc`. |
| `limit` | integer | 1 to 500. Default: 100. |
| `wait` | integer | Seconds, 0 to 30, to wait for an incident when none matches. Default: 0. |

### Response Fields

| Field | Type | Description |
| ----- | ---- | ----------- |
| `items` | array | The incidents. |
| `items[].id` | string | The incident tracking identifier, `urn:emergency:uid:incidentid:<unique string>:<element ID>`. |
| `items[].state` | string | `open`, `closed`, or `merged` into another incident. |
| `items[].merged_into` | string | The ID of the incident this one was merged into. `null` otherwise. |
| `items[].closed_by` | string | Email of the call taker who closed or merged the incident. `null` while it is open. |
| `items[].numbers` | array | The numbers of the callers, of the phones that texted, and the number given when the incident was created, the first contact first. |
| `items[].calls` | integer | Calls of the incident, callbacks included. |
| `items[].texts` | integer | Texts of the incident, in both directions. |
| `items[].ringing` | boolean | A call of the incident rings. |
| `items[].live` | boolean | A call of the incident rings, calls the caller back, or is answered. |
| `items[].last_call` | string | The [state](calls.md#states) of the incident's latest call. `null` when it has none. |
| `items[].created_at` | string | Time the incident opened. |
| `items[].updated_at` | string | Time of the last change to the incident. |
| `items[].last_activity_at` | string | Time of the last change to the incident, its calls or its texts. |
| `items[].closed_at` | string | Time the incident closed. `null` while it is open. |

### Sample Response

```json
{
    "result": {
        "items": [
            {
                "id": "urn:emergency:uid:incidentid:01M8Y7CAN3N9GYZWWWAD7QMJSE:psap.example.org",
                "state": "open",
                "merged_into": null,
                "closed_by": null,
                "numbers": ["+16135550177"],
                "calls": 1,
                "texts": 0,
                "ringing": false,
                "live": false,
                "last_call": "abandoned",
                "created_at": "2026-12-03T15:11:46.520Z",
                "updated_at": "2026-12-03T15:11:46.520Z",
                "last_activity_at": "2026-12-03T15:11:50.611Z",
                "closed_at": null
            }
        ]
    }
}
```

## Create an Incident

Opens an incident with no call or text yet, for a person to call or text, and returns it.

| Method | Path                |
| ------ | ------------------- |
| POST   | `/api/v1/incidents` |

### Request Body

| Field    | Type   | Required | Description |
| -------- | ------ | -------- | ----------- |
| `number` | string | No       | The number of the person, in international format, such as `+16135550100`. |

## Count Incidents

Returns how many incidents are open, and how many of those have a call in progress.

| Method | Path                       |
| ------ | -------------------------- |
| GET    | `/api/v1/incidents/counts` |

### Response Fields

| Field | Type | Description |
| ----- | ---- | ----------- |
| `open` | integer | Open incidents. |
| `active` | integer | Open incidents with a call that rings, calls the caller back, or is answered. |

## Get an Incident

Returns one incident, with a summary of its calls and texts.

| Method | Path                     |
| ------ | ------------------------ |
| GET    | `/api/v1/incidents/{id}` |

## List an Incident's AML Reports

Returns the AML locations that the phones of the incident sent while it was open.

| Method | Path                         |
| ------ | ---------------------------- |
| GET    | `/api/v1/incidents/{id}/aml` |

## List an Incident's Notes

Returns the notes of an incident, oldest first.

| Method | Path                           |
| ------ | ------------------------------ |
| GET    | `/api/v1/incidents/{id}/notes` |

### Response Fields

| Field                | Type    | Description |
| -------------------- | ------- | ----------- |
| `items[].id`         | integer | ID of the note. |
| `items[].author`     | string  | Email of the user who wrote it. |
| `items[].text`       | string  | The note. |
| `items[].created_at` | string  | When it was written, in RFC 3339. |

## Add a Note to an Incident

Adds a note to an open or closed incident, and returns it.

| Method | Path                           |
| ------ | ------------------------------ |
| POST   | `/api/v1/incidents/{id}/notes` |

### Request Body

| Field  | Type   | Required | Description |
| ------ | ------ | -------- | ----------- |
| `text` | string | Yes      | The note, up to 4000 characters. Leading and trailing spaces are removed. |

### Sample Request

```json
{
    "text": "Smoke on the second floor"
}
```

## Close an Incident

Closes an open incident without a call in progress, and returns it.

| Method | Path                           |
| ------ | ------------------------------ |
| POST   | `/api/v1/incidents/{id}/close` |

## Call From an Incident

Calls a number from an open incident, through the SIP trunk of its latest emergency call or else the only enabled SIP trunk, and connects the call to the call taker's browser.

| Method | Path                         |
| ------ | ---------------------------- |
| POST   | `/api/v1/incidents/{id}/call` |

### Request Body

| Field    | Type   | Required | Description |
| -------- | ------ | -------- | ----------- |
| `number` | string | Yes      | The number to call, in international format. |
| `sdp`    | string | Yes      | A WebRTC SDP offer with an audio stream in PCMU, with all its ICE candidates. |

### Response Fields

| Field | Type    | Description |
| ----- | ------- | ----------- |
| `id`  | integer | ID of the call, a call of direction `out`. |
| `sdp` | string  | The WebRTC SDP answer of Ella PSAP, with all its ICE candidates. |

## Reopen an Incident

Opens a closed incident that was not merged, and returns it.

| Method | Path                            |
| ------ | ------------------------------- |
| POST   | `/api/v1/incidents/{id}/reopen` |

## Merge Incidents

Merges two open incidents into the older one, and returns it.

| Method | Path                           |
| ------ | ------------------------------ |
| POST   | `/api/v1/incidents/{id}/merge` |

### Request Body

| Field  | Type    | Required | Description |
| ------ | ------- | -------- | ----------- |
| `with` | string  | Yes      | The ID of the other open incident. |

## Delete Incidents

Deletes every incident without a call in progress, with its calls and texts, and every AML report.

| Method | Path                |
| ------ | ------------------- |
| DELETE | `/api/v1/incidents` |

## Get the Retention

Returns how long Ella PSAP keeps closed incidents and AML reports.

| Method | Path                          |
| ------ | ----------------------------- |
| GET    | `/api/v1/incidents/retention` |

### Response Fields

| Field          | Type    | Description |
| -------------- | ------- | ----------- |
| `max_age_days` | integer | Incidents closed more than this many days ago are deleted, with their calls and texts, and so are older AML reports. An open incident is kept. |

### Sample Response

```json
{
    "result": {
        "max_age_days": 31
    }
}
```

## Update the Retention

Sets how long Ella PSAP keeps closed incidents and AML reports.

| Method | Path                          |
| ------ | ----------------------------- |
| PUT    | `/api/v1/incidents/retention` |

### Request Body

| Field          | Type    | Required | Description |
| -------------- | ------- | -------- | ----------- |
| `max_age_days` | integer | Yes      | From 1 to 3650. |

---
description: RESTful API reference for the emergency calls Ella PSAP receives.
---

# Calls

The emergency calls Ella PSAP receives over [SIP](../sip.md), and the call taker's answer.

## List Calls

Returns the emergency calls, with their callback number, locations and state.

| Method | Path            |
| ------ | --------------- |
| GET    | `/api/v1/calls` |

### Query Parameters

| Parameter | Type | Description |
| --------- | ---- | ----------- |
| `order` | string | `asc`, oldest first, or `desc`, newest first. Default: `asc`. |
| `after` | integer | Only calls with a greater `id`. |
| `limit` | integer | 1 to 500. Default: 100. |
| `wait` | integer | Seconds, 0 to 30, to wait for a call when none matches. Default: 0. |

### Response Fields

| Field | Type | Description |
| ----- | ---- | ----------- |
| `items` | array | The calls. |
| `items[].id` | integer | ID of the call. |
| `items[].direction` | string | `in` for an emergency call, `out` for a callback. |
| `items[].callback_of` | integer | The emergency call that a callback calls back. `null` for an emergency call. |
| `items[].placed_by` | string | Email of the call taker who placed a callback. `null` for an emergency call. |
| `items[].end_code` | integer | The SIP status code that ended an unanswered or failed callback. `null` otherwise. |
| `items[].trunk` | string | The [SIP trunk](sip_trunks.md) the call came through. |
| `items[].service` | string | The Request-URI of the INVITE, such as `urn:service:sos`. |
| `items[].callback` | string | The callback number, or SIP URI, from `P-Asserted-Identity`. Empty when there is none. |
| `items[].state` | string | See [States](#states). |
| `items[].locations` | array | See [Locations](#locations). Empty when the call carries none. |
| `items[].answered_by` | string | Email of the call taker who answered. `null` until a call taker answers. |
| `items[].answered_at` | string | Time a call taker answered. `null` until a call taker answers. |
| `items[].created_at` | string | Time the call arrived. |
| `items[].updated_at` | string | Time of the last change. |
| `items[].ended_at` | string | Time the call ended. `null` while it rings or is answered. |

### States

The state of a call.

| State | Meaning |
| ----- | ------- |
| `ringing` | The call waits for a call taker. |
| `calling` | The callback rings at the caller. |
| `answered` | A call taker answered the call, or the caller answered the callback, and the call is in progress. |
| `abandoned` | A CANCEL or a BYE ended the call while it rang. |
| `unanswered` | The caller did not answer the callback, was busy, declined it, or the call taker hung up first. |
| `failed` | The network refused the callback, or Ella PSAP restarted while it rang. |
| `ended` | The call ended after an answer, or for another reason, such as a restart of Ella PSAP. |

### Locations

One location carried in the call, by value in PIDF-LO or by reference.

| Field | Type | Description |
| ----- | ---- | ----------- |
| `shape` | object | See [Shapes](#shapes). Absent for a civic address or a reference. |
| `civic` | array | The civic address elements, in order, each a `name` (such as `RD` or `HNO`) and a `value`. An element outside the civic address namespaces is named `namespace:name`. |
| `lang` | string | The language of the civic address. |
| `method` | string | How the location was found, such as `Cell` or `GPS`. |
| `provided_by` | string | Who provided the location. |
| `confidence` | number | Percent. Absent means 95 for a shape other than a point, unless `confidence_unknown` is `true`. |
| `confidence_unknown` | boolean | The confidence is `unknown`, or could not be read. |
| `timestamp` | string | Time the location was found. |
| `reference` | string | A location URI from `Geolocation`. Ella PSAP does not fetch it. |
| `loc_src` | string | The `loc-src` of the `Geolocation` entry. |

### Shapes

A geodetic shape, in WGS 84. Lengths are in metres. `orientation` and `start_angle` are in degrees clockwise from north; `opening_angle` is in degrees clockwise from `start_angle`.

| Field | Type | Description |
| ----- | ---- | ----------- |
| `type` | string | `Point`, `Polygon`, `Circle`, `Ellipse`, `ArcBand`, `Sphere`, `Ellipsoid` or `Prism`. |
| `positions` | array | `latitude`, `longitude` and `altitude` in 3D. The centre, the site of an arc band, or the polygon's points. |
| `radius` | number | Circle and sphere. |
| `inner_radius`, `outer_radius`, `start_angle`, `opening_angle` | number | Arc band. |
| `semi_major_axis`, `semi_minor_axis`, `orientation` | number | Ellipse and ellipsoid. |
| `vertical_axis` | number | Ellipsoid. |
| `height` | number | Prism. |

### Sample Response

```json
{
    "result": {
        "items": [
            {
                "id": 3,
                "trunk": "ella-ims",
                "service": "urn:service:sos",
                "callback": "+16135550142",
                "state": "ringing",
                "locations": [
                    {
                        "shape": {
                            "type": "Circle",
                            "positions": [{"latitude": 45.42153, "longitude": -75.69719}],
                            "radius": 120
                        },
                        "method": "Cell",
                        "provided_by": "ims.example.com",
                        "confidence": 90
                    }
                ],
                "answered_by": null,
                "answered_at": null,
                "created_at": "2026-12-01T22:19:45.120Z",
                "updated_at": "2026-12-01T22:19:45.120Z",
                "ended_at": null
            }
        ]
    }
}
```

## Count Calls

Returns how many calls arrived since a given time, and how many are ringing.

| Method | Path                   |
| ------ | ---------------------- |
| GET    | `/api/v1/calls/counts` |

### Query Parameters

| Parameter | Type | Description |
| --------- | ---- | ----------- |
| `since` | string | RFC 3339 time. Default: 24 hours ago. |

### Response Fields

| Field | Type | Description |
| ----- | ---- | ----------- |
| `since` | string | The start of the count. |
| `received` | integer | Calls that arrived since `since`. |
| `ringing` | integer | Calls that ring now. |
| `abandoned` | integer | Calls that arrived since `since` and were abandoned. |

### Sample Response

```json
{
    "result": {
        "since": "2026-11-30T22:30:00Z",
        "received": 5,
        "ringing": 1,
        "abandoned": 1
    }
}
```

## Get the Call Retention

Returns how long Ella PSAP keeps ended calls.

| Method | Path                      |
| ------ | ------------------------- |
| GET    | `/api/v1/calls/retention` |

### Response Fields

| Field          | Type    | Description |
| -------------- | ------- | ----------- |
| `max_age_days` | integer | Calls that ended more than this many days ago are deleted. A ringing or answered call is kept. |

### Sample Response

```json
{
    "result": {
        "max_age_days": 31
    }
}
```

## Update the Call Retention

Sets how long Ella PSAP keeps ended calls.

| Method | Path                      |
| ------ | ------------------------- |
| PUT    | `/api/v1/calls/retention` |

### Request Body

| Field          | Type    | Required | Description |
| -------------- | ------- | -------- | ----------- |
| `max_age_days` | integer | Yes      | From 1 to 3650. |

## Get a Call

Returns one emergency call, with its callback number, locations and state.

| Method | Path                 |
| ------ | -------------------- |
| GET    | `/api/v1/calls/{id}` |

## List a Call's AML Reports

Returns the AML locations that the caller's phone sent during the call.

| Method | Path                     |
| ------ | ------------------------ |
| GET    | `/api/v1/calls/{id}/aml` |

## Answer a Call

Answers a ringing call and connects the caller's audio to the call taker's browser.

| Method | Path                        |
| ------ | --------------------------- |
| POST   | `/api/v1/calls/{id}/answer` |

### Request Body

| Field | Type   | Required | Description |
| ----- | ------ | -------- | ----------- |
| `sdp` | string | Yes      | A WebRTC SDP offer with an audio stream in PCMU, with all its ICE candidates. |

### Response Fields

| Field | Type   | Description |
| ----- | ------ | ----------- |
| `sdp` | string | The WebRTC SDP answer of Ella PSAP, with all its ICE candidates. |

## Call Back

Calls the caller of an ended call back, and connects them to the call taker's browser.

| Method | Path                          |
| ------ | ----------------------------- |
| POST   | `/api/v1/calls/{id}/callback` |

### Request Body

| Field | Type   | Required | Description |
| ----- | ------ | -------- | ----------- |
| `sdp` | string | Yes      | A WebRTC SDP offer with an audio stream in PCMU, with all its ICE candidates. |

### Response Fields

| Field | Type    | Description |
| ----- | ------- | ----------- |
| `id`  | integer | ID of the callback, a call of direction `out`. |
| `sdp` | string  | The WebRTC SDP answer of Ella PSAP, with all its ICE candidates. |

## Hang Up a Call

Ends an answered call for both the caller and the call taker.

| Method | Path                        |
| ------ | --------------------------- |
| POST   | `/api/v1/calls/{id}/hangup` |

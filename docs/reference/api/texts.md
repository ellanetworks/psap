---
description: RESTful API reference for the texts of Ella PSAP.
---

# Texts

Emergency texts received from the SMSCs, and the texts Ella PSAP sends.

## List Texts

Returns texts, oldest first.

| Method | Path            |
| ------ | --------------- |
| GET    | `/api/v1/texts` |

### Query Parameters

| Name | Description |
| ---- | ----------- |
| `msisdn` | Only texts from or to this phone. |
| `direction` | `in` or `out`. |
| `account` | `texts` or `aml`. |
| `after` | Only texts with a greater `id`. |
| `limit` | 1 to 500. Default: `100`. |
| `wait` | Seconds, 0 to 30, to wait for a matching text when there is none yet. On timeout, `items` is empty. Default: `0`. |

### Response Fields

| Field | Type | Description |
| ----- | ---- | ----------- |
| `items` | array | The texts. |
| `items[].id` | integer | ID of the text. |
| `items[].direction` | string | `in`: from the phone. `out`: to the phone. |
| `items[].msisdn` | string | The phone. |
| `items[].number` | string | The emergency number: the destination of a received text, the source of a sent one. |
| `items[].smsc` | string | The SMSC. |
| `items[].account` | string | `texts` or `aml`. |
| `items[].encoding` | string | `gsm7`, `ucs2`, `ascii`, `latin1` or `binary`. |
| `items[].text` | string | The text. Empty for `binary`. |
| `items[].status` | string | Received: `received` or `incomplete`. Sent: `sending`, `sent`, `delivered` or `failed`. |
| `items[].error` | string | Why the text failed, or could not be decoded. |
| `items[].parts` | array | For a sent text, each part: `part`, `message_id`, `status` and `error`. Empty for a received text. |
| `items[].pdus` | array | The `deliver_sm` or `submit_sm` of each part. See [PDU](#pdu). |
| `items[].created_at` | string | Time the text was received or sent. |
| `items[].updated_at` | string | Time of the last change of status. |

### PDU

The fields of one `deliver_sm` or `submit_sm`.

| Field | Type | Description |
| ----- | ---- | ----------- |
| `command` | string | `deliver_sm` or `submit_sm`. |
| `source`, `destination` | object | `ton`, `npi` and `addr`. |
| `esm_class`, `protocol_id`, `priority_flag`, `registered_delivery`, `data_coding` | integer | As in the PDU. |
| `user_data` | string | `short_message`, or `message_payload`, in hexadecimal. |
| `user_message_reference`, `sar_msg_ref_num`, `sar_total_segments`, `sar_segment_seqnum`, `source_port`, `destination_port` | integer | The optional parameter, or `null`. |
| `peer` | string | The SMSC node the `deliver_sm` came from. Empty for a `submit_sm`. |
| `message_id` | string | Empty. The `message_id` of each sent part is in `parts`. |

### Sample Response

```json
{
    "result": {
        "items": [
            {
                "id": 1,
                "direction": "in",
                "msisdn": "15551230001",
                "number": "911",
                "smsc": "ella-smsc",
                "account": "texts",
                "encoding": "gsm7",
                "text": "Help, someone broke into my house.",
                "status": "received",
                "error": "",
                "parts": [],
                "pdus": [
                    {
                        "command": "deliver_sm",
                        "source": {"ton": 1, "npi": 1, "addr": "15551230001"},
                        "destination": {"ton": 0, "npi": 1, "addr": "911"},
                        "esm_class": 0,
                        "protocol_id": 0,
                        "priority_flag": 3,
                        "registered_delivery": 0,
                        "data_coding": 0,
                        "user_data": "48656c702c...",
                        "user_message_reference": 12,
                        "sar_msg_ref_num": null,
                        "sar_total_segments": null,
                        "sar_segment_seqnum": null,
                        "source_port": null,
                        "destination_port": null,
                        "peer": "10.90.3.5:2775",
                        "message_id": ""
                    }
                ],
                "created_at": "2026-12-01T12:00:00.000Z",
                "updated_at": "2026-12-01T12:00:00.000Z"
            }
        ]
    }
}
```

## Get a Text

Returns one text, as in [List Texts](#list-texts).

| Method | Path                 |
| ------ | -------------------- |
| GET    | `/api/v1/texts/{id}` |

## Send a Text

Sends a text to a phone, and returns it once the SMSC has answered each part.

| Method | Path            |
| ------ | --------------- |
| POST   | `/api/v1/texts` |

### Request Body

| Field | Type | Required | Description |
| ----- | ---- | -------- | ----------- |
| `to` | string | Yes | The phone: 1 to 20 digits. |
| `text` | string | Yes | 1 to 10000 characters. |
| `from` | string | No | 1 to 20 digits. Default: the `number` of the latest text from `to`. Required when there is none. |
| `smsc` | string | No | Default: the SMSC of the latest text from `to`, else the only enabled SMSC. |

The response is the text, with status `201 Created`: `sent` when the SMSC accepted every part, else `failed`.

## Delete Every Text

Deletes every text.

| Method | Path            |
| ------ | --------------- |
| DELETE | `/api/v1/texts` |

## List Conversations

Returns one conversation per phone, the latest first, without AML.

| Method | Path                          |
| ------ | ----------------------------- |
| GET    | `/api/v1/texts/conversations` |

### Response Fields

| Field | Type | Description |
| ----- | ---- | ----------- |
| `items` | array | The conversations. |
| `items[].msisdn` | string | The phone. |
| `items[].number` | string | The number of the latest text from the phone. |
| `items[].smsc` | string | The SMSC of the latest text. |
| `items[].texts` | integer | Texts in the conversation. |
| `items[].last` | object | The latest text: `id`, `direction`, `text`, `status` and `created_at`. |

### Sample Response

```json
{
    "result": {
        "items": [
            {
                "msisdn": "15551230001",
                "number": "911",
                "smsc": "ella-smsc",
                "texts": 2,
                "last": {
                    "id": 2,
                    "direction": "out",
                    "text": "This is 911. Where are you?",
                    "status": "delivered",
                    "created_at": "2026-12-01T12:01:00.000Z"
                }
            }
        ]
    }
}
```

## Count Texts

Returns how many texts were received and sent.

| Method | Path                   |
| ------ | ---------------------- |
| GET    | `/api/v1/texts/counts` |

### Query Parameters

| Name | Description |
| ---- | ----------- |
| `since` | RFC 3339 time. Default: 24 hours ago. |

### Response Fields

| Field | Type | Description |
| ----- | ---- | ----------- |
| `since` | string | Start of the count. |
| `received` | integer | Texts from phones, without AML. |
| `sent` | integer | Texts to phones. |

### Sample Response

```json
{
    "result": {
        "since": "2026-11-30T12:00:00Z",
        "received": 4,
        "sent": 2
    }
}
```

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
        "max_age_days": 31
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

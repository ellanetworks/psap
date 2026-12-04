# Call Takers

The users who handle incidents, and whether emergencies ring for them.

## List Call Takers

Returns each user who can handle incidents, whether they are online and available, and the call they are on.

| Method | Path |
| --- | --- |
| GET | `/api/v1/call-takers` |

### Response Fields

| Field | Type | Description |
| --- | --- | --- |
| `items` | array | The call takers, by email. |
| `items[].email` | string | Email address. |
| `items[].role_id` | int | `1` or `2`. See [roles](<https://docs.ellanetworks.com/psap/reference/api/index.md#roles>). |
| `items[].online` | boolean | The user has read the [queue](<https://docs.ellanetworks.com/psap/reference/api/queue/index.md#get-the-queue>) in the last 45 seconds. |
| `items[].available` | boolean | Emergencies ring for the user. |
| `items[].call` | object | The call the user is on: `id`, `incident_id` and `number`. `null` when none. |

### Sample Response

```
{
    "result": {
        "items": [
            {
                "email": "taker@example.com",
                "role_id": 2,
                "online": true,
                "available": true,
                "call": null
            }
        ]
    }
}
```

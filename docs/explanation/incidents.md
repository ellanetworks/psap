---
description: How Ella PSAP groups calls, callbacks, texts and locations into incidents.
---

# Incidents

How Ella PSAP groups calls, callbacks, texts and locations into incidents.

## What an incident holds

An incident is one emergency, and the call taker works from its page.

| | Held by the incident |
| --- | --- |
| Calls | The emergency calls, each with its locations. |
| Callbacks | The calls the call takers placed to the caller. |
| Texts | The texts from the phone, and the replies. |
| Handset location | The AML reports of the phones of the incident, sent while it is open. |
| Notes | What the call takers learned, each with its author and time. |

## Notes

Notes record what a call or text does not, such as what the caller said and what the call taker did. NENA asks that a record, once written, be kept, and that every change be logged. A note therefore cannot be changed or deleted; a correction is a new note. Notes can be added after close, because information often arrives then, such as the outcome of a callback.

## Where a call or text goes

Each call or text joins one incident, following NENA i3.

| | Joins |
| --- | --- |
| Emergency call | A new incident, or the incident whose ID the network sends with the call, reopened if it was closed. |
| Text from a phone | The open incident with texts from that phone, else a new incident. |
| Callback, call or text from a call taker | The incident the call taker places it from. |
| Incident created by a call taker | A new incident, with the number of the person to call or text. |

## Merging and closing

The call taker decides when two incidents are one emergency, and when an emergency is over.

| | Effect |
| --- | --- |
| Merge | Two incidents become one, under the ID of the older one, as NENA i3 asks. The calls, texts and notes of the newer one move to the older one. The newer one points to it, and is deleted with it. |
| Close | The incident stops taking calls and texts. The next contact from the caller opens a new incident. |
| Reopen | A closed incident that was not merged takes calls and texts again. |

A call taker can merge an open incident with any other open incident. The incidents of the same caller come first in the list.

## Incident ID

Each incident has one ID, which other agencies can use too.

| | ID |
| --- | --- |
| Form | `urn:emergency:uid:incidentid:<unique>:<element ID>`, where the element ID is [`element_id`](../reference/config_file.md). |
| Shown | The last 8 characters of the unique part. The copy button copies the whole ID. |

## Retention

Ella PSAP deletes closed incidents after the retention, with their calls and texts, and keeps open incidents.

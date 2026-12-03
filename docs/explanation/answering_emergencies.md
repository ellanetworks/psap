---
description: How Ella PSAP makes sure an incoming emergency reaches a call taker.
---

# Answering Emergencies

How Ella PSAP makes sure an incoming emergency reaches a call taker.

## What waits for an answer

Calls and texts wait in one list, oldest first, because NENA-STA-020.2 counts texts in the same 15-second answer target as calls.

| | Waits until |
| --- | --- |
| Emergency call | A call taker answers it, or the caller hangs up. |
| Emergency text | A call taker replies, or answers a call of the same incident. |
| Abandoned call | A call taker calls or texts the caller back, or closes the incident. It never rings: NENA-STA-020.2 asks for at least one attempt to reach the caller. |

## How a call taker is alerted

Every available call taker who has Ella PSAP open is alerted at once, and the first to answer takes the emergency.

| | Alert |
| --- | --- |
| Banner | On every page, with **Answer** or **Open** for the oldest emergency. |
| Bell | In the top bar, with the count and the list of waiting and abandoned emergencies. |
| Tab | The count before the page title. |
| Sound | A ring for a call, a chime for a text, faster once an emergency waits too long, and a soft beep for a call taker already on a call. |
| Desktop alert | One per emergency while Ella PSAP is not in front. |

## Availability

A call taker is available or not available, the two states NENA i3 requires of every call-handling element.

| | Effect |
| --- | --- |
| Available | Emergencies ring. |
| Not available | Emergencies show, but do not ring. Admins see it on the Call Takers page. |

The ring has no mute, because a muted ring is how an emergency gets missed. Becoming not available is the way to stop it, and it stays visible to everyone.

## Staffing

A call taker is online while Ella PSAP is open in their browser, and for 45 seconds after.

When no call taker is online and available, nobody hears an emergency: NENA i3 calls this state Unstaffed. Every user sees a warning until a call taker becomes available, and the last available call taker is asked before becoming not available. Admins see who is online, available and on a call on the **Call Takers** page, and can change anyone's availability.

## Waiting too long

An emergency that waits longer than a set time is marked as waiting too long, and the ring becomes more urgent. NENA 57-750 asks for a visual and an audible warning after a time each PSAP sets. The default, 15 seconds, is the NENA-STA-020.2 answer target. Admins change it on the **Call Takers** page.

## Browser limits

Browsers restrict sound and alerts from web pages.

| | Limit |
| --- | --- |
| Sound | Starts only after a click or key press on the page. Until then, a banner says that sound is off. |
| Desktop alerts | Need the browser's permission, which a call taker turns on from **Profile**. |
| Background tabs | Keep receiving emergencies, because Ella PSAP waits on the server for changes instead of using timers, which browsers slow down. |

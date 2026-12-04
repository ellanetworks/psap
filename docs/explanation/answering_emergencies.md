---
description: Why Ella PSAP queues and announces emergencies the way it does.
---

# Answering Emergencies

Why Ella PSAP queues and announces emergencies the way it does.

## Ring everyone

Every available call taker hears every waiting emergency, and the first to answer takes it. NENA leaves call distribution to each PSAP. Offering a call to one call taker at a time is a common alternative, but a call offered to someone away from their desk waits for nothing, and the 15-second target leaves no room for that.

## Availability instead of a mute

The ring cannot be muted, because a muted ring is how an emergency gets missed. A call taker who cannot answer becomes not available instead. Unlike a mute, that state is shared: admins see who is available, and when nobody online is. The last available call taker is asked before becoming not available.

## Abandoned and cut-off calls stay listed

NENA-STA-020.2 requires an attempt to reach every caller who hung up before an answer, or whose call was cut off. An abandoned or cut-off call therefore stays listed until someone calls or texts that caller back, a later call from them is answered, or the incident is closed. It does not ring, because the caller is no longer waiting on the line.

Only the call taker can tell a call that was cut off from one that was over, so the call taker marks it.

## Why a browser can miss an emergency

A web page is not a phone, and browsers limit what it can do in the background. Ella PSAP works around each limit, and says so when it cannot.

| Limit | Consequence |
| --- | --- |
| Sound plays only after a click or key press on the page. | Until then, emergencies do not ring, and the call taker is told. |
| Desktop alerts need the browser's permission. | Without it, a call taker away from the page sees nothing until they come back. |
| Background tabs slow their timers. | Ella PSAP waits on the server for changes rather than polling on a timer, so a background tab still learns of an emergency at once. |
| A session can end. | Emergencies then stop reaching the call taker, who gets a desktop alert. |

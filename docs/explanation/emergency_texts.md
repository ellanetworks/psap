---
description: How an emergency text reaches Ella PSAP, and how Ella PSAP answers it.
---

# Emergency Texts

How an emergency text reaches Ella PSAP, and how Ella PSAP answers it.

## Path of a text

The steps from the phone to the call taker and back.

1. A phone texts an emergency number, such as 911.
2. The SMSC recognises the number as one of its emergency services.
3. The SMSC sends the text to the ESME of that service: Ella PSAP, as the text control centre of the PSAP.
4. Ella PSAP stores the text and acknowledges it.
5. A call taker reads it in its [incident](incidents.md) and replies.
6. The reply goes back through the SMSC, from the number the phone texted.

A text to a caller who has not texted goes through the SMSC that the phone's AML came through, else the SMSC of the SIP trunk of the caller's call.

## What a text brings

An SMSC brings Ella PSAP two kinds of message.

| | Texts | AML (Location) |
| --- | --- | --- |
| Sent by | The person, on purpose. | The phone, on its own, during an emergency call or text. |
| Carries | Words. | The phone's location. |
| Account | The texts account, the ESME of the emergency text service. | The AML account, the ESME of the AML service. |
| Answered | Yes, by a call taker. | Never. |
| Shown | In the incident of the phone. | In the incident of the phone. |

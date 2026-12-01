---
description: What a PSAP is, and what Ella PSAP is and is not.
---

# What Ella PSAP Is

TS 23.167 clause 3.1 defines a Public Safety Answering Point (PSAP) as "a physical location, where emergency calls from the public are received". In a real network, the emergency call of a phone crosses the radio, the core and the IMS before it reaches a PSAP, where a call taker answers it.

Ella PSAP plays the PSAP's role at the far end of the Ella stack: Ella MOCN, Ella Core, Ella IMS and Ella SMSC. It lets you test and demonstrate their emergency services end to end, without a real PSAP: you see what reaches the PSAP, and whether it conforms to the standards.

## What Ella PSAP is not

Ella PSAP is not a PSAP for live emergency service. It has no call-taker workflow, no redundancy, and no authentication. Never route real emergency calls or texts to it.

Ella PSAP keeps test data only. Its records can hold the location of a phone, which is personal data when the phone is carried by a person. Keep the retention short.

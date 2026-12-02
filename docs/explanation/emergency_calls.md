---
description: How an emergency call reaches a call taker in Ella PSAP, and why it uses the codecs it does.
---

# Emergency Calls

How an emergency call reaches a call taker in Ella PSAP, and why it uses the codecs it does.

## Path of a call

The steps from the phone to the call taker.

1. A phone dials an emergency number, such as 911.
2. The IMS routes the call to a [SIP trunk](../reference/api/sip_trunks.md) of Ella PSAP, with the caller's number and location.
3. Ella PSAP rings the call and shows it on the **Calls** page of every call taker.
4. The first call taker who clicks **Answer** gets the call. The browser asks for the microphone once.
5. Ella PSAP answers the caller over SIP, and connects the two audio streams: RTP to the caller, WebRTC to the browser.
6. The call taker or the caller hangs up, and the call becomes `ended`.

## Two audio legs

Ella PSAP sits in the middle of the audio, and converts it in both directions.

| | Caller leg | Call taker leg |
| --- | --- | --- |
| Peer | The phone, or a media gateway in the IMS | The call taker's browser |
| Protocol | RTP, negotiated with SDP in SIP | WebRTC: ICE, DTLS-SRTP |
| Codec | AMR (AMR-NB), else G.711 | G.711 µ-law (PCMU) |

Every browser supports PCMU, and AMR and PCMU share the same 8 kHz audio, so Ella PSAP converts between them without resampling. The browser keeps the audio when the call taker moves to another page; a reload drops it, and **Reconnect** brings it back without the caller noticing.

## Codecs

3GPP requires AMR, AMR-WB and EVS in every VoLTE and VoNR phone, and not G.711, so Ella PSAP answers phones in AMR. G.711 serves media gateways and SIP trunks that do not offer AMR.

Ella PSAP does not support AMR-WB or EVS, which sound better, because patents on them are still in force. Calls in AMR sound like a classic mobile call.

## Answering

Every call taker sees every ringing call, and the first to answer gets it. The others see who answered. Ella PSAP keeps ringing the caller until a call taker answers, for up to 24 hours.

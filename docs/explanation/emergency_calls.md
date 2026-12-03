---
description: How Ella PSAP carries emergency call audio.
---

# Emergency Calls

How Ella PSAP carries emergency call audio.

## Two audio legs

Ella PSAP sits between the caller and the call taker, and converts the audio.

| | Caller leg | Call taker leg |
| --- | --- | --- |
| Peer | The phone, or a media gateway | The call taker's browser |
| Protocol | RTP | WebRTC |

A reload drops the browser's audio, and **Reconnect** brings it back.

## Codecs

The codecs Ella PSAP supports on each leg.

| Codec | Caller leg | Call taker leg |
| --- | --- | --- |
| AMR-NB | Yes | No |
| G.711 µ-law (PCMU) | Yes | Yes |
| G.711 A-law (PCMA) | Yes | No |
| AMR-WB | No | No |
| EVS | No | No |

## Callbacks

A call taker can call the caller back once a call is over.

| | Callback |
| --- | --- |
| Placed from | The call's [incident](incidents.md), while it is open |
| Goes through | The SIP trunk the call came through, to the trunk's callback address |
| Shows the caller | The trunk's callback number |
| Marked as | A PSAP callback |
| Audio | The same two legs and codecs as an emergency call |

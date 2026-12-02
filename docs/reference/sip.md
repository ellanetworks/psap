---
description: Reference of the SIP that Ella PSAP exchanges with the IMS.
---

# SIP

Ella PSAP receives and answers emergency calls as a SIP user agent server, from the [SIP trunks](api/sip_trunks.md).

## Trunks

Ella PSAP accepts a request only from an address in the `inbound_cidrs` of an enabled SIP trunk. It answers any other request with `403 Forbidden`, and drops an ACK. It trusts `P-Asserted-Identity` only from a trunk.

## INVITE

What Ella PSAP does with an INVITE from a trunk.

| Case | Behaviour |
| ---- | --------- |
| On arrival | Sends `100 Trying`, then `180 Ringing`. |
| While ringing | Sends `180 Ringing` again every 3 seconds. |
| `Require: 100rel` | Sends each `180 Ringing` reliably, and answers the PRACK with `200 OK`. When the INVITE has no SDP offer, the first `180 Ringing` carries one (see [Media](#media)). |
| Service `urn:service:test.*`, or `urn:service:sos.test` and its sub-services | Answers `404 Not Found`. The call is not recorded. |
| A call taker answers | Sends `200 OK` with the SDP answer, or with an SDP offer when no offer was exchanged yet. The call becomes `answered`. |
| CANCEL, or BYE before an answer | Answers `200 OK`, and `487 Request Terminated` to the INVITE. The call becomes `abandoned`. |
| UPDATE without SDP | Answers `200 OK`. A location in the UPDATE is added to the call's locations. |
| UPDATE with an SDP offer while ringing | Answers `500 Server Internal Error` with `Retry-After`. |
| PRACK missing for 32 seconds | Answers `500 Server Internal Error` to the INVITE. The call becomes `ended`. |
| Unanswered for 24 hours | Answers `480 Temporarily Unavailable`. The call becomes `ended`. |
| Shutdown of Ella PSAP | Answers `503 Service Unavailable`. The call becomes `ended`. |
| The call cannot be recorded | Answers `500 Server Internal Error`. |
| A body Ella PSAP does not understand | Ignores the body and handles the call. |

Ella PSAP answers INFO, MESSAGE and other methods with `405 Method Not Allowed`.

## Answered calls

What Ella PSAP does once a call taker has answered.

| Case | Behaviour |
| ---- | --------- |
| BYE from the caller | Answers `200 OK`. The call becomes `ended`. |
| The call taker hangs up | Sends BYE. The call becomes `ended`. |
| re-INVITE or UPDATE with an SDP offer | Answers `200 OK` with an SDP answer (see [Media](#media)), or `488 Not Acceptable Here` when the offer has no audio stream Ella PSAP supports. |
| re-INVITE or UPDATE that refreshes the session | Answers `200 OK` with the last SDP. |

Ella PSAP sends a request inside a call to the top `Route`, or else to the `Contact` of the caller, over the transport that the URI resolves to.

### Contact

The `Contact` of the responses is the address and port the INVITE arrived on.

| INVITE | `Contact` |
| ------ | --------- |
| Over UDP | `sip:` URI. |
| Over TCP | `sip:` URI with `transport=tcp`. |
| Over TLS | `sips:` URI. |
| `sips:` Request-URI, or a `sips:` top `Record-Route`, over UDP or TCP | `sips:` URI on the TLS port, when `sip.tls` is set. |

## Caller

Where the callback number of a call comes from.

| Source | Callback |
| ------ | -------- |
| A `tel` URI in `P-Asserted-Identity` | The number. |
| A SIP URI with `user=phone` in `P-Asserted-Identity` | The user part. |
| Another SIP URI in `P-Asserted-Identity` | The URI. |
| No `P-Asserted-Identity` | Empty. |

## Location

Where the locations of a call come from.

| Source | Behaviour |
| ------ | --------- |
| `Geolocation` with a `cid` URI | Reads the PIDF-LO body part with that `Content-ID`, at any depth of `multipart/mixed` or `multipart/alternative`. A URI listed twice is read once. |
| `Geolocation` with another URI | Keeps the URI as a reference. It is not fetched. |
| An `application/pidf+xml` body part that no `Geolocation` names, at any depth | Reads it. |
| `loc-src` holding an IP address | Removes it. |

Ella PSAP reads the shapes `Point`, `Polygon`, `Circle`, `Ellipse`, `ArcBand`, `Sphere`, `Ellipsoid` and `Prism`, in 2D (`urn:ogc:def:crs:EPSG::4326`) and 3D (`urn:ogc:def:crs:EPSG::4979`). It reads every civic address, each with its language. It logs an element it cannot read and skips it.

## Media

Ella PSAP exchanges audio with the caller over RTP, and with the call taker's browser over WebRTC.

| Codec | Payload format |
| ----- | -------------- |
| AMR (AMR-NB), the first choice | RTP payload format of RFC 4867, octet-aligned or bandwidth-efficient, with `crc` and `robust-sorting` as offered. All eight modes, at 12.2 kbit/s unless `mode-set` or the caller's mode request asks for less. |
| PCMU | G.711 µ-law. |
| PCMA | G.711 A-law. |

An SDP answer from Ella PSAP:

- accepts the first RTP audio stream with a supported codec, and refuses every other stream with port 0, such as video or real-time text;
- takes the first AMR payload type it can decode, without `interleaving` or more than one channel, or else the first PCMU or PCMA payload type;
- keeps `octet-align`, `mode-set`, `mode-change-period`, `crc` and `robust-sorting` from the offer, and adds `mode-change-capability=2` and `max-red=0`;
- accepts `telephone-event` at 8000 Hz, and ignores the events;
- sends 20 ms packets.

An SDP offer from Ella PSAP lists AMR octet-aligned (96), AMR bandwidth-efficient (97), PCMU (0), PCMA (8) and `telephone-event` (101).

Ella PSAP takes the RTP ports from `media.rtp` in the [configuration file](config_file.md), and receives RTP only from the address in the caller's SDP. It sends the call taker's audio to the port that the caller's RTP comes from. It does not support SRTP, AMR-WB or EVS.

A call that offers no supported codec still rings and is recorded, but cannot be answered.

## OPTIONS

Ella PSAP answers OPTIONS from a trunk with `200 OK`, and from any other address with `403 Forbidden`.

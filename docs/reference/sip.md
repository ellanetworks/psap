---
description: Reference of the SIP that Ella PSAP exchanges with the IMS.
---

# SIP

Ella PSAP receives emergency calls as a SIP user agent server, from the [SIP trunks](api/sip_trunks.md).

## Trunks

Ella PSAP accepts a request only from an address in the `inbound_cidrs` of an enabled SIP trunk. It answers any other request with `403 Forbidden`, and trusts `P-Asserted-Identity` only from a trunk.

## INVITE

What Ella PSAP does with an INVITE from a trunk.

| Step | Behaviour |
| ---- | --------- |
| On arrival | Sends `100 Trying`, then `180 Ringing`. |
| While ringing | Sends `180 Ringing` again every 30 seconds. |
| `Require: 100rel` | Sends each `180 Ringing` reliably, and answers the PRACK with `200 OK`. |
| CANCEL | Answers `200 OK` to the CANCEL and `487 Request Terminated` to the INVITE. The call becomes `abandoned`. |
| UPDATE while ringing | Answers `200 OK`. A location in the UPDATE replaces the call's locations. |
| Restart of Ella PSAP | The calls that ring become `ended`. |

Ella PSAP does not answer calls.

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
| `Geolocation` with a `cid` URI | Reads the PIDF-LO body part with that `Content-ID`, in `multipart/mixed` or `multipart/alternative`, nested or not. |
| `Geolocation` with another URI | Keeps the URI as a reference. It is not fetched. |
| An `application/pidf+xml` body part that no `Geolocation` names | Reads it. |

Ella PSAP reads the shapes `Point`, `Polygon`, `Circle`, `Ellipse`, `ArcBand`, `Sphere`, `Ellipsoid` and `Prism`, and civic addresses. It logs an element it cannot read and skips it.

## OPTIONS

Ella PSAP answers OPTIONS from a trunk with `200 OK`, and from any other address with `403 Forbidden`.

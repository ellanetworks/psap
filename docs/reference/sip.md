---
description: Reference of the SIP that Ella PSAP exchanges with the IMS.
---

# SIP

Ella PSAP receives emergency calls as a SIP user agent server, from the [SIP trunks](api/sip_trunks.md).

## Trunks

Ella PSAP accepts a request only from an address in the `inbound_cidrs` of an enabled SIP trunk. It answers any other request with `403 Forbidden`, and drops an ACK. It trusts `P-Asserted-Identity` only from a trunk.

## INVITE

What Ella PSAP does with an INVITE from a trunk.

| Case | Behaviour |
| ---- | --------- |
| On arrival | Sends `100 Trying`, then `180 Ringing`. |
| While ringing | Sends `180 Ringing` again every 3 seconds. |
| `Require: 100rel` | Sends each `180 Ringing` reliably, and answers the PRACK with `200 OK`. When the INVITE has no SDP offer, the first `180 Ringing` carries one with a disabled audio stream (port 0). |
| Service `urn:service:test.*`, or `urn:service:sos.test` and its sub-services | Answers `404 Not Found`. The call is not recorded. |
| CANCEL, or BYE before an answer | Answers `200 OK`, and `487 Request Terminated` to the INVITE. The call becomes `abandoned`. |
| UPDATE without SDP while ringing | Answers `200 OK`. A location in the UPDATE is added to the call's locations. |
| UPDATE with an SDP offer while ringing | Answers `500 Server Internal Error` with `Retry-After`. |
| PRACK missing for 32 seconds | Answers `500 Server Internal Error` to the INVITE. The call becomes `ended`. |
| Unanswered for 24 hours | Answers `480 Temporarily Unavailable`. The call becomes `ended`. |
| Shutdown of Ella PSAP | Answers `503 Service Unavailable`. The call becomes `ended`. |
| The call cannot be recorded | Answers `500 Server Internal Error`. |
| A body Ella PSAP does not understand | Ignores the body and handles the call. |

Ella PSAP does not answer calls. It answers INFO, MESSAGE and other methods with `405 Method Not Allowed`.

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

## OPTIONS

Ella PSAP answers OPTIONS from a trunk with `200 OK`, and from any other address with `403 Forbidden`.

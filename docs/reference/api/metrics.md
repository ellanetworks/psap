---
description: RESTful API reference for the Prometheus metrics of Ella PSAP.
---

# Metrics

## Get Metrics

This path returns the metrics of Ella PSAP in a [Prometheus exposition format](https://prometheus.io/docs/instrumenting/exposition_formats/) negotiated from the request's `Accept` header: the protobuf format (`application/vnd.google.protobuf`, with encoding `delimited`, `text` or `compact-text`), or else the text format 0.0.4 (`text/plain`). The body is compressed with gzip when `Accept-Encoding` asks for it. See [Observability](../observability.md) for the list.

| Method | Path              |
| ------ | ----------------- |
| GET    | `/api/v1/metrics` |

It answers `503 Service Unavailable` when 32 requests are already in flight, or when collecting the metrics takes more than 8 seconds.

### Sample Response

```
# HELP ellapsap_build_info A metric with a constant '1' value labeled by version, revision, branch, goversion from which ellapsap was built, and the goos and goarch for the build.
# TYPE ellapsap_build_info gauge
ellapsap_build_info{branch="",goarch="amd64",goos="linux",goversion="go1.27.4",revision="",tags="unknown",version="v0.0.1"} 1
```

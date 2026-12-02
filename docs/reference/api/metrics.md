---
description: RESTful API reference for the Prometheus metrics of Ella PSAP.
---

# Metrics

Prometheus metrics of Ella PSAP, for monitoring.

## Get Metrics

Returns the [metrics](../observability.md#metrics) of Ella PSAP for Prometheus.

| Method | Path              |
| ------ | ----------------- |
| GET    | `/api/v1/metrics` |

### Sample Response

```
# HELP ellapsap_build_info A metric with a constant '1' value labeled by version, revision, branch, goversion from which ellapsap was built, and the goos and goarch for the build.
# TYPE ellapsap_build_info gauge
ellapsap_build_info{branch="",goarch="amd64",goos="linux",goversion="go1.27.4",revision="",tags="unknown",version="v0.0.1"} 1
```

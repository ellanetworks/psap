---
description: Reference of the logs, metrics and traces of Ella PSAP.
---

# Observability

## Logs

Ella PSAP writes JSON logs to standard output, one object per line. Each object has `ts`, `level` and `msg`. Logs written while a trace is active also have `trace_id`, `span_id` and `trace_flags`.

## Metrics

Ella PSAP exposes Prometheus metrics at [`GET /api/v1/metrics`](api/metrics.md).

| Metric | Type | Labels | Description |
| ------ | ---- | ------ | ----------- |
| `ellapsap_build_info` | gauge | `version`, `revision`, `branch`, `goversion`, `goos`, `goarch`, `tags` | Always 1. |
| `ellapsap_api_request_duration_seconds` | histogram | `method`, `route`, `code` | Duration of API requests. Profiles under `/api/v1/pprof/` are left out. |
| `ellapsap_database_query_duration_seconds` | histogram | `pool` (`read`, `write`) | Duration of database calls. |
| `ellapsap_database_query_errors_total` | counter | `pool` (`read`, `write`) | Database calls that failed. |
| `ellapsap_database_storage_bytes` | gauge | `file` (`main`, `wal`) | Size of the database on disk. |

Go runtime (`go_*`) and process (`process_*`) metrics are also exposed.

## Traces

With `telemetry.enabled`, Ella PSAP exports OpenTelemetry traces over OTLP/gRPC to `telemetry.otlp_endpoint`. The service name is `ella-psap`. Each API request is a span, except `/api/v1/livez`, `/api/v1/readyz`, `/api/v1/metrics` and `/api/v1/pprof/`. Database calls are child spans of the request that made them. Incoming `traceparent` headers are honoured.

## Profiles

Ella PSAP serves Go runtime profiles under [`/api/v1/pprof/`](api/pprof.md).

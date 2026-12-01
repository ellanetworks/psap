---
description: Reference of the logs, metrics and traces of Ella PSAP.
---

# Observability

## Logs

JSON, one object per line, on standard output.

| Field | Present |
| ----- | ------- |
| `ts`, `level`, `msg` | Always. |
| `trace_id`, `span_id`, `trace_flags` | While a trace is active. |

## Metrics

Served at [`GET /api/v1/metrics`](api/metrics.md), with the Go runtime (`go_*`) and process (`process_*`) metrics.

| Metric | Type | Labels | Description |
| ------ | ---- | ------ | ----------- |
| `ellapsap_build_info` | gauge | `version`, `revision`, `branch`, `goversion`, `goos`, `goarch`, `tags` | Always 1. |
| `ellapsap_api_request_duration_seconds` | histogram | `method`, `route`, `code` | Duration of API requests. Profiles under `/api/v1/pprof/` are left out. |
| `ellapsap_database_query_duration_seconds` | histogram | `pool` (`read`, `write`) | Duration of database calls. |
| `ellapsap_database_query_errors_total` | counter | `pool` (`read`, `write`) | Database calls that failed. |
| `ellapsap_database_storage_bytes` | gauge | `file` (`main`, `wal`) | Size of the database on disk. |
| `ellapsap_texts_total` | counter | `smsc`, `account` (`texts`, `aml`), `direction` (`in`, `out`) | Texts received and sent. A concatenated text counts once. |
| `ellapsap_smpp_sessions` | gauge | `smsc`, `account` (`texts`, `aml`), `status` (`connecting`, `bound`, `disconnected`) | SMPP sessions to the SMSCs. |

## Traces

OpenTelemetry traces, exported over OTLP/gRPC when `telemetry.enabled` is set.

| Item | Value |
| ---- | ----- |
| Endpoint | `telemetry.otlp_endpoint` |
| Service name | `ella-psap` |
| Spans | One per API request, except `/api/v1/livez`, `/api/v1/readyz`, `/api/v1/metrics` and `/api/v1/pprof/`. Database calls are its children. |
| Propagation | W3C `traceparent` on incoming requests. |

## Profiles

Go runtime profiles under [`/api/v1/pprof/`](api/pprof.md).

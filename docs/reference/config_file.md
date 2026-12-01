---
description: Reference of the configuration file of Ella PSAP.
---

# Configuration File

A YAML file, passed with `--config`. Unknown keys are rejected. Changes take effect on restart. The SMSCs and the text retention are in the database, and set with the UI or the API.

## Parameters

Every key of the configuration file.

- `logging` (object, optional): The logging configuration.
    - `level` (string, optional): The log level: `debug`, `info`, `warn`, or `error`. Default `info`.
- `db` (object): The database configuration.
    - `path` (string): The path to the SQLite database file.
- `api` (object, optional): The HTTP API and UI.
    - `address` (string, optional): The IP address to listen on. Default `0.0.0.0`.
    - `port` (int, optional): The TCP port to listen on. Default `5040`.
    - `tls` (object, optional): Serve over HTTPS, TLS 1.2 or later. Default: plain HTTP.
        - `cert` (string): The path to the PEM certificate chain, the server's certificate first.
        - `key` (string): The path to the PEM private key.
- `telemetry` (object, optional): The [traces](observability.md#traces).
    - `enabled` (boolean, optional): Export traces. Default `false`.
    - `otlp_endpoint` (string): The `host:port` of an OTLP/gRPC collector, over plain gRPC. Required when `enabled` is `true`.

## Example

A configuration file with every key set.

```yaml
logging:
  level: info
db:
  path: /var/lib/psap/psap.db
api:
  address: 0.0.0.0
  port: 5040
  tls:
    cert: /etc/psap/api.pem
    key: /etc/psap/api.key
telemetry:
  enabled: true
  otlp_endpoint: localhost:4317
```

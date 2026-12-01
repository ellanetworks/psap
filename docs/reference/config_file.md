---
description: Reference of the configuration file of Ella PSAP.
---

# Configuration File

A YAML file, passed with `--config`. Unknown keys are rejected. Changes take effect on restart. The SMSCs, the SIP trunks and the text and call retention are in the database, and set with the UI or the API.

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
- `sip` (object, optional): Receive emergency calls over [SIP](sip.md). Default: no SIP.
    - `name` (string): A network interface. Ella PSAP listens on its addresses, read at startup. Set `name` or `addresses`, not both.
    - `addresses` (list of strings): The IP addresses to listen on, each over UDP and TCP. One or more, no wildcard. The first is the address in `Contact`.
    - `port` (int, optional): The UDP and TCP port. Default `5060`.
    - `tls` (object, optional): Also listen over TLS. Default: no TLS.
        - `port` (int, optional): The TLS port. Default `5061`. Differs from `port`.
        - `cert` (string): The path to the PEM certificate chain.
        - `key` (string): The path to the PEM private key.
        - `ca` (string, optional): The path to PEM certificates that sign the clients' certificates. When set, every client presents a certificate.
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
sip:
  addresses:
    - 10.90.3.10
  port: 5060
  tls:
    port: 5061
    cert: /etc/psap/sip.pem
    key: /etc/psap/sip.key
    ca: /etc/psap/ims-ca.pem
telemetry:
  enabled: true
  otlp_endpoint: localhost:4317
```

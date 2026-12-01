---
description: Reference of the ports Ella PSAP listens on.
---

# Connectivity

| Port | Protocol | Purpose | Set by |
| ---- | -------- | ------- | ------ |
| 5040 | TCP (HTTP or HTTPS) | API and UI | `api.port` in the [configuration file](config_file.md) |

Outbound:

| Destination | Protocol | Purpose | Set by |
| ----------- | -------- | ------- | ------ |
| Each SMSC address | TCP, or TLS from the first octet (SMPP 3.4) | Texts and AML | The `addresses` of each [SMSC](api/smscs.md) |

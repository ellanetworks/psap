---
description: Reference of the network connections of Ella PSAP.
---

# Connectivity

The network connections Ella PSAP accepts and opens.

## Inbound

Connections Ella PSAP accepts.

| Port | Protocol | Purpose | Set by |
| ---- | -------- | ------- | ------ |
| 5040 | TCP (HTTP or HTTPS) | API and UI | `api.port` in the [configuration file](config_file.md) |

## Outbound

Connections Ella PSAP opens.

| Destination | Protocol | Purpose | Set by |
| ----------- | -------- | ------- | ------ |
| Each address of each SMSC | SMPP 3.4 over TCP, or over TLS from the first octet | Receive emergency texts and AML, send replies | The [SMSCs](api/smscs.md) |

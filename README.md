# Ella PSAP

<p align="center">
  <img src="docs/images/logo.svg" alt="Ella PSAP" width="120"/>
</p>

**Ella PSAP** is a test Public Safety Answering Point (PSAP). It receives emergency calls and texts at the far end of a mobile network, shows what arrived, and checks it against the standards. Use it to test and demonstrate the emergency services of Ella IMS, Ella SMSC, Ella Core and Ella MOCN.

> [!WARNING]
> Ella PSAP is a test tool. Never connect it to live emergency traffic. Its API has no authentication: run it on a test network.

[Get Started Now!](https://docs.ellanetworks.com/psap/tutorials/run_ella_psap/)

## Key Features

- **Lightweight**: A single binary with an embedded UI, API and database. Run it with Docker or Kubernetes, or from source.
- **Scriptable**: Configure and inspect it through a web interface or a RESTful API with an OpenAPI specification.
- **Observable**: Logs, metrics (Prometheus), traces (OTel) and profiles.

## Quick Start

```shell
docker run -d --name ella-psap -p 5040:5040 \
  -v "$PWD/psap.yaml:/psap.yaml:ro" -v ella-psap-data:/data \
  ghcr.io/ellanetworks/ella-psap:latest
```

with a `psap.yaml` such as:

```yaml
db:
  path: /data/psap.db
api:
  address: 0.0.0.0
  port: 5040
```

Then open `http://localhost:5040`.

## Quick Links

- [Website](https://ellanetworks.com/)
- [Documentation](https://docs.ellanetworks.com/psap/)
- [Helm Chart](charts/ella-psap)
- [Ella IMS](https://github.com/ellanetworks/ims)
- [Ella Core](https://github.com/ellanetworks/core)
- [Contributing](CONTRIBUTING.md)

## License

Ella PSAP is licensed under Business Source (BUSL-1.1). For more information, view our [License FAQ](https://ellanetworks.com/license-faq).

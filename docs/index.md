---
description: A test Public Safety Answering Point for emergency calls and texts.
---

# Ella PSAP

<p align="center">
  <img src="images/logo.svg" alt="Ella PSAP Logo" width="200" />
</p>

**Ella PSAP** is a test Public Safety Answering Point (PSAP). It receives emergency calls and texts at the far end of a mobile network, shows what arrived, and checks it against the standards. Use it to test and demonstrate the emergency services of Ella IMS, Ella SMSC, Ella Core and Ella MOCN.

!!! warning
    Ella PSAP is a test tool. Never connect it to live emergency traffic. Its API has no authentication: run it on a test network.

## Key features

- **Lightweight**: A single binary with an embedded UI, API and database. Run it with Docker or Kubernetes, or from source.
- **Scriptable**: Configure and inspect it through a web interface or a RESTful API with an OpenAPI specification.
- **Observable**: Logs, metrics (Prometheus), traces (OTel) and profiles.

## In this documentation

<div class="grid cards" markdown>

-   [__Tutorials__](tutorials/index.md)

    ---

    **Start here**: a hands-on introduction to Ella PSAP.

-   [__How-to Guides__](how_to/index.md)

    ---

    **Step-by-step guides** covering key operations and common tasks.

-   [__Reference__](reference/index.md)

    ---

    **Technical information** - API, configuration, metrics, and more.

-   [__Explanation__](explanation/index.md)

    ---

    **Discussion and clarification** of key topics.

</div>

---
description: The architecture of Ella PSAP.
---

# Architecture

Ella PSAP is one process. It serves its API and UI over HTTP, and keeps its state in an embedded SQLite database.

## One binary

The UI is a React application built into the binary. The same HTTP server serves the UI and the API under `/api/v1/`. Any path that is neither a file of the UI nor an API path returns the UI, which routes it in the browser.

## Configuration

The configuration file holds only what Ella PSAP needs before it can open its database and serve its API: the log level, the database path, the API address and the telemetry endpoint. Everything else is in the database, and changes through the API or the UI without a restart.

## Database

The database is a single SQLite file in write-ahead-log mode. One connection writes, and a pool of read-only connections reads, so reads never wait on a write. On startup, Ella PSAP applies the schema migrations the database does not have yet. It refuses a database written by a newer version.

## No high availability

Ella PSAP runs as one replica. It is a test tool, and holds no state worth replicating.

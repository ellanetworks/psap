---
description: Run Ella PSAP with Docker, open its UI, and change a setting through its API.
---

# Run Ella PSAP

In this tutorial, we will run Ella PSAP with Docker, open its UI, and change a setting through its API.

You can expect to spend about 10 minutes completing this tutorial.

## Pre-requisites

To complete this tutorial, you will need a Linux machine with [Docker](https://www.docker.com/) and `curl` installed.

## 1. Write the Configuration File

Create a new directory for this tutorial and navigate into it:

```shell
mkdir ella-psap-tutorial
cd ella-psap-tutorial
```

Create the configuration file:

```yaml title="psap.yaml"
logging:
  level: info
db:
  path: /data/psap.db
api:
  address: 0.0.0.0
  port: 5040
```

## 2. Start Ella PSAP

Start Ella PSAP:

```shell
docker run -d --name ella-psap -p 5040:5040 \
  -v "$PWD/psap.yaml:/psap.yaml:ro" -v ella-psap-data:/data \
  ghcr.io/ellanetworks/ella-psap:latest
```

Check that it answers:

```shell
curl http://localhost:5040/api/v1/status
```

The response shows the version:

```json
{"result":{"version":"v0.0.1","revision":"..."}}
```

## 3. Open the UI

Browse to `http://localhost:5040`. The dashboard shows the version of Ella PSAP and that it is ready.

## 4. Change the Retention

Ella PSAP keeps its records for 7 days by default. Keep them for 30 days instead:

```shell
curl -X PUT http://localhost:5040/api/v1/settings/retention \
  -H 'Content-Type: application/json' \
  -d '{"max_age_days": 30, "max_calls": 10000}'
```

Open **Settings** in the UI. The maximum age is 30 days.

## 5. Clean Up

Remove the container and its data:

```shell
docker rm -f ella-psap
docker volume rm ella-psap-data
```

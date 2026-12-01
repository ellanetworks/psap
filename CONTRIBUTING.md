# Contributing

## Build

### From source

```sh
npm install --prefix ui
npm run build --prefix ui
go build -o psap -ldflags "-s -w -X github.com/ellanetworks/psap/version.GitCommit=$(git rev-parse HEAD)" ./cmd/psap
```

### Container Image

```sh
rockcraft pack
```

## Run

```sh
./psap --config psap.yaml
```

## Test

```sh
go test ./...
npm test --prefix ui
```

The Kubernetes smoke test installs the chart on a kind cluster from an image you built:

```sh
IMAGE=ella-psap:latest ci/k8s/smoke.sh
```

Set `KEEP=1` to keep the cluster afterwards.

## Lint

```sh
golangci-lint run ./...
npm run lint --prefix ui
npm run format:check --prefix ui
npm run typecheck --prefix ui
helm lint --strict charts/ella-psap
```

## UI development

```sh
npm run dev --prefix ui
```

The development server listens on port 3040 and proxies `/api` to Ella PSAP on `localhost:5040`. Set `PSAP_API_PROXY_TARGET` to proxy elsewhere.

## Documentation

```sh
pip install -r requirements-docs.txt
zensical serve
```

## Release

Bump `version/VERSION` and the `version` and `appVersion` of `charts/ella-psap/Chart.yaml`, then push a tag that matches `version/VERSION`.

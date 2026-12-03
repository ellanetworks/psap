# Ella PSAP Helm Chart

[Ella PSAP](https://docs.ellanetworks.com/psap/) is a Public Safety Answering Point that receives emergency texts and shows call takers where the caller is. This chart deploys one Ella PSAP instance.

## Install

```bash
helm install ella-psap oci://ghcr.io/ellanetworks/charts/ella-psap --namespace ella --create-namespace
```

SIP and RTP peers outside the cluster reach Ella PSAP on the node's addresses:

```yaml
hostNetwork: true
```

See [Install](https://docs.ellanetworks.com/psap/how_to/install/).

## Values

| Key | Default | Description |
|-----|---------|-------------|
| `image.repository` | `ghcr.io/ellanetworks/ella-psap` | Image repository. |
| `image.tag` | the chart's `appVersion` | Image tag. |
| `image.digest` | | Image digest. Takes precedence over `image.tag`. |
| `image.pullPolicy` | `IfNotPresent` | Image pull policy. |
| `imagePullSecrets` | `[]` | Image pull secrets. |
| `config` | `{logging: {level: info}}` | Merged into the [configuration file](https://docs.ellanetworks.com/psap/reference/config_file/). The chart sets `db.path`, `api`, and `element_id` to the in-cluster name of the Service unless `config.element_id` is set. |
| `service.type` | `ClusterIP` | Type of the API and UI Service. |
| `service.port` | `5040` | Port of the API and UI Service. |
| `service.nodePort` | | Node port, when `service.type` is `NodePort`. |
| `service.annotations` | `{}` | Annotations of the API and UI Service. |
| `sip.interface` | `eth0` | Network interface whose addresses Ella PSAP listens on for SIP, unless `config.sip.addresses` is set. |
| `sip.service.enabled` | `true` | Create the `<release>-sip` Service. |
| `sip.service.type` | `ClusterIP` | Type of the SIP Service. |
| `sip.service.annotations` | `{}` | Annotations of the SIP Service. |
| `sip.service.ports` | UDP 5060, TCP 5060, TCP 5061, UDP 5041 (WebRTC) | Ports of the SIP Service and the container, each with `name`, `port`, `protocol` and an optional `nodePort`. They must match the listeners configured in Ella PSAP. |
| `hostNetwork` | `false` | Run the pod on the node's network, so that SIP and RTP peers and the call takers' browsers outside the cluster reach it. |
| `api.tls.secretName` | | Secret of type `kubernetes.io/tls` that serves the API and UI over HTTPS. |
| `ingress.enabled` | `false` | Create an Ingress for the API and UI. |
| `ingress.className` | | Ingress class. |
| `ingress.host` | | Host of the Ingress. |
| `ingress.annotations` | `{}` | Annotations of the Ingress. |
| `ingress.tls` | `[]` | TLS section of the Ingress. |
| `persistence.size` | `5Gi` | Size of the volume that holds the database. |
| `persistence.storageClassName` | | Storage class of the volume. |
| `resources` | 250m and 128Mi requested, 1 CPU and 512Mi limit | Container resources. |
| `serviceAccount.create` | `true` | Create a ServiceAccount. |
| `serviceAccount.name` | | Name of the ServiceAccount. |
| `serviceAccount.annotations` | `{}` | Annotations of the ServiceAccount. |
| `podAnnotations`, `podLabels` | `{}` | Pod annotations and labels. |
| `nodeSelector`, `tolerations`, `affinity` | | Pod scheduling. |
| `priorityClassName` | | Pod priority class. |
| `serviceMonitor.enabled` | `false` | Create a Prometheus Operator ServiceMonitor that scrapes `/api/v1/metrics`. |
| `serviceMonitor.interval` | `30s` | Scrape interval. |
| `serviceMonitor.labels` | `{}` | Labels of the ServiceMonitor. |
| `tests.image` | `ubi10/ubi-minimal` | Image of the `helm test` pod. |

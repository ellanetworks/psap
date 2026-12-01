---
description: Step-by-step instructions to install Ella PSAP.
---

# Install

Choose one of the installation methods below.

=== "Docker"

    Write the configuration file:

    ```yaml title="psap.yaml"
    db:
      path: /data/psap.db
    api:
      address: 0.0.0.0
      port: 5040
    ```

    Start Ella PSAP:

    ```shell
    docker run -d --name ella-psap --network host \
      -v "$PWD/psap.yaml:/psap.yaml:ro" -v ella-psap-data:/data \
      ghcr.io/ellanetworks/ella-psap:latest
    ```

=== "Kubernetes"

    Install the Helm chart:

    ```shell
    helm install ella-psap oci://ghcr.io/ellanetworks/charts/ella-psap \
      --namespace ella --create-namespace
    ```

    To reach SIP and RTP peers outside the cluster, run the pod on the node's network:

    ```shell
    helm install ella-psap oci://ghcr.io/ellanetworks/charts/ella-psap \
      --namespace ella --create-namespace --set hostNetwork=true
    ```

    See the [chart's values](https://github.com/ellanetworks/psap/tree/main/charts/ella-psap).

=== "Source"

    Install the required dependencies:

    ```shell
    sudo snap install go --channel=1.27/stable --classic
    sudo snap install node --channel=24/stable --classic
    sudo apt update
    sudo apt -y install gcc
    ```

    Clone the Ella PSAP repository:

    ```shell
    git clone https://github.com/ellanetworks/psap.git
    cd psap
    ```

    Build the frontend:

    ```shell
    npm install --prefix ui
    npm run build --prefix ui
    ```

    Build Ella PSAP:

    ```shell
    go build -o psap -ldflags "-s -w -X github.com/ellanetworks/psap/version.GitCommit=$(git rev-parse HEAD)" ./cmd/psap
    ```

    Start Ella PSAP:

    ```shell
    ./psap --config psap.yaml
    ```

Then open `http://<host>:5040` in a browser.

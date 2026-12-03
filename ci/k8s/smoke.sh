#!/usr/bin/env bash
set -euo pipefail

IMAGE="${IMAGE:-ella-psap:latest}"

CLUSTER=psap-smoke
NODE="${CLUSTER}-control-plane"
NS=ella
RELEASE=ella-psap

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WORK="$(mktemp -d)"
WATCH_PID=""
PSAP_ADDR=""
API_PORT=""

k() { kubectl -n "${NS}" "$@"; }

step() { echo "::group::$*"; }
endstep() { echo "::endgroup::"; }

fail() {
  echo "::error::$*" >&2
  exit 1
}

cleanup() {
  status=$?
  [ -n "${WATCH_PID}" ] && kill "${WATCH_PID}" 2>/dev/null || true
  if [ "${status}" -ne 0 ]; then
    echo "== Diagnostics"
    k get all,pvc -o wide || true
    k describe statefulset "${RELEASE}" || true
    for pod in $(k get pods -o name 2>/dev/null); do
      k describe "${pod}" || true
      echo "== Logs of ${pod}"
      k logs "${pod}" --tail=100 || true
      echo "== Previous logs of ${pod}"
      k logs "${pod}" --previous --tail=100 || true
    done
    echo "== Events"
    k get events --sort-by=.lastTimestamp || true
  fi
  if [ -z "${KEEP:-}" ]; then
    kind delete cluster --name "${CLUSTER}" >/dev/null 2>&1 || true
  fi
  rm -rf "${WORK}"
  exit "${status}"
}
trap cleanup EXIT

ADMIN_EMAIL=admin@example.com
ADMIN_PASSWORD="smoke test password"
TOKEN=""

api() {
  local path="$1" auth=()
  shift
  [ -z "${TOKEN}" ] || auth=(-H "Authorization: Bearer ${TOKEN}")
  curl -fsS --max-time 10 "${auth[@]}" "$@" "http://${PSAP_ADDR}:${API_PORT}/api/v1${path}"
}

log_in() {
  local credentials jwt
  credentials="$(jq -n --arg email "${ADMIN_EMAIL}" --arg password "${ADMIN_PASSWORD}" '{email: $email, password: $password}')"
  TOKEN=""
  api /init -X POST -H 'Content-Type: application/json' -d "${credentials}" >/dev/null 2>&1 || true
  jwt="$(api /auth/login -X POST -H 'Content-Type: application/json' -d "${credentials}" | jq -er .result.token)" \
    || fail "cannot log in as ${ADMIN_EMAIL}"
  TOKEN="${jwt}"
  TOKEN="$(api /users/me/api-tokens -X POST -H 'Content-Type: application/json' -d '{"name": "smoke test"}' \
    | jq -er .result.token)" || fail "cannot create an API token"
}

node_port() { k get service "$1" -o jsonpath="{.spec.ports[?(@.name==\"$2\")].nodePort}"; }

wait_ready() {
  k rollout status "statefulset/${RELEASE}" --timeout=180s
  local deadline=$((SECONDS + 120)) uid deleting ready
  while [ "${SECONDS}" -lt "${deadline}" ]; do
    IFS='|' read -r uid deleting ready < <(k get pod "${RELEASE}-0" \
      -o jsonpath='{.metadata.uid}|{.metadata.deletionTimestamp}|{.status.conditions[?(@.type=="Ready")].status}{"\n"}' 2>/dev/null || echo '||')
    if [ -n "${uid}" ] && [ "${uid}" != "${1:-}" ] && [ -z "${deleting}" ] && [ "${ready}" = True ]; then
      return 0
    fi
    sleep 1
  done
  fail "${RELEASE}-0 did not become ready"
}

wait_api() {
  for _ in $(seq 30); do
    api /status >/dev/null 2>&1 && return 0
    sleep 1
  done
  fail "the API does not answer at ${PSAP_ADDR}:${API_PORT}"
}

version="$(cat "${ROOT}/version/VERSION")"

step "Create the cluster"
kind create cluster --name "${CLUSTER}" --wait 120s
endstep

step "Install the chart"
docker tag "${IMAGE}" ella-psap:ci
kind load docker-image ella-psap:ci --name "${CLUSTER}"
kubectl create namespace "${NS}"
kubectl label namespace "${NS}" pod-security.kubernetes.io/enforce=restricted
helm install "${RELEASE}" "${ROOT}/charts/ella-psap" --namespace "${NS}" \
  --set image.repository=ella-psap --set image.tag=ci --set image.pullPolicy=Never --set service.type=NodePort
wait_ready
PSAP_ADDR="$(kubectl get node "${NODE}" -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')"
API_PORT="$(node_port "${RELEASE}" http)"
wait_api
endstep

step "Check the API and UI"
api /status | jq -e --arg v "${version}" '.result.version == $v' >/dev/null || fail "the status does not report ${version}"
api /readyz | jq -e '.result.ready' >/dev/null || fail "Ella PSAP is not ready"
api /metrics | grep '^ellapsap_build_info' >/dev/null || fail "the metrics have no ellapsap_build_info"
curl -fsS --max-time 10 "http://${PSAP_ADDR}:${API_PORT}/" | grep '<title>Ella PSAP</title>' >/dev/null || fail "the UI is not served"
api /incidents/retention >/dev/null 2>&1 && fail "the API answers without a token"
log_in
api /incidents/retention -X PUT -H 'Content-Type: application/json' -d '{"max_age_days": 3}' >/dev/null
k get service "${RELEASE}-sip" >/dev/null || fail "the SIP Service is missing"
endstep

step "Run the chart tests"
helm test "${RELEASE}" --namespace "${NS}" --timeout 2m
endstep

step "Restart the pod"
uid="$(k get pod "${RELEASE}-0" -o jsonpath='{.metadata.uid}')"
k logs -f "${RELEASE}-0" >"${WORK}/stopped.log" 2>&1 &
kubectl -n "${NS}" get pod "${RELEASE}-0" -w -o jsonpath='{.metadata.uid} {.status.containerStatuses[0].state.terminated.exitCode}{"\n"}' \
  >"${WORK}/watch.txt" 2>&1 &
WATCH_PID=$!
k delete pod "${RELEASE}-0" --wait=false
wait_ready "${uid}"
wait_api
kill "${WATCH_PID}"
WATCH_PID=""

grep -q '"msg":"psap stopped"' "${WORK}/stopped.log" || fail "Ella PSAP did not log its shutdown"
codes="$(awk -v uid="${uid}" '$1 == uid && NF == 2 { print $2 }' "${WORK}/watch.txt" | sort -u)"
[ "${codes}" = 0 ] || fail "Ella PSAP exited with code '${codes}', want 0"

api /status | jq -e '.result.initialized' >/dev/null || fail "the first admin is gone after the restart"
api /incidents/retention | jq -e '.result == {"max_age_days": 3}' >/dev/null \
  || fail "the retention or the API token did not survive the restart"
echo "the database survived the restart"
endstep

echo "Kubernetes smoke test passed"

#!/usr/bin/env bash
# Runs the README steps on the current cluster and checks the reported resources.
# Usage: hack/e2e.sh <image>, the image must already be on the node.
set -euo pipefail
cd "$(dirname "$0")/.."

node=$(kubectl get nodes -o jsonpath='{.items[0].metadata.name}')

# Prints the bash blocks between two README lines, with the node name filled in.
readme() {
  sed -n "/^$1/,/^$2/p" README.md |
    awk '/^```bash/{f=1; next} /^```/{f=0} f' | sed "s/<node>/$node/g"
}

expect() {
  local name=${1%=*} want=${1#*=} got=
  for _ in $(seq 60); do
    got=$(kubectl get node "$node" -o go-template="{{index .status.allocatable \"$name\"}}")
    if [ "$got" = "$want" ]; then
      echo "ok   $1"
      return
    fi
    sleep 2
  done
  echo "FAIL $name is $got, want $want"
  kubectl -n kube-system logs daemonset/hami-mock-device-plugin-daemonset --tail=50
  exit 1
}

bash -euo pipefail -c "$(readme 'You need kubectl' 'If you install HAMi')"
kubectl apply -f k8s-mock-rbac.yaml
sed "s#image: .*#image: $1#" k8s-mock-plugin.yaml | kubectl apply -f -
bash -euo pipefail -c "$(readme '## Add fake cards' '### Check the result')"
kubectl -n kube-system rollout status daemonset/hami-mock-device-plugin-daemonset --timeout=120s

# Every "Result:" line of the README.
# shellcheck disable=SC2016
grep '^Result:' README.md | grep -oE '`[^`]+=[0-9]+`' | tr -d '`' | while read -r result; do
  expect "$result"
done

# The count is what the kubelet hands out, so a pod has to start with it.
kubectl run fake --image="$1" --image-pull-policy=Never --restart=Never \
  --overrides='{"spec":{"containers":[{"name":"fake","image":"'"$1"'","imagePullPolicy":"Never","command":["true"],"resources":{"limits":{"nvidia.com/gpumem":"1000","nvidia.com/gpucores":"10"}}}]}}'
kubectl wait --for=jsonpath='{.status.phase}'=Succeeded pod/fake --timeout=60s
kubectl delete pod fake

kubectl -n kube-system delete pod -l app.kubernetes.io/component=hami-mock-device-plugin
sleep 15 # the kubelet reports the old value for up to 10 seconds
expect nvidia.com/gpumem=81920

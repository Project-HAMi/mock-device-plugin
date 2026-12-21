# Mock device plugin for HAMi

[![FOSSA Status](https://app.fossa.com/api/projects/git%2Bgithub.com%2FProject-HAMi%2Fmock-device-plugin.svg?type=shield)](https://app.fossa.com/projects/git%2Bgithub.com%2FProject-HAMi%2Fmock-device-plugin?ref=badge_shield)

Test the [HAMi](https://github.com/Project-HAMi/HAMi) scheduler on machines without a GPU or NPU. You describe fake cards in a node annotation, and this plugin registers their memory and cores with the kubelet.

It works for NVIDIA, Ascend and Hygon. It only fakes the numbers, so containers get no device.

## How it works

```mermaid
flowchart LR
    you([You]) -->|fake cards| anno[Node annotation]
    you -->|card count| cap[Node capacity]
    cm[ConfigMap<br/>hami-scheduler-device] -->|resource names,<br/>read at startup| mock
    anno -->|every 30s| mock[Mock device plugin<br/>DaemonSet]
    cap -->|must be above 0| mock
    mock -->|memory and cores| kubelet[Kubelet]
    kubelet --> alloc[Node allocatable]
    alloc --> sched[Scheduler]
    anno --> sched
```

On a real cluster the vendor's device plugin writes the annotation and the count. Here you write both by hand.

## Install

You need kubectl 1.24 or newer and the `hami-scheduler-device` ConfigMap in `kube-system`. If HAMi is installed, the ConfigMap is already there. If not, create it from the chart:

```bash
helm repo add hami-charts https://project-hami.github.io/HAMi/
helm template hami hami-charts/hami -n kube-system \
  -s templates/scheduler/device-configmap.yaml | kubectl apply -f -
```

If you install HAMi with Helm later, delete this ConfigMap first.

Then deploy the plugin:

```bash
git clone https://github.com/Project-HAMi/mock-device-plugin
cd mock-device-plugin
make deploy
```

The HAMi chart can also deploy this plugin with `mockDevicePlugin.enabled=true`. Use one of the two, Helm refuses to install over `make deploy`.

## Add fake cards

Replace `<node>` with your node name. The resources show up after about 30 seconds.

### NVIDIA

One A100 with 80 GB:

```bash
kubectl patch node <node> --subresource=status --type=json \
  -p '[{"op":"add","path":"/status/capacity/nvidia.com~1gpu","value":"10"}]'
kubectl annotate node <node> \
  'hami.io/node-nvidia-register=[{"id":"GPU-MOCK-0","count":10,"devmem":81920,"devcore":100,"type":"NVIDIA-A100-SXM4-80GB","health":true,"mode":"hami-core"}]'
```

Result: `nvidia.com/gpumem=81920`, `nvidia.com/gpucores=100`, `nvidia.com/gpumem-percentage=100`.

### Ascend

Two 910B4 cards:

```bash
kubectl patch node <node> --subresource=status --type=json \
  -p '[{"op":"add","path":"/status/capacity/huawei.com~1Ascend910B4","value":"8"}]'
kubectl annotate node <node> hami-vnpu-core=true \
  'hami.io/node-register-Ascend910B4=[{"id":"MOCK-0","count":4,"devmem":32768,"devcore":20,"type":"Ascend910B4","health":true},{"id":"MOCK-1","index":1,"count":4,"devmem":32768,"devcore":20,"type":"Ascend910B4","health":true}]'
```

Result: `huawei.com/Ascend910B4-memory=65536`, `huawei.com/Ascend910B4-core=200`.

The `-core` resource needs `hami-core` or `enpu` mode and counts 100 per card, or `devcore` when that is above 100. Turn it on per node with `hami-vnpu-core=true` as above (or `hami.io/enpu=true`), or for all nodes with `vnpus.hamiVnpuMode` in the ConfigMap. The node annotation wins.

### Hygon

Two cards. This annotation is CSV: `id,count,devmem,devcore,type,numa,health,index,mode:`

```bash
kubectl patch node <node> --subresource=status --type=json \
  -p '[{"op":"add","path":"/status/capacity/hygon.com~1hcunum","value":"2"}]'
kubectl annotate node <node> \
  'hami.io/node-hcu-register=DCU-MOCK-0,2,16384,100,Z100L,0,true,0,hami-core:DCU-MOCK-1,2,16384,100,Z100L,1,true,1,hami-core:'
```

Result: `hygon.com/hcumem=32768`, `hygon.com/hcucores=200`.

If your ConfigMap has `resourcePrefix: dcu`, or no `resourcePrefix` and `dcu` names, write `dcu` instead of `hcu`.

### Check the result

```bash
kubectl get node <node> -o jsonpath='{.status.allocatable}'
```

## Run pods with HAMi

On nodes with only fake cards, install HAMi with these values:

```bash
helm install hami hami-charts/hami -n kube-system \
  --set scheduler.nodeLockExpire=2s \
  --set devices.ascend.enabled=true
```

- HAMi locks a node until the vendor's device plugin has served the pod. The mock does not touch that lock, so with the default of 5 minutes only one pod starts every 5 minutes. Keep the default on nodes with real cards.
- Without `devices.ascend.enabled=true` HAMi ignores Ascend pods and the default scheduler places them without looking at the cards.
- HAMi reads `hami-vnpu-core` once. After changing it on a node, restart the scheduler: `kubectl -n kube-system rollout restart deployment hami-scheduler`
- A pod that lands on the node while the plugin restarts fails with `UnexpectedAdmissionError`. Create it again.

## Good to know

- Each entry in the annotation is one card. `devmem` is in MB and is summed over all cards, and so is `devcore` for NVIDIA and Hygon. NVIDIA cards in `mig` or `mps-v3` mode count 100 cores for each of their `count` pods.
- HAMi gives no pod to a card without `health: true`. Its memory and cores still count, because pods on it may still hold them.
- The count resource only has to be above 0. It does not change memory or cores.
- The kubelet accepts about 120000 units per resource. With more, for example 2 x 80 GB cards, the plugin logs an error and registers what fits. Raise `memoryFactor` in the ConfigMap to get the full amount, otherwise HAMi places pods the kubelet then rejects.
- Set either `nvidia.com/gpumem` or `nvidia.com/gpumem-percentage` in a pod. With both, HAMi ignores the percentage but the kubelet still counts it.
- With `memoryFactor: 10` pods ask for memory in units of 10 MB. Ascend pods then have to set the memory themselves, for example 3276 for a 32 GB card, and cannot use `huawei.com/vnpu-mode: template`. HAMi multiplies its own default by the factor too, so they would stay Pending.
- On Kubernetes 1.36 and newer the kubelet can hang for minutes when a big resource comes back while pods use it. `memoryFactor: 10` avoids that.
- After a ConfigMap change, restart the plugin and HAMi: `kubectl -n kube-system rollout restart daemonset/hami-mock-device-plugin-daemonset deployment/hami-scheduler`

## If nothing shows up

```bash
kubectl -n kube-system get pods -l app.kubernetes.io/component=hami-mock-device-plugin \
  --field-selector spec.nodeName=<node> -o name | xargs kubectl -n kube-system logs
```

- `device ... is unhealthy on this node`: the count resource is missing or 0.
- `no device ... on this node`: the annotation is missing or could not be read. The end of the line says why.

## Uninstall

```bash
make undeploy
```

Remove the annotation and the count, otherwise HAMi still sees the fake card. For the NVIDIA example:

```bash
kubectl annotate node <node> hami.io/node-nvidia-register-
kubectl patch node <node> --subresource=status --type=json \
  -p '[{"op":"remove","path":"/status/capacity/nvidia.com~1gpu"}]'
```

The memory and core resources stay on the node. The kubelet sets them to 0 after about 5 minutes, and then you can remove each one:

```bash
kubectl patch node <node> --subresource=status --type=json \
  -p '[{"op":"remove","path":"/status/capacity/nvidia.com~1gpumem"}]'
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Report bugs in the [issues](https://github.com/Project-HAMi/mock-device-plugin/issues) with the plugin log and the node annotation. Report security problems as described in [SECURITY.md](SECURITY.md).

## Maintainers

See [OWNERS](OWNERS).

## License

[![FOSSA Status](https://app.fossa.com/api/projects/git%2Bgithub.com%2FProject-HAMi%2Fmock-device-plugin.svg?type=large)](https://app.fossa.com/projects/git%2Bgithub.com%2FProject-HAMi%2Fmock-device-plugin?ref=badge_large)

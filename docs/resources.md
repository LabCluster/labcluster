# Resources

The official documentation behind the labs, grouped by topic. Every link goes to the project's own documentation or repository, so it stays the source of truth as versions change.

## Kubernetes fundamentals

- [Kubernetes documentation](https://kubernetes.io/docs/home/): concepts, tasks and reference for everything in the Foundations and Internals tracks.
- [kubectl quick reference](https://kubernetes.io/docs/reference/kubectl/quick-reference/): the commands and output formats you will use in every lab.
- [Debug Pods](https://kubernetes.io/docs/tasks/debug/debug-application/debug-pods/): a checklist for Pending, crashing and not-ready pods.
- [Scheduling, preemption and eviction](https://kubernetes.io/docs/concepts/scheduling-eviction/): how the scheduler places pods, and taints, affinity, priority and eviction.
- [Resource quotas](https://kubernetes.io/docs/concepts/policy/resource-quotas/): per-namespace limits, including on extended resources such as GPUs.

## GPUs on Kubernetes

- [Schedule GPUs](https://kubernetes.io/docs/tasks/manage-gpus/scheduling-gpus/): how pods request GPUs as an extended resource, and the rules for those requests.
- [Device plugins](https://kubernetes.io/docs/concepts/extend-kubernetes/compute-storage-net/device-plugins/): how a node advertises devices such as GPUs to the kubelet.
- [Dynamic Resource Allocation](https://kubernetes.io/docs/concepts/resource-management/dynamic-resource-allocation/): requesting and sharing devices through ResourceClaims and DeviceClasses.
- [NVIDIA GPU Operator](https://docs.nvidia.com/datacenter/cloud-native/gpu-operator/latest/index.html): the driver, device plugin, GPU Feature Discovery and monitoring stack for NVIDIA GPUs.
- [NVIDIA device plugin for Kubernetes](https://github.com/NVIDIA/k8s-device-plugin): the component that advertises `nvidia.com/gpu`, including time-slicing and MIG strategies.
- [HAMi](https://project-hami.io/docs/): a CNCF project for sharing and virtualising GPUs and other accelerators on Kubernetes.

## Batch, queueing and distributed workloads

- [Kueue](https://kueue.sigs.k8s.io/docs/overview/): a Kubernetes-native system that manages quotas and decides when a job waits, is admitted or is preempted.
- [Volcano](https://volcano.sh/en/docs/): a Kubernetes-native batch scheduling system for AI/ML, big data and HPC workloads, including gang scheduling.
- [KubeRay](https://docs.ray.io/en/latest/cluster/kubernetes/index.html): the Kubernetes operator for Ray, with RayCluster, RayJob and RayService resources.

## Model serving

- [vLLM on Kubernetes](https://docs.vllm.ai/en/stable/deployment/k8s/): deploying the vLLM inference server with GPU requests, model storage and Services.

## What LabCluster is built on

- [KWOK](https://kwok.sigs.k8s.io/): Kubernetes WithOut Kubelet, which manages the nodes and pods of every lab cluster.
- [vCluster](https://www.vcluster.com/docs): virtual Kubernetes clusters, open source under Apache-2.0, planned for labs that run real containers.
- [ttyd](https://github.com/tsl0922/ttyd): the browser terminal.

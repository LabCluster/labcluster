#!/bin/sh
# Reference solution, taking the path a learner naturally would:
#  1. read the scheduler's reason, 2. request what one node can offer and shard the
#     model across that many GPUs, 3. notice the rollout is blocked: the old Pending pod
#     holds the namespace's GPU quota and the old ReplicaSet recreates it, so a surge can
#     never fit, 4. switch to strategy Recreate, 5. wait for the rollout.
set -eu
kubectl -n inference describe pod -l app=vllm-qwen | grep -m1 FailedScheduling || true
kubectl -n inference set resources deployment/vllm-qwen -c vllm --limits=nvidia.com/gpu=2
kubectl -n inference patch deployment vllm-qwen --type=json \
  -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/3","value":"2"}]'
sleep 2
kubectl -n inference get events --field-selector reason=FailedCreate -o custom-columns=MSG:.message --no-headers | head -1
kubectl -n inference patch deployment vllm-qwen --type=merge -p '{"spec":{"strategy":{"type":"Recreate","rollingUpdate":null}}}'
kubectl -n inference rollout status deployment/vllm-qwen --timeout=60s

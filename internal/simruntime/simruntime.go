// Package simruntime embeds the KWOK stages that drive node and container behaviour
// in session clusters.
//
// stages.yaml = KWOK v0.7.0's stock node and pod stages (Apache-2.0, see the
// per-document source comments) with pod-ready gated, plus two LabCluster stages:
// a pod annotated labcluster.dev/requires-env=<NAME> whose first container lacks
// env <NAME> exits 1 and loops in CrashLoopBackOff, like a process that validates
// its config on start-up. The annotation is inert on ordinary clusters.
package simruntime

import _ "embed"

//go:embed stages.yaml
var Stages []byte

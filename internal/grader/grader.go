// Package grader evaluates a lab's declarative checks against a session cluster.
// The controller, lab CI and `labcluster grade` all call Grade and get the same Result.
package grader

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/jsonpath"

	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
)

// Scope selects which checks run: progress polls run only visible checks.
type Scope string

const (
	ScopeAll     Scope = "all"
	ScopeVisible Scope = "visible"
)

type CheckResult struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Hidden  bool   `json:"hidden"`
	Passed  bool   `json:"passed"`
	Points  int    `json:"points"`
	Max     int    `json:"max"`
	Message string `json:"message,omitempty"`
}

type Result struct {
	Lab      string        `json:"lab"`
	Scope    Scope         `json:"scope"`
	Score    int           `json:"score"`
	Max      int           `json:"max"`
	Checks   []CheckResult `json:"checks"`
	GradedAt time.Time     `json:"gradedAt"`
	Duration string        `json:"duration"`
}

// Grade runs the lab's checks. Kubeconfig bytes are needed for command checks.
func Grade(ctx context.Context, lab *labspec.Lab, c *kube.Clients, scope Scope) (*Result, error) {
	start := time.Now()
	res := &Result{Lab: lab.ID, Scope: scope, GradedAt: start.UTC()}
	var kcPath string
	for _, ch := range lab.Checks {
		if ch.Command != nil && kcPath == "" {
			f, err := os.CreateTemp("", "grade-kubeconfig-*")
			if err != nil {
				return nil, err
			}
			defer os.Remove(f.Name())
			if _, err := f.Write(c.Kubeconfig); err != nil {
				return nil, err
			}
			f.Close()
			kcPath = f.Name()
		}
	}
	for _, ch := range lab.Checks {
		if scope == ScopeVisible && ch.Hidden {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		ok, msg := run(cctx, ch, c, kcPath)
		cancel()
		r := CheckResult{ID: ch.ID, Title: ch.Title, Hidden: ch.Hidden, Passed: ok, Max: ch.Points}
		if ok {
			r.Points = ch.Points
		} else if !ch.Hidden {
			r.Message = msg
		} else {
			r.Message = "hidden check failed"
		}
		res.Checks = append(res.Checks, r)
		res.Score += r.Points
		res.Max += r.Max
	}
	res.Duration = time.Since(start).Round(time.Millisecond).String()
	return res, nil
}

func run(ctx context.Context, ch labspec.Check, c *kube.Clients, kcPath string) (bool, string) {
	switch {
	case ch.Kube != nil:
		return kubeCheck(ctx, ch.Kube, c)
	case ch.Command != nil:
		return commandCheck(ctx, ch.Command, kcPath)
	}
	return false, "check has no assertion"
}

func kubeCheck(ctx context.Context, k *labspec.KubeCheck, c *kube.Clients) (bool, string) {
	objs, err := c.List(ctx, k.APIVersion, k.Kind, k.Namespace, k.Name, k.LabelSelector)
	if err != nil {
		return false, fmt.Sprintf("could not read %s: %v", k.Kind, err)
	}
	if !k.IncludeTerminating {
		live := objs[:0]
		for _, o := range objs {
			if o.GetDeletionTimestamp() == nil {
				live = append(live, o)
			}
		}
		objs = live
	}
	minCount := k.MinCount
	if minCount == 0 {
		minCount = 1
	}
	target := k.Kind
	if k.Name != "" {
		target = k.Kind + " " + k.Name
	}
	if len(objs) < minCount {
		if k.Op == "notExists" && k.Name != "" {
			return true, ""
		}
		return false, fmt.Sprintf("expected at least %d %s, found %d", minCount, target, len(objs))
	}
	any := k.Match == "any"
	passed := 0
	var lastMsg string
	for i := range objs {
		ok, msg := evalPath(&objs[i], k)
		if ok {
			passed++
			if any {
				return true, ""
			}
		} else {
			lastMsg = fmt.Sprintf("%s %s: %s", k.Kind, objs[i].GetName(), msg)
			if !any {
				return false, lastMsg
			}
		}
	}
	if any {
		return false, lastMsg
	}
	return true, ""
}

func evalPath(o *unstructured.Unstructured, k *labspec.KubeCheck) (bool, string) {
	expr := strings.TrimSpace(k.JSONPath)
	if !strings.HasPrefix(expr, "{") {
		expr = "{" + expr + "}"
	}
	jp := jsonpath.New("check").AllowMissingKeys(true)
	if err := jp.Parse(expr); err != nil {
		return false, "bad jsonPath: " + err.Error()
	}
	results, err := jp.FindResults(o.Object)
	if err != nil {
		return false, err.Error()
	}
	// equals/notEquals compare exactly what `kubectl -o jsonpath` prints, so templates
	// with literal text between expressions ("{.a}/{.b}") behave as authors expect.
	var printed bytes.Buffer
	if err := jp.Execute(&printed, o.Object); err != nil {
		return false, err.Error()
	}
	var vals []string
	for _, rs := range results {
		for _, v := range rs {
			if !v.IsValid() {
				continue
			}
			s := fmt.Sprint(v.Interface())
			if v.Kind().String() == "map" || v.Kind().String() == "slice" {
				if v.Len() == 0 {
					continue
				}
			}
			if s != "" && s != "<nil>" {
				vals = append(vals, s)
			}
		}
	}
	joined := strings.Join(vals, " ")
	text := strings.TrimSpace(printed.String())
	switch k.Op {
	case "exists":
		if len(vals) > 0 {
			return true, ""
		}
		return false, fmt.Sprintf("%s is not set", k.JSONPath)
	case "notExists":
		if len(vals) == 0 {
			return true, ""
		}
		return false, fmt.Sprintf("%s is set (%s)", k.JSONPath, joined)
	case "equals":
		if text == k.Value {
			return true, ""
		}
		return false, fmt.Sprintf("%s is %q, want %q", k.JSONPath, text, k.Value)
	case "notEquals":
		if text != k.Value {
			return true, ""
		}
		return false, fmt.Sprintf("%s is still %q", k.JSONPath, text)
	case "contains":
		for _, v := range vals {
			if v == k.Value {
				return true, ""
			}
		}
		if len(vals) == 1 && strings.Contains(vals[0], k.Value) {
			return true, ""
		}
		return false, fmt.Sprintf("%s does not contain %q", k.JSONPath, k.Value)
	case "lte", "gte":
		want, err := resource.ParseQuantity(k.Value)
		if err != nil {
			return false, "bad value: " + err.Error()
		}
		if len(vals) == 0 {
			return false, fmt.Sprintf("%s is not set", k.JSONPath)
		}
		for _, v := range vals {
			got, err := resource.ParseQuantity(v)
			if err != nil {
				return false, fmt.Sprintf("%s is %q, not a quantity", k.JSONPath, v)
			}
			cmp := got.Cmp(want)
			if (k.Op == "lte" && cmp > 0) || (k.Op == "gte" && cmp < 0) {
				return false, fmt.Sprintf("%s is %s, want %s %s", k.JSONPath, v, map[string]string{"lte": "≤", "gte": "≥"}[k.Op], k.Value)
			}
		}
		return true, ""
	}
	return false, "unknown op " + k.Op
}

func commandCheck(ctx context.Context, cc *labspec.CommandCheck, kcPath string) (bool, string) {
	cmd := exec.CommandContext(ctx, "sh", "-c", cc.Run)
	cmd.Env = append(os.Environ(), "KUBECONFIG="+kcPath)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			return false, "command did not run: " + err.Error()
		}
	}
	if code != cc.ExitCode {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 200 {
			msg = msg[:200] + "…"
		}
		return false, fmt.Sprintf("exit code %d, want %d %s", code, cc.ExitCode, msg)
	}
	if cc.StdoutContains != "" && !strings.Contains(out.String(), cc.StdoutContains) {
		return false, fmt.Sprintf("output does not contain %q", cc.StdoutContains)
	}
	return true, ""
}

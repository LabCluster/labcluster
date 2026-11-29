package labspec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func valid() *Lab {
	return &Lab{
		ID: "gpu-test-lab", Title: "T", Summary: "A short summary.", Track: "2-gpu-scheduling",
		Format: FormatFlow, Difficulty: Beginner, EstimatedMinutes: 15, TimeLimitMinutes: 30,
		Goal:         "Do the thing.",
		InProduction: []string{"a", "b", "c"},
		Setup:        []string{"setup.yaml"}, Solution: []string{"fix.sh"},
		Cluster: Cluster{Nodes: []NodeGroup{{NamePrefix: "gpu", Count: 1, CPU: "8", Memory: "32Gi", GPUs: 2}}},
		Checks: []Check{{ID: "c1", Title: "x", Points: 10, Kube: &KubeCheck{
			APIVersion: "v1", Kind: "Pod", Namespace: "ns", Name: "p", JSONPath: "{.status.phase}", Op: "equals", Value: "Running"}}},
	}
}

func playground() *Lab {
	return &Lab{
		ID: "gpu-playground", Title: "P", Summary: "Explore.", Track: "2-gpu-scheduling", Format: FormatPlayground,
		EstimatedMinutes: 30, TimeLimitMinutes: 45, Goal: "Explore.",
		Cluster: Cluster{Nodes: []NodeGroup{{NamePrefix: "gpu", Count: 2, CPU: "8", Memory: "32Gi", GPUs: 4}}},
	}
}

func TestValidLabs(t *testing.T) {
	for name, l := range map[string]*Lab{"lab": valid(), "playground": playground()} {
		if errs := l.Validate(); len(errs) != 0 {
			t.Fatalf("%s: expected valid, got %v", name, errs)
		}
	}
}

func TestAnatomyRules(t *testing.T) {
	cases := map[string]struct {
		mut  func(*Lab)
		want string
	}{
		"no summary":           {func(l *Lab) { l.Summary = "" }, "summary is required"},
		"long summary":         {func(l *Lab) { l.Summary = strings.Repeat("x", 161) }, "summary is required"},
		"no difficulty":        {func(l *Lab) { l.Difficulty = "" }, "difficulty must be"},
		"in-production not 3":  {func(l *Lab) { l.InProduction = []string{"a", "b"} }, "exactly 3 lines"},
		"scenario not broken":  {func(l *Lab) { l.Format = FormatScenario }, "start broken"},
		"no solution":          {func(l *Lab) { l.Solution = nil }, "reference solution"},
		"no checks":            {func(l *Lab) { l.Checks = nil }, "at least one check"},
		"over session cap":     {func(l *Lab) { l.TimeLimitMinutes = 90 }, "≤ 60"},
		"unknown track":        {func(l *Lab) { l.Track = "gpus" }, "track \"gpus\" must be one of"},
		"no nodes":             {func(l *Lab) { l.Cluster.Nodes = nil }, "cluster.nodes"},
		"product without gpus": {func(l *Lab) { l.Cluster.Nodes[0].GPUs, l.Cluster.Nodes[0].GPUProduct = 0, "NVIDIA-L4" }, "gpus is 0"},
		"bad author":           {func(l *Lab) { l.Authors = []string{"not a user"} }, "GitHub username"},
		"http resource":        {func(l *Lab) { l.Resources = []Resource{{Title: "x", URL: "http://example.com"}} }, "https URL"},
		"all checks hidden":    {func(l *Lab) { l.Checks[0].Hidden = true }, "at least one check must be visible"},
		"check with two kinds": {func(l *Lab) { l.Checks[0].Command = &CommandCheck{Run: "true"} }, "exactly one of kube or command"},
		"bad op":               {func(l *Lab) { l.Checks[0].Kube.Op = "matches" }, "unknown op"},
		"path escapes lab dir": {func(l *Lab) { l.Setup = []string{"../x.yaml"} }, "inside the lab directory"},
		"playground scored":    {func(l *Lab) { l.Format = FormatPlayground }, "playgrounds are not scored"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			l := valid()
			c.mut(l)
			errs := strings.Join(l.Validate(), "\n")
			if !strings.Contains(errs, c.want) {
				t.Fatalf("want error containing %q, got:\n%s", c.want, errs)
			}
		})
	}
}

func TestPoints(t *testing.T) {
	l := valid()
	for d, want := range map[Difficulty]int{Beginner: 100, Intermediate: 200, Advanced: 300} {
		l.Difficulty = d
		if l.Points() != want {
			t.Errorf("%s: got %d want %d", d, l.Points(), want)
		}
	}
}

func TestShippedLabsAreValid(t *testing.T) {
	root := filepath.Join("..", "..", "labs")
	if _, err := os.Stat(root); err != nil {
		t.Skip("labs directory not found")
	}
	labs, err := LoadAll(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(labs) == 0 {
		t.Fatal("no labs loaded")
	}
	// The authoring template must stay valid too, so `make new-lab` starts from a lab that passes.
	tmpl, _ := Load(filepath.Join(root, "_template"))
	if tmpl == nil {
		t.Fatal("labs/_template/lab.yaml could not be read")
	}
	for _, e := range tmpl.Validate() {
		if !strings.HasPrefix(e, "directory name") {
			t.Errorf("template: %s", e)
		}
	}
}

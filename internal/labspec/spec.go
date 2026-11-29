// Package labspec defines the lab.yaml format and validates it, so lab authors get
// every problem in one pass and reviewers only have to judge the content.
package labspec

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"
)

// Format is how a lab is played.
type Format string

const (
	FormatFlow          Format = "flow"           // 10–20 minutes, guided
	FormatScenario      Format = "scenario"       // 20–40 minutes, starts broken
	FormatTimedScenario Format = "timed-scenario" // 30–60 minutes, starts broken
	FormatCapstone      Format = "capstone"       // ties a track together
	FormatPlayground    Format = "playground"     // a cluster to explore: no checks, no score
)

// Difficulty sets how many points a lab is worth on the leaderboard.
type Difficulty string

const (
	Beginner     Difficulty = "beginner"
	Intermediate Difficulty = "intermediate"
	Advanced     Difficulty = "advanced"
)

var difficultyPoints = map[Difficulty]int{Beginner: 100, Intermediate: 200, Advanced: 300}

// Lab is lab.yaml.
type Lab struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	Summary          string     `json:"summary"` // one sentence for cards and search results
	Track            string     `json:"track"`
	Format           Format     `json:"format"`
	Difficulty       Difficulty `json:"difficulty,omitempty"`
	EstimatedMinutes int        `json:"estimatedMinutes"`
	TimeLimitMinutes int        `json:"timeLimitMinutes"`
	Authors          []string   `json:"authors,omitempty"` // GitHub usernames, credited on the lab page
	Goal             string     `json:"goal"`
	InProduction     []string   `json:"inProduction,omitempty"`
	Hints            []string   `json:"hints,omitempty"`
	Resources        []Resource `json:"resources,omitempty"`
	Setup            []string   `json:"setup,omitempty"`    // manifests, applied in order
	Faults           []string   `json:"faults,omitempty"`   // applied after setup
	Solution         []string   `json:"solution,omitempty"` // shell scripts run by lab CI with KUBECONFIG set
	Checks           []Check    `json:"checks,omitempty"`
	Cluster          Cluster    `json:"cluster"`

	Dir string `json:"-"`
}

// Resource is further reading, ideally the official documentation of the project involved.
type Resource struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Cluster describes the learner's session cluster: its nodes and the container logs it serves.
type Cluster struct {
	Nodes []NodeGroup `json:"nodes"`
	Logs  []LogFile   `json:"logs,omitempty"`
}

type NodeGroup struct {
	NamePrefix string            `json:"namePrefix"`
	Count      int               `json:"count"`
	CPU        string            `json:"cpu"`
	Memory     string            `json:"memory"`
	GPUs       int               `json:"gpus,omitempty"`
	GPUProduct string            `json:"gpuProduct,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	Taints     []Taint           `json:"taints,omitempty"`
}

type Taint struct {
	Key    string `json:"key"`
	Value  string `json:"value,omitempty"`
	Effect string `json:"effect"`
}

// LogFile is served as the output of `kubectl logs` for matching containers.
type LogFile struct {
	Namespace  string   `json:"namespace"`
	Containers []string `json:"containers"`
	File       string   `json:"file"`
}

// Check is one declarative grading assertion.
type Check struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Points int    `json:"points"`
	Hidden bool   `json:"hidden,omitempty"`

	// Exactly one of the following.
	Kube    *KubeCheck    `json:"kube,omitempty"`
	Command *CommandCheck `json:"command,omitempty"`
}

// KubeCheck asserts on object state. Selects one object by name or several by
// labelSelector; with several, Match decides whether all or any must pass.
type KubeCheck struct {
	APIVersion    string `json:"apiVersion"`
	Kind          string `json:"kind"`
	Namespace     string `json:"namespace,omitempty"`
	Name          string `json:"name,omitempty"`
	LabelSelector string `json:"labelSelector,omitempty"`
	Match         string `json:"match,omitempty"` // all (default) | any
	// IncludeTerminating counts objects that are being deleted; by default they are
	// ignored so learners are not marked down for old pods still in their grace period.
	IncludeTerminating bool   `json:"includeTerminating,omitempty"`
	MinCount           int    `json:"minCount,omitempty"`
	JSONPath           string `json:"jsonPath"`
	Op                 string `json:"op"` // equals | notEquals | exists | notExists | contains | lte | gte
	Value              string `json:"value,omitempty"`
}

// CommandCheck runs a shell command with KUBECONFIG pointed at the session cluster.
type CommandCheck struct {
	Run            string `json:"run"`
	ExitCode       int    `json:"exitCode"`
	StdoutContains string `json:"stdoutContains,omitempty"`
}

var (
	idRe     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{1,48}[a-z0-9])$`)
	githubRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
)

// Load reads and validates <dir>/lab.yaml.
func Load(dir string) (*Lab, error) {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	b, err := os.ReadFile(filepath.Join(dir, "lab.yaml"))
	if err != nil {
		return nil, err
	}
	var l Lab
	if err := yaml.UnmarshalStrict(b, &l); err != nil {
		return nil, fmt.Errorf("%s/lab.yaml: %w", dir, err)
	}
	l.Dir = dir
	if errs := l.Validate(); len(errs) > 0 {
		return &l, fmt.Errorf("%s/lab.yaml is invalid:\n  - %s", dir, strings.Join(errs, "\n  - "))
	}
	return &l, nil
}

// LoadAll loads every lab under root (one directory per lab). Directories whose
// name starts with "_" (such as the authoring template) are skipped.
func LoadAll(root string) ([]*Lab, error) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var labs []*Lab
	var problems []string
	seen := map[string]bool{}
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, e.Name(), "lab.yaml")); err != nil {
			continue
		}
		l, err := Load(filepath.Join(root, e.Name()))
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if seen[l.ID] {
			problems = append(problems, "duplicate lab id "+l.ID)
		}
		seen[l.ID] = true
		labs = append(labs, l)
	}
	sort.Slice(labs, func(i, j int) bool {
		if labs[i].Track != labs[j].Track {
			return labs[i].Track < labs[j].Track
		}
		if labs[i].Difficulty != labs[j].Difficulty {
			return difficultyPoints[labs[i].Difficulty] < difficultyPoints[labs[j].Difficulty]
		}
		return labs[i].Title < labs[j].Title
	})
	if len(problems) > 0 {
		return labs, fmt.Errorf("%s", strings.Join(problems, "\n"))
	}
	return labs, nil
}

// IsPlayground reports whether the lab is a free-form cluster with no grading.
func (l *Lab) IsPlayground() bool { return l.Format == FormatPlayground }

// StartsBroken reports whether the lab begins with a fault to fix.
func (l *Lab) StartsBroken() bool {
	return l.Format == FormatScenario || l.Format == FormatTimedScenario
}

// Points is what the lab is worth on the leaderboard at full score.
func (l *Lab) Points() int { return difficultyPoints[l.Difficulty] }

// TotalPoints is the maximum grading score (the sum of check points).
func (l *Lab) TotalPoints() int {
	t := 0
	for _, c := range l.Checks {
		t += c.Points
	}
	return t
}

// GPUs is the number of GPUs across the lab's nodes.
func (l *Lab) GPUs() int {
	n := 0
	for _, g := range l.Cluster.Nodes {
		n += g.GPUs * g.Count
	}
	return n
}

// Path resolves a file declared in lab.yaml.
func (l *Lab) Path(rel string) string { return filepath.Join(l.Dir, rel) }

// Validate returns every problem found, so authors can fix them in one pass.
func (l *Lab) Validate() []string {
	var p []string
	add := func(f string, a ...any) { p = append(p, fmt.Sprintf(f, a...)) }

	if !idRe.MatchString(l.ID) {
		add("id %q must be 3–50 chars of a-z, 0-9 and '-'", l.ID)
	}
	if l.Dir != "" && filepath.Base(l.Dir) != l.ID {
		add("directory name %q must equal id %q", filepath.Base(l.Dir), l.ID)
	}
	if strings.TrimSpace(l.Title) == "" {
		add("title is required")
	}
	if s := strings.TrimSpace(l.Summary); s == "" || len(s) > 160 || strings.Contains(s, "\n") {
		add("summary is required: one sentence of at most 160 characters")
	}
	if _, ok := LookupTrack(l.Track); !ok {
		ids := make([]string, len(Tracks))
		for i, t := range Tracks {
			ids[i] = t.ID
		}
		add("track %q must be one of %s", l.Track, strings.Join(ids, ", "))
	}
	switch l.Format {
	case FormatFlow, FormatScenario, FormatTimedScenario, FormatCapstone, FormatPlayground:
	default:
		add("format must be flow, scenario, timed-scenario, capstone or playground")
	}
	if l.IsPlayground() {
		if l.Difficulty != "" {
			add("playgrounds are not scored: remove difficulty")
		}
		if len(l.Checks) > 0 || len(l.Solution) > 0 || len(l.Faults) > 0 {
			add("playgrounds have no checks, faults or solution")
		}
	} else {
		if _, ok := difficultyPoints[l.Difficulty]; !ok {
			add("difficulty must be beginner, intermediate or advanced")
		}
		if len(l.InProduction) != 3 {
			add("inProduction must have exactly 3 lines (has %d)", len(l.InProduction))
		}
		if len(l.Setup) == 0 {
			add("setup must list at least one manifest")
		}
		if len(l.Solution) == 0 {
			add("solution must list at least one script: every lab has a reference solution that CI runs")
		}
		if l.StartsBroken() && len(l.Faults) == 0 {
			add("scenario labs start broken: faults must list at least one manifest")
		}
		if len(l.Checks) == 0 {
			add("at least one check is required")
		}
	}
	if l.EstimatedMinutes < 5 || l.EstimatedMinutes > 60 {
		add("estimatedMinutes must be 5–60")
	}
	if l.TimeLimitMinutes < l.EstimatedMinutes || l.TimeLimitMinutes > 60 {
		add("timeLimitMinutes must be ≥ estimatedMinutes and ≤ 60 (the platform session cap)")
	}
	if strings.TrimSpace(l.Goal) == "" {
		add("goal is required")
	}
	for _, a := range l.Authors {
		if !githubRe.MatchString(a) {
			add("authors: %q is not a GitHub username", a)
		}
	}
	for i, r := range l.Resources {
		u, err := url.Parse(r.URL)
		if strings.TrimSpace(r.Title) == "" || err != nil || u.Scheme != "https" || u.Host == "" {
			add("resources[%d] needs a title and an https URL", i)
		}
	}
	if len(l.Cluster.Nodes) == 0 {
		add("cluster.nodes must declare at least one node group")
	}
	for i, g := range l.Cluster.Nodes {
		if g.NamePrefix == "" || g.Count < 1 || g.Count > 200 || g.CPU == "" || g.Memory == "" || g.GPUs < 0 {
			add("cluster.nodes[%d] needs namePrefix, count 1–200, cpu and memory", i)
		}
		if g.GPUProduct != "" && g.GPUs == 0 {
			add("cluster.nodes[%d]: gpuProduct is set but gpus is 0", i)
		}
	}
	files := append(append(append([]string{}, l.Setup...), l.Faults...), l.Solution...)
	for _, lg := range l.Cluster.Logs {
		files = append(files, lg.File)
		if lg.Namespace == "" || len(lg.Containers) == 0 {
			add("cluster.logs entries need namespace and containers")
		}
	}
	for _, f := range files {
		if filepath.IsAbs(f) || strings.Contains(f, "..") {
			add("path %q must be relative and inside the lab directory", f)
		} else if l.Dir != "" {
			if _, err := os.Stat(filepath.Join(l.Dir, f)); err != nil {
				add("file %q not found", f)
			}
		}
	}
	p = append(p, validateChecks(l.Checks)...)
	return p
}

func validateChecks(checks []Check) []string {
	var p []string
	add := func(f string, a ...any) { p = append(p, fmt.Sprintf(f, a...)) }
	ids := map[string]bool{}
	visible := 0
	for i, c := range checks {
		where := fmt.Sprintf("checks[%d] (%s)", i, c.ID)
		if c.ID == "" || ids[c.ID] {
			add("%s: id must be set and unique", where)
		}
		ids[c.ID] = true
		if c.Title == "" {
			add("%s: title is required", where)
		}
		if c.Points <= 0 {
			add("%s: points must be > 0", where)
		}
		if !c.Hidden {
			visible++
		}
		n := 0
		if k := c.Kube; k != nil {
			n++
			if k.APIVersion == "" || k.Kind == "" || k.JSONPath == "" {
				add("%s: kube check needs apiVersion, kind and jsonPath", where)
			}
			if (k.Name == "") == (k.LabelSelector == "") && k.Kind != "Node" {
				add("%s: kube check needs exactly one of name or labelSelector", where)
			}
			switch k.Op {
			case "equals", "notEquals", "contains", "lte", "gte":
				if k.Value == "" {
					add("%s: op %s needs a value", where, k.Op)
				}
			case "exists", "notExists":
			default:
				add("%s: unknown op %q", where, k.Op)
			}
			if k.Match != "" && k.Match != "all" && k.Match != "any" {
				add("%s: match must be all or any", where)
			}
		}
		if c.Command != nil {
			n++
			if strings.TrimSpace(c.Command.Run) == "" {
				add("%s: command.run is empty", where)
			}
		}
		if n != 1 {
			add("%s: exactly one of kube or command must be set", where)
		}
	}
	if len(checks) > 0 && visible == 0 {
		add("at least one check must be visible")
	}
	return p
}

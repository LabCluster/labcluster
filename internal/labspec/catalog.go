package labspec

import "strings"

// Track groups labs into a learning path.
type Track struct {
	ID    string
	Title string
	Blurb string
}

var Tracks = []Track{
	{"0-foundations", "Foundations", "Pods, Deployments, Services and the kubectl habits every later lab builds on."},
	{"1-kubernetes-internals", "Kubernetes internals", "How the API server, scheduler and controllers decide, and how to debug them when they do not."},
	{"2-gpu-scheduling", "GPU infrastructure & scheduling", "Requesting, sharing and queueing GPUs: device plugins, MIG, time-slicing, DRA, Kueue, Volcano."},
	{"3-serving-inference", "Serving & inference", "Running model servers such as vLLM on Kubernetes: rollout, autoscaling and routing."},
	{"4-observability", "Observability", "The GPU and inference metrics that matter, and how to read them."},
	{"5-platform", "Platform & cost", "Quotas, multi-tenancy and keeping a shared cluster fair and affordable."},
	{"6-security", "Security", "Isolation, Pod Security, RBAC, secrets and supply chain for AI workloads."},
	{"7-distributed", "Distributed workloads", "Multi-node training and batch jobs: gangs, queues and failure handling."},
}

func LookupTrack(id string) (Track, bool) {
	for _, t := range Tracks {
		if t.ID == id {
			return t, true
		}
	}
	return Track{}, false
}

// Catalog is the loaded set of labs.
type Catalog struct {
	Labs    []*Lab
	Authors map[string]*Author // lower-case login -> profile from labs/_authors
	byID    map[string]*Lab
}

func NewCatalog(labs []*Lab) *Catalog {
	c := &Catalog{Labs: labs, Authors: map[string]*Author{}, byID: map[string]*Lab{}}
	for _, l := range labs {
		c.byID[l.ID] = l
	}
	return c
}

func (c *Catalog) Get(id string) (*Lab, bool) { l, ok := c.byID[id]; return l, ok }

// LabsBy returns every lab and playground that credits login, in catalogue order.
func (c *Catalog) LabsBy(login string) []*Lab {
	var out []*Lab
	for _, l := range c.Labs {
		for _, a := range l.Authors {
			if strings.EqualFold(a, login) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

// Author returns login's profile, if they wrote one.
func (c *Catalog) Author(login string) (*Author, bool) {
	a, ok := c.Authors[strings.ToLower(login)]
	return a, ok
}

// Scored returns the labs that count towards the leaderboard (everything but playgrounds),
// in track order; with a track id, only that track.
func (c *Catalog) Scored(track string) []*Lab {
	var out []*Lab
	for _, l := range c.Labs {
		if !l.IsPlayground() && (track == "" || l.Track == track) {
			out = append(out, l)
		}
	}
	return out
}

// Playgrounds returns the free-form clusters.
func (c *Catalog) Playgrounds() []*Lab {
	var out []*Lab
	for _, l := range c.Labs {
		if l.IsPlayground() {
			out = append(out, l)
		}
	}
	return out
}

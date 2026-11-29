// Package v1alpha1 is the LabSession API: one object per learner session, created by
// the web app and reconciled by the session controller.
package v1alpha1

import (
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/labcluster/labcluster/internal/grader"
)

var GVR = schema.GroupVersionResource{Group: "labcluster.dev", Version: "v1alpha1", Resource: "labsessions"}

const (
	APIVersion = "labcluster.dev/v1alpha1"
	Kind       = "LabSession"
	Finalizer  = "labcluster.dev/teardown"
)

type Phase string

const (
	PhasePending      Phase = "Pending"
	PhaseProvisioning Phase = "Provisioning"
	PhaseReady        Phase = "Ready"
	PhaseFinished     Phase = "Finished"
	PhaseExpired      Phase = "Expired"
	PhaseFailed       Phase = "Failed"
	PhaseInterrupted  Phase = "Interrupted"
)

func (p Phase) Terminal() bool {
	return p == PhaseFinished || p == PhaseExpired || p == PhaseFailed || p == PhaseInterrupted
}

type LabSessionSpec struct {
	Lab              string `json:"lab"`
	User             string `json:"user"`
	UserID           string `json:"userID"`
	TimeLimitMinutes int    `json:"timeLimitMinutes"`
	GraceMinutes     int    `json:"graceMinutes"`
	// GradeRequests is incremented by the web app to ask for a grade.
	GradeRequests int `json:"gradeRequests,omitempty"`
	// Finish ends the session: final grade, then teardown.
	Finish bool `json:"finish,omitempty"`
}

type Step struct {
	Name       string       `json:"name"`
	State      string       `json:"state"` // pending | running | done | failed
	StartedAt  *metav1.Time `json:"startedAt,omitempty"`
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`
	Message    string       `json:"message,omitempty"`
}

type LabSessionStatus struct {
	Phase                 Phase          `json:"phase,omitempty"`
	Message               string         `json:"message,omitempty"`
	Namespace             string         `json:"namespace,omitempty"`
	Provider              string         `json:"provider,omitempty"`
	Steps                 []Step         `json:"steps,omitempty"`
	ReadyAt               *metav1.Time   `json:"readyAt,omitempty"`
	ExpiresAt             *metav1.Time   `json:"expiresAt,omitempty"`
	EndedAt               *metav1.Time   `json:"endedAt,omitempty"`
	ProvisionSeconds      string         `json:"provisionSeconds,omitempty"`
	Terminal              string         `json:"terminal,omitempty"` // proxy upstream
	ObservedGradeRequests int            `json:"observedGradeRequests,omitempty"`
	Grade                 *grader.Result `json:"grade,omitempty"`
	TornDown              bool           `json:"tornDown,omitempty"`
}

type LabSession struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              LabSessionSpec   `json:"spec"`
	Status            LabSessionStatus `json:"status,omitempty"`
}

func FromUnstructured(u *unstructured.Unstructured) (*LabSession, error) {
	var ls LabSession
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &ls); err != nil {
		return nil, fmt.Errorf("decode LabSession %s: %w", u.GetName(), err)
	}
	return &ls, nil
}

func ToUnstructured(ls *LabSession) (*unstructured.Unstructured, error) {
	ls.APIVersion, ls.Kind = APIVersion, Kind
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(ls)
	if err != nil {
		return nil, err
	}
	return &unstructured.Unstructured{Object: m}, nil
}

package registration

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"testing"
	"urca/internal/domain"
	"urca/internal/ports"
)

type peer struct{}

func (p peer) Qualification() ports.Qualification {
	return ports.Qualification{Reference: "qualification-family", Effects: domain.Object{"observe_target": true}, NativeIdentity: domain.Object{"verification": "unverified"}}
}
func (p peer) Observe(ctx context.Context, r ports.Observation) (ports.Result, error) {
	if e := ctx.Err(); e != nil {
		return ports.Result{Execution: "not_started", Effects: "none"}, e
	}
	return ports.Result{Execution: "completed", Effects: "occurred", Facts: domain.Object{"source": domain.Object{"realization_ref": "implementation-family", "provider_ref": "fixture"}}, Raw: []byte("original contributor 🙂 漢字")}, nil
}
func TestRegistration_Observe_BindsInstanceAndPreservesOriginalProducer(t *testing.T) {
	a := New("registered-instance", peer{})
	result, e := a.Observe(context.Background(), ports.Observation{Context: domain.Object{"project_ref": "project-a"}})
	if e != nil || domain.Map(result.Facts, "source")["realization_ref"] != "registered-instance" {
		t.Fatalf("registration identity lost: %+v %v", result, e)
	}
	value, e := domain.Decode(result.Raw)
	if e != nil {
		t.Fatal(e)
	}
	if domain.Map(value, "original_source")["realization_ref"] != "implementation-family" {
		t.Fatal("original producer relabeled")
	}
	raw, _ := base64.StdEncoding.DecodeString(domain.Text(value, "original_capsule_base64"))
	if string(raw) != "original contributor 🙂 漢字" || value["original_capsule_sha256"] != fmt.Sprintf("%x", sha256.Sum256([]byte("original contributor 🙂 漢字"))) {
		t.Fatal("original contributor bytes changed")
	}
	q := a.Qualification()
	q.Effects["observe_target"] = false
	if a.Qualification().Effects["observe_target"] != true {
		t.Fatal("qualification aliases caller state")
	}
}

type incompletePeer struct{ peer }

func (incompletePeer) Observe(ctx context.Context, _ ports.Observation) (ports.Result, error) {
	if err := ctx.Err(); err != nil {
		return ports.Result{}, err
	}
	return ports.Result{Execution: "completed", Effects: "occurred", Facts: domain.Object{"state": "paused"}}, nil
}
func TestRegistration_Observe_RejectsMissingProducer(t *testing.T) {
	result, err := New("registered-instance", incompletePeer{}).Observe(context.Background(), ports.Observation{})
	if err == nil || err.Error() != "provider_result_invalid" || result.Execution != "completed" || result.Effects != "occurred" || result.Facts != nil {
		t.Fatal("missing producer accepted", result, err)
	}
}

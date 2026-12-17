package v1alpha1_test

import (
	"strings"
	"testing"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
	typed "github.com/gpupaas-ai/gpupaas-go/clientset/typed/v1alpha1"
	"github.com/gpupaas-ai/gpupaas-go/mock/bmapi"
)

func runningBM(t *testing.T, bms typed.BareMetalInterface, name string) *apiv1.BareMetal {
	t.Helper()
	ctx := waitCtx(t)
	if _, err := bms.Create(ctx, newBM(name), gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	got, err := typed.WaitForBareMetal(ctx, bms, name, bmWait(typed.BareMetalRunning, 2, false))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestBareMetalDeployedConfigIsTheSpecOfTheLastGoodRun(t *testing.T) {
	srv, cs := newBMFixture(t, bmapi.Options{})
	bms := cs.V1alpha1().Workspaces(testProject).BareMetals("ws")
	ctx := waitCtx(t)
	running := runningBM(t, bms, "b1")

	dc, err := bms.DeployedConfig(ctx, "b1")
	if err != nil || dc == nil {
		t.Fatalf("deployed config: %v %v", dc, err)
	}
	if dc.Spec.Image != running.Spec.Image || dc.Spec.SSHKey != "key1" || dc.DeployedAt.IsZero() {
		t.Fatalf("deployed: %#v", dc)
	}
	if dc.Spec.UserPassword != "" || dc.Spec.ComputeInstanceID != "" {
		t.Fatalf("write-only or platform-set field came back: %#v", dc.Spec)
	}

	// A good update is deployed at once.
	upd := running.DeepCopyObject().(*apiv1.BareMetal)
	upd.Spec.SecurityGroup = "sg1"
	if _, err := bms.Update(ctx, upd, gpupaas.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if dc, err = bms.DeployedConfig(ctx, "b1"); err != nil || dc.Spec.SecurityGroup != "sg1" {
		t.Fatalf("after good update: %v %#v", err, dc)
	}
	var asked bool
	for _, r := range srv.Requests() {
		if strings.HasSuffix(r, "/baremetals/b1?include_deployed_config=true") {
			asked = true
		}
	}
	if !asked {
		t.Fatalf("requests: %v", srv.Requests())
	}
}

func TestBareMetalDeployedConfigKeepsTheOldSpecAfterAFailedChange(t *testing.T) {
	fail := true
	srv, cs := newBMFixture(t, bmapi.Options{})
	srv.FailUpdate = func(string) string {
		if fail {
			return "boom"
		}
		return ""
	}
	bms := cs.V1alpha1().Workspaces(testProject).BareMetals("ws")
	ctx := waitCtx(t)
	running := runningBM(t, bms, "b1")

	upd := running.DeepCopyObject().(*apiv1.BareMetal)
	upd.Spec.SecurityGroup = "sg1"
	got, err := bms.Update(ctx, upd, gpupaas.UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// The requested spec holds the new group and the run failed ...
	if got.Spec.SecurityGroup != "sg1" || got.Status.Phase() != apiv1.BareMetalPhaseFailed {
		t.Fatalf("after failed update: sg=%q phase=%q", got.Spec.SecurityGroup, got.Status.Phase())
	}
	if again, _ := bms.Get(ctx, "b1", gpupaas.GetOptions{}); again.Spec.SecurityGroup != "sg1" {
		t.Fatalf("get: %#v", again.Spec)
	}
	// ... while the deployed spec still has none.
	dc, err := bms.DeployedConfig(ctx, "b1")
	if err != nil || dc == nil || dc.Spec.SecurityGroup != "" {
		t.Fatalf("deployed after failed update: %v %#v", err, dc)
	}

	// A retry that works deploys the requested spec and the machine runs again.
	fail = false
	got, err = bms.Update(ctx, upd, gpupaas.UpdateOptions{})
	if err != nil || got.Status.Phase() != apiv1.BareMetalPhaseRunning {
		t.Fatalf("retry: %v %#v", err, got)
	}
	if dc, err = bms.DeployedConfig(ctx, "b1"); err != nil || dc.Spec.SecurityGroup != "sg1" {
		t.Fatalf("deployed after retry: %v %#v", err, dc)
	}
}

func TestBareMetalDeployedConfigIsNilWhenNothingWasDeployed(t *testing.T) {
	srv, cs := newBMFixture(t, bmapi.Options{})
	srv.FailProvision = func(string) string { return "no machine" }
	bms := cs.V1alpha1().Workspaces(testProject).BareMetals("ws")
	ctx := waitCtx(t)
	if _, err := bms.Create(ctx, newBM("b1"), gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := typed.WaitForBareMetal(ctx, bms, "b1", bmWait(func(o *apiv1.BareMetal) (bool, error) { return o.Status.Phase() == apiv1.BareMetalPhaseFailed, nil }, 1, false)); err != nil {
		t.Fatal(err)
	}
	if dc, err := bms.DeployedConfig(ctx, "b1"); err != nil || dc != nil {
		t.Fatalf("failed create: %v %#v", err, dc)
	}
}

func TestBareMetalDeployedConfigErrors(t *testing.T) {
	_, cs := newBMFixture(t, bmapi.Options{})
	bms := cs.V1alpha1().Workspaces(testProject).BareMetals("ws")
	ctx := waitCtx(t)
	if _, err := bms.DeployedConfig(ctx, ""); err == nil {
		t.Fatal("empty name accepted")
	}
	if _, err := bms.DeployedConfig(ctx, "missing"); !gpupaas.IsNotFound(err) {
		t.Fatalf("missing bare metal: %v", err)
	}
}

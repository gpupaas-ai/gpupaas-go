package v1alpha1_test

import (
	"strings"
	"testing"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
	typed "github.com/gpupaas-ai/gpupaas-go/clientset/typed/v1alpha1"
	"github.com/gpupaas-ai/gpupaas-go/mock/vmapi"
)

func runningVM(t *testing.T, srv *vmapi.Server, vms typed.VMInstanceInterface, name string) *apiv1.VMInstance {
	t.Helper()
	ctx := waitCtx(t)
	if _, err := vms.Create(ctx, newVM(name), gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	got, err := typed.WaitForVMInstance(ctx, vms, name, vmWait(typed.VMInstanceRunning, 2, false))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestVMDeployedConfigIsTheSpecOfTheLastGoodRun(t *testing.T) {
	srv, cs := newVMFixture(t, vmapi.Options{})
	vms := cs.V1alpha1().Workspaces(testProject).VMInstances("ws")
	ctx := waitCtx(t)
	running := runningVM(t, srv, vms, "v1")

	dc, err := vms.DeployedConfig(ctx, "v1")
	if err != nil || dc == nil {
		t.Fatalf("deployed config: %v %v", dc, err)
	}
	if dc.Spec.Image != "ubuntu-24" || dc.Spec.CPUCount != "3" || dc.Spec.SSHKey != "key1" || dc.DeployedAt.IsZero() {
		t.Fatalf("deployed: %#v", dc)
	}
	if dc.Spec.GuestPassword != "" {
		t.Fatal("a write-only field came back")
	}

	// A good update is deployed at once.
	upd := running.DeepCopyObject().(*apiv1.VMInstance)
	upd.Spec.SecurityGroup = "sg1"
	if _, err := vms.Update(ctx, upd, gpupaas.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if dc, err = vms.DeployedConfig(ctx, "v1"); err != nil || dc.Spec.SecurityGroup != "sg1" {
		t.Fatalf("after good update: %v %#v", err, dc)
	}
	// It asked for the option on the VM route and nothing else.
	var asked bool
	for _, r := range srv.Requests() {
		if strings.HasSuffix(r, "/virtualmachines/v1?include_deployed_config=true") {
			asked = true
		}
	}
	if !asked {
		t.Fatalf("requests: %v", srv.Requests())
	}
}

func TestVMDeployedConfigKeepsTheOldSpecAfterAFailedChange(t *testing.T) {
	fail := true
	srv, cs := newVMFixture(t, vmapi.Options{})
	srv.FailUpdate = func(string) string {
		if fail {
			return "boom"
		}
		return ""
	}
	vms := cs.V1alpha1().Workspaces(testProject).VMInstances("ws")
	ctx := waitCtx(t)
	running := runningVM(t, srv, vms, "v1")

	upd := running.DeepCopyObject().(*apiv1.VMInstance)
	upd.Spec.BootDiskSize = 25
	got, err := vms.Update(ctx, upd, gpupaas.UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// The requested spec holds the new size and the run failed ...
	if got.Spec.BootDiskSize != 25 || got.Status.Phase() != apiv1.VMPhaseFailed {
		t.Fatalf("after failed update: size=%d phase=%q", got.Spec.BootDiskSize, got.Status.Phase())
	}
	if again, _ := vms.Get(ctx, "v1", gpupaas.GetOptions{}); again.Spec.BootDiskSize != 25 {
		t.Fatalf("get: %#v", again.Spec)
	}
	// ... while the deployed spec still has the old one.
	dc, err := vms.DeployedConfig(ctx, "v1")
	if err != nil || dc == nil || dc.Spec.BootDiskSize == 25 {
		t.Fatalf("deployed after failed update: %v %#v", err, dc)
	}

	// A retry that works deploys the requested spec and the VM runs again.
	fail = false
	got, err = vms.Update(ctx, upd, gpupaas.UpdateOptions{})
	if err != nil || !got.Status.Running() {
		t.Fatalf("retry: %v %#v", err, got)
	}
	if dc, err = vms.DeployedConfig(ctx, "v1"); err != nil || dc.Spec.BootDiskSize != 25 {
		t.Fatalf("deployed after retry: %v %#v", err, dc)
	}
}

func TestVMDeployedConfigIsNilWhenNothingWasDeployed(t *testing.T) {
	srv, cs := newVMFixture(t, vmapi.Options{})
	srv.FailProvision = func(string) string { return "no machine" }
	vms := cs.V1alpha1().Workspaces(testProject).VMInstances("ws")
	ctx := waitCtx(t)
	if _, err := vms.Create(ctx, newVM("v1"), gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := typed.WaitForVMInstance(ctx, vms, "v1", vmWait(func(o *apiv1.VMInstance) (bool, error) { return o.Status.Phase() == apiv1.VMPhaseFailed, nil }, 1, false)); err != nil {
		t.Fatal(err)
	}
	if dc, err := vms.DeployedConfig(ctx, "v1"); err != nil || dc != nil {
		t.Fatalf("failed create: %v %#v", err, dc)
	}
}

func TestVMDeployedConfigErrors(t *testing.T) {
	_, cs := newVMFixture(t, vmapi.Options{})
	vms := cs.V1alpha1().Workspaces(testProject).VMInstances("ws")
	ctx := waitCtx(t)
	if _, err := vms.DeployedConfig(ctx, ""); err == nil {
		t.Fatal("empty name accepted")
	}
	if _, err := vms.DeployedConfig(ctx, "missing"); !gpupaas.IsNotFound(err) {
		t.Fatalf("missing VM: %v", err)
	}
}

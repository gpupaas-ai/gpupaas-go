package v1alpha1_test

import (
	"testing"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
)

// RC-57864: the cluster-level extra cloud-init is sent on create and read back unchanged.
func TestMKSClusterExtraCloudInitRoundTrip(t *testing.T) {
	clusters := poolVersionFixture(t)
	ctx := waitCtx(t)
	const script = "#cloud-config\nruncmd:\n  - echo hello\n"

	obj := oneNodeCluster("c1")
	obj.Spec.ExtraCloudInit = script
	if _, err := clusters.Create(ctx, obj, gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	cur := waitRunning(t, clusters)
	if cur.Spec.ExtraCloudInit != script {
		t.Fatalf("ExtraCloudInit after create = %q, want %q", cur.Spec.ExtraCloudInit, script)
	}
	if _, ok := cur.Spec.Extra["extraCloudInit"]; ok {
		t.Fatal("extraCloudInit must not land in Extra")
	}
}

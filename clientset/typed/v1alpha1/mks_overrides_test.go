package v1alpha1_test

import (
	"testing"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
)

// The kubelet arguments and the control-plane component overrides are sent on create and read back unchanged.
func TestMKSClusterKubeletAndComponentOverridesRoundTrip(t *testing.T) {
	clusters := poolVersionFixture(t)
	ctx := waitCtx(t)

	obj := oneNodeCluster("c1")
	obj.Spec.Kubelet = &apiv1.MKSKubelet{ExtraArgs: map[string]string{"maxpods": "100"}}
	obj.Spec.ControlPlane.ComponentOverrides = &apiv1.MKSComponentOverrides{
		KubeAPIServer: &apiv1.MKSComponentOverride{
			ExtraArgs:    map[string]string{"audit-log-maxage": "7"},
			ExtraVolumes: "- Volume:\n    - /etc/host/add",
		},
	}
	if _, err := clusters.Create(ctx, obj, gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	cur := waitRunning(t, clusters)
	if cur.Spec.Kubelet == nil || cur.Spec.Kubelet.ExtraArgs["maxpods"] != "100" {
		t.Fatalf("kubelet after create = %+v", cur.Spec.Kubelet)
	}
	co := cur.Spec.ControlPlane.ComponentOverrides
	if co == nil || co.KubeAPIServer == nil || co.KubeAPIServer.ExtraArgs["audit-log-maxage"] != "7" || co.KubeAPIServer.ExtraVolumes != "- Volume:\n    - /etc/host/add" {
		t.Fatalf("componentOverrides after create = %+v", co)
	}
	if _, ok := cur.Spec.Extra["kubelet"]; ok {
		t.Fatal("kubelet must not land in Extra")
	}
}

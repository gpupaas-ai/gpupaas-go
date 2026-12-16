package v1alpha1

import (
	"encoding/json"
	"testing"
)

// The kubelet arguments and the control-plane component overrides are modeled fields, not leftovers in Extra.
func TestMKSClusterKubeletAndComponentOverridesRoundTrip(t *testing.T) {
	dedicated := false
	in := MKSClusterSpec{
		Kubelet: &MKSKubelet{ExtraArgs: map[string]string{"maxpods": "100"}},
		ControlPlane: &MKSNodeGroup{Dedicated: &dedicated, ComponentOverrides: &MKSComponentOverrides{
			KubeAPIServer: &MKSComponentOverride{
				ExtraArgs:         map[string]string{"audit-log-maxage": "7"},
				ExtraVolumes:      "- Volume:\n    - /etc/host/add",
				ExtraVolumeMounts: "- Volume:\n    - /etc/host/add",
			},
			KubeScheduler: &MKSComponentOverride{ExtraArgs: map[string]string{"v": "2"}},
		}},
	}
	out, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	_ = json.Unmarshal(out, &top)
	if _, ok := top["kubelet"]; !ok {
		t.Fatalf("kubelet missing from %s", out)
	}
	var cp map[string]json.RawMessage
	_ = json.Unmarshal(top["controlPlane"], &cp)
	var co map[string]json.RawMessage
	if err := json.Unmarshal(cp["componentOverrides"], &co); err != nil {
		t.Fatalf("componentOverrides missing from %s", top["controlPlane"])
	}
	if _, ok := co["kubeApiserver"]; !ok {
		t.Fatalf("kubeApiserver missing from %s", cp["componentOverrides"])
	}
	if _, ok := co["kubeControllerManager"]; ok {
		t.Fatal("an unset component must be omitted")
	}

	var back MKSClusterSpec
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if back.Kubelet == nil || back.Kubelet.ExtraArgs["maxpods"] != "100" {
		t.Fatalf("kubelet = %+v", back.Kubelet)
	}
	api := back.ControlPlane.ComponentOverrides.KubeAPIServer
	if api == nil || api.ExtraArgs["audit-log-maxage"] != "7" || api.ExtraVolumes != in.ControlPlane.ComponentOverrides.KubeAPIServer.ExtraVolumes {
		t.Fatalf("kubeApiserver = %+v", api)
	}
	if back.ControlPlane.Dedicated == nil || *back.ControlPlane.Dedicated {
		t.Fatalf("dedicated=false must survive the round trip: %+v", back.ControlPlane.Dedicated)
	}
	if _, ok := back.ControlPlane.Extra["dedicated"]; ok {
		t.Fatal("dedicated must not land in Extra")
	}
	if _, ok := back.Extra["kubelet"]; ok {
		t.Fatal("kubelet must not land in Extra")
	}
	if _, ok := back.ControlPlane.Extra["componentOverrides"]; ok {
		t.Fatal("componentOverrides must not land in Extra")
	}

	// Unset is not written.
	out, _ = json.Marshal(MKSClusterSpec{ControlPlane: &MKSNodeGroup{}})
	top = nil
	_ = json.Unmarshal(out, &top)
	if _, ok := top["kubelet"]; ok {
		t.Fatalf("empty kubelet must be omitted: %s", out)
	}
}

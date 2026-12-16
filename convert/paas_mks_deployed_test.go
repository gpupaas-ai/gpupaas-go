package convert

import (
	"encoding/json"
	"testing"
)

// The shape is the one the live controller answers for GET .../clusters/{c}/deployedconfig.
const liveDeployedConfig = `{"deployedConfig":{"apiVersion":"paas.k8smgmt.io/v3","kind":"Cluster",
"metadata":{"name":"c1","project":"p1","workspace":"ws1"},
"spec":{"kubernetesVersion":"v1.37.0","location":"dc1","profile":{"name":"prof"},
"controlPlane":{"name":"control-plane","scaling":{"mode":"manual","count":1}},
"workerPools":[{"name":"wk","scaling":{"mode":"manual","count":1}}]}},
"inSync":false,"operationId":"op-1","operationType":"deploy","deployedAt":"2026-12-04T13:03:42Z"}`

func TestFromMKSDeployedConfig(t *testing.T) {
	var in MKSDeployedConfigObject
	if err := json.Unmarshal([]byte(liveDeployedConfig), &in); err != nil {
		t.Fatal(err)
	}
	out := FromMKSDeployedConfig(&in, "p1", "ws1")
	if out.InSync || out.OperationID != "op-1" || out.OperationType != "deploy" || out.DeployedAt.Format("2006-01-02T15:04:05Z") != "2026-12-04T13:03:42Z" {
		t.Fatalf("answer: %#v", out)
	}
	if out.Config == nil || out.Config.Metadata.Name != "c1" || len(out.Config.Spec.WorkerPools) != 1 || out.Config.Spec.WorkerPools[0].Scaling.Count != 1 {
		t.Fatalf("config: %#v", out.Config)
	}
}

func TestFromMKSDeployedConfigWithNothingDeployed(t *testing.T) {
	var in MKSDeployedConfigObject
	if err := json.Unmarshal([]byte(`{"inSync":false}`), &in); err != nil {
		t.Fatal(err)
	}
	if out := FromMKSDeployedConfig(&in, "p1", ""); out.Config != nil || out.InSync || !out.DeployedAt.IsZero() {
		t.Fatalf("nothing deployed: %#v", out)
	}
}

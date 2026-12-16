package v1alpha1_test

import (
	"context"
	"testing"
	"time"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
	typed "github.com/gpupaas-ai/gpupaas-go/clientset/typed/v1alpha1"
	"github.com/gpupaas-ai/gpupaas-go/mock/clusterapi"
)

func workerCount(c *apiv1.MKSCluster, name string) int32 {
	for _, p := range c.Spec.WorkerPools {
		if p.Name == name && p.Scaling != nil {
			return p.Scaling.Count
		}
	}
	return -1
}

// inSyncSoon polls until the deployed config is in sync: a worker pool write never leaves RUNNING, so the cluster
// phase cannot say when it has finished.
func inSyncSoon(t *testing.T, ctx context.Context, clusters typed.MKSClusterInterface, name string) *apiv1.MKSDeployedConfig {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		dc, err := clusters.DeployedConfig(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if dc.InSync || time.Now().After(deadline) {
			return dc
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestMKSDeployedConfigOfAFinishedClusterIsInSync(t *testing.T) {
	_, _, clusters, ctx := runningMKS(t, "c1", clusterapi.Options{})
	dc, err := clusters.DeployedConfig(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if !dc.InSync || dc.Config == nil || dc.Config.Metadata.Name != "c1" || dc.OperationType != "deploy" || dc.OperationID == "" || dc.DeployedAt.IsZero() {
		t.Fatalf("deployed config: %#v", dc)
	}
	got, err := clusters.Get(ctx, "c1", gpupaas.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if dc.Config.Spec.KubernetesVersion != got.Spec.KubernetesVersion || dc.Config.Spec.ControlPlane.SKUName != got.Spec.ControlPlane.SKUName {
		t.Fatalf("deployed %#v, requested %#v", dc.Config.Spec, got.Spec)
	}
}

// While a write runs, Get already returns the requested spec and the deployed config still has the old one.
func TestMKSDeployedConfigLagsBehindARunningWrite(t *testing.T) {
	_, _, clusters, ctx := runningMKS(t, "c1", clusterapi.Options{})
	if _, err := clusters.AddNodePool(ctx, "c1", pool("pool-a", 2)); err != nil {
		t.Fatal(err)
	}
	got, err := clusters.Get(ctx, "c1", gpupaas.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if workerCount(got, "pool-a") != 2 {
		t.Fatalf("requested spec lacks the pool: %#v", got.Spec.WorkerPools)
	}
	dc, err := clusters.DeployedConfig(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if dc.InSync || dc.Config == nil || workerCount(dc.Config, "pool-a") != -1 {
		t.Fatalf("a running write must not be deployed yet: inSync=%v pools=%#v", dc.InSync, dc.Config.Spec.WorkerPools)
	}
	dc = inSyncSoon(t, ctx, clusters, "c1")
	if !dc.InSync || workerCount(dc.Config, "pool-a") != 2 {
		t.Fatalf("after the write: inSync=%v pools=%#v", dc.InSync, dc.Config.Spec.WorkerPools)
	}
}

// A failed update leaves the requested spec on the cluster and the old one deployed: the case a plan cannot see
// from Get alone.
func TestMKSDeployedConfigKeepsTheOldSpecAfterAFailedUpdate(t *testing.T) {
	srv, _, clusters, ctx := runningMKS(t, "c1", clusterapi.Options{})
	srv.UpdateFailure = func(string) string { return "a node failed to provision" }
	obj, err := clusters.Get(ctx, "c1", gpupaas.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	obj.Spec.WorkerPools = append(obj.Spec.WorkerPools, pool("pool-b", 3))
	if _, err := clusters.Update(ctx, obj, gpupaas.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := typed.WaitForMKSCluster(ctx, clusters, "c1", mksWait(typed.MKSClusterRunning, 2, false)); err != nil {
		t.Fatal(err)
	}
	got, err := clusters.Get(ctx, "c1", gpupaas.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if workerCount(got, "pool-b") != 3 {
		t.Fatalf("Get must return the requested spec: %#v", got.Spec.WorkerPools)
	}
	dc, err := clusters.DeployedConfig(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if dc.InSync || dc.Config == nil || workerCount(dc.Config, "pool-b") != -1 {
		t.Fatalf("a failed update is not deployed: inSync=%v pools=%#v", dc.InSync, dc.Config.Spec.WorkerPools)
	}
}

func TestMKSDeployedConfigOfAClusterThatNeverDeployedHasNoConfig(t *testing.T) {
	srv, cs := newMKSFixture(t, clusterapi.Options{PerPoolNetwork: true})
	srv.FailProvision = func(string) string { return "no capacity" }
	clusters := cs.V1alpha1().MKSClusters(testProject)
	ctx := waitCtx(t)
	obj := oneNodeCluster("c1")
	obj.Spec.ControlPlane.Network = &apiv1.MKSNodePoolNetwork{VPC: "vpc-1", Subnet: "sub-1"}
	if _, err := clusters.Create(ctx, obj, gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := typed.WaitForMKSCluster(ctx, clusters, "c1", mksWait(func(c *apiv1.MKSCluster) (bool, error) { return c.Status.Status == "MKS_CLUSTER_STATUS_ERROR", nil }, 2, false)); err != nil {
		t.Fatal(err)
	}
	dc, err := clusters.DeployedConfig(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if dc.InSync || dc.Config != nil {
		t.Fatalf("nothing is deployed: %#v", dc)
	}
}

func TestMKSDeployedConfigErrors(t *testing.T) {
	_, _, clusters, ctx := runningMKS(t, "c1", clusterapi.Options{})
	if _, err := clusters.DeployedConfig(ctx, "missing"); !gpupaas.IsNotFound(err) {
		t.Fatalf("an unknown cluster: %v", err)
	}
	if _, err := clusters.DeployedConfig(ctx, ""); apiStatus(err) != 400 {
		t.Fatalf("an empty name: %v", err)
	}
	_, _, old, octx := runningMKS(t, "c1", clusterapi.Options{NoDeployedConfigRoute: true})
	if _, err := old.DeployedConfig(octx, "c1"); apiStatus(err) != 403 {
		t.Fatalf("a controller without the route: %v", err)
	}
}

package v1alpha1_test

import (
	"strings"
	"testing"
	"time"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
	"github.com/gpupaas-ai/gpupaas-go/clientset"
	typed "github.com/gpupaas-ai/gpupaas-go/clientset/typed/v1alpha1"
	"github.com/gpupaas-ai/gpupaas-go/mock/clusterapi"
)

// poolVersionFixture serves a controller with a Kubernetes version per pool. The steps are long enough for a test
// to see the pools of an upgrade in progress.
func poolVersionFixture(t *testing.T) typed.MKSClusterInterface {
	t.Helper()
	prof := mksProfile()
	prof.Spec.SupportedKubernetesVersions = []string{"1.37", "1.36", "1.35", "1.34", "1.33"}
	srv := clusterapi.New(clusterapi.Options{Profiles: []apiv1.MKSClusterProfile{prof}, PerPoolKubernetesVersion: true, Step: 150 * time.Millisecond})
	t.Cleanup(srv.Close)
	cs, err := clientset.NewForConfig(gpupaas.NewConfig(srv.URL, "token"))
	if err != nil {
		t.Fatal(err)
	}
	return cs.V1alpha1().MKSClusters(testProject)
}

func workerPool(name string) apiv1.MKSNodeGroup {
	return apiv1.MKSNodeGroup{Name: name, SKUName: "bmaas-test-1", SKUType: "BMAAS", OSImage: "ubuntu-26", Scaling: &apiv1.MKSScaling{Mode: "manual", Count: 1}}
}

// newVersionedCluster creates a cluster with two worker pools, a and b, at the given Kubernetes minor version.
func newVersionedCluster(t *testing.T, clusters typed.MKSClusterInterface, version string) *apiv1.MKSCluster {
	t.Helper()
	ctx := waitCtx(t)
	obj := oneNodeCluster("c1")
	obj.Spec.KubernetesVersion = version
	obj.Spec.WorkerPools = []apiv1.MKSNodeGroup{workerPool("a"), workerPool("b")}
	if _, err := clusters.Create(ctx, obj, gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	cur, err := typed.WaitForMKSCluster(ctx, clusters, "c1", mksWait(typed.MKSClusterRunning, 2, false))
	if err != nil {
		t.Fatal(err)
	}
	return cur
}

func poolVersions(c *apiv1.MKSCluster) map[string]string {
	out := map[string]string{}
	for _, p := range c.Spec.WorkerPools {
		out[p.Name] = p.KubernetesVersion
	}
	return out
}

func waitRunning(t *testing.T, clusters typed.MKSClusterInterface) *apiv1.MKSCluster {
	t.Helper()
	cur, err := typed.WaitForMKSCluster(waitCtx(t), clusters, "c1", mksWait(typed.MKSClusterRunning, 2, false))
	if err != nil {
		t.Fatal(err)
	}
	return cur
}

func statusPool(t *testing.T, clusters typed.MKSClusterInterface, name string) apiv1.MKSPoolStatus {
	t.Helper()
	view, err := clusters.Status(waitCtx(t), "c1")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range view.Spec.WorkerPools {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("pool %q is not in the status", name)
	return apiv1.MKSPoolStatus{}
}

func TestMKSEveryPoolCarriesItsVersion(t *testing.T) {
	clusters := poolVersionFixture(t)
	cur := newVersionedCluster(t, clusters, "1.35")
	if cur.Spec.KubernetesVersion != "v1.35.4" || cur.Spec.ControlPlane.KubernetesVersion != "v1.35.4" {
		t.Fatalf("control plane: %q / %q", cur.Spec.KubernetesVersion, cur.Spec.ControlPlane.KubernetesVersion)
	}
	for name, v := range poolVersions(cur) {
		if v != "v1.35.4" {
			t.Errorf("pool %s is at %q, want the control plane's version", name, v)
		}
	}

	// A new pool is created at the control plane's version; another version is refused.
	cur.Spec.WorkerPools = append(cur.Spec.WorkerPools, workerPool("c"))
	cur.Spec.WorkerPools[2].KubernetesVersion = "1.34"
	if _, err := clusters.Update(waitCtx(t), cur, gpupaas.UpdateOptions{}); apiStatus(err) != 400 || !strings.Contains(err.Error(), "not allowed on a new pool") {
		t.Fatalf("new pool at another version: %v", err)
	}
}

func TestMKSControlPlaneUpgradeLeavesThePoolsWhereTheyAre(t *testing.T) {
	clusters := poolVersionFixture(t)
	newVersionedCluster(t, clusters, "1.35")
	ctx := waitCtx(t)

	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.36", Scope: apiv1.MKSUpgradeScopeControlPlane}); err != nil {
		t.Fatal(err)
	}
	cur := waitRunning(t, clusters)
	if cur.Spec.KubernetesVersion != "v1.36.4" {
		t.Fatalf("control plane: %q", cur.Spec.KubernetesVersion)
	}
	for name, v := range poolVersions(cur) {
		if v != "v1.35.4" {
			t.Errorf("pool %s moved to %q: a control plane upgrade must leave it", name, v)
		}
	}
	// The status offers a pool the control plane's version, not above it.
	if got := statusPool(t, clusters, "a").AvailableKubernetesVersions; len(got) != 1 || got[0] != "1.36" {
		t.Fatalf("pool a targets: %v", got)
	}
	// Node pools cannot be named in a control plane upgrade.
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.37", Scope: apiv1.MKSUpgradeScopeControlPlane, NodePools: []string{"a"}}); apiStatus(err) != 400 {
		t.Fatalf("pools named with the control plane scope: %v", err)
	}
}

func TestMKSOnePoolUpgradeKeepsTheClusterRunning(t *testing.T) {
	clusters := poolVersionFixture(t)
	newVersionedCluster(t, clusters, "1.36")
	ctx := waitCtx(t)
	// Take the cluster to a control plane one minor above its pools first.
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.37", Scope: apiv1.MKSUpgradeScopeControlPlane}); err != nil {
		t.Fatal(err)
	}
	waitRunning(t, clusters)

	up, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.37", Scope: apiv1.MKSUpgradeScopeNodePools, NodePools: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if up.Status.Phase() != "running" {
		t.Fatalf("a pool-only upgrade must leave the cluster running, phase %q", up.Status.Phase())
	}
	// While it runs, pool a reads UPDATING and its nodes still run the old version; pool b is untouched.
	a := statusPool(t, clusters, "a")
	if a.Status != "UPDATING" || a.KubernetesVersion != "v1.37.4" || len(a.Nodes) == 0 || a.Nodes[0].KubeVersion != "v1.36.4" {
		t.Fatalf("pool a during the upgrade: status %q version %q nodes %+v", a.Status, a.KubernetesVersion, a.Nodes)
	}
	if b := statusPool(t, clusters, "b"); b.Status == "UPDATING" || b.KubernetesVersion != "v1.36.4" {
		t.Fatalf("pool b was not part of the upgrade: status %q version %q", b.Status, b.KubernetesVersion)
	}
	// Once the workflow ends, the nodes run the new version.
	deadline := time.Now().Add(5 * time.Second)
	for {
		a = statusPool(t, clusters, "a")
		if a.Status != "UPDATING" || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if a.Status == "UPDATING" || a.Nodes[0].KubeVersion != "v1.37.4" {
		t.Fatalf("pool a after the upgrade: status %q nodes %+v", a.Status, a.Nodes)
	}
}

func TestMKSScopedUpgradeBringsPoolsLevelWithTheControlPlane(t *testing.T) {
	clusters := poolVersionFixture(t)
	newVersionedCluster(t, clusters, "1.35")
	ctx := waitCtx(t)
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.36", Scope: apiv1.MKSUpgradeScopeControlPlane}); err != nil {
		t.Fatal(err)
	}
	waitRunning(t, clusters)

	// With the node pools scope an empty version means the control plane's version.
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{Scope: apiv1.MKSUpgradeScopeNodePools}); err != nil {
		t.Fatal(err)
	}
	cur := waitRunning(t, clusters)
	for name, v := range poolVersions(cur) {
		if v != "v1.36.4" {
			t.Errorf("pool %s is at %q, want the control plane's v1.36.4", name, v)
		}
	}
}

func TestMKSPoolUpgradeRefusals(t *testing.T) {
	clusters := poolVersionFixture(t)
	newVersionedCluster(t, clusters, "1.34")
	ctx := waitCtx(t)
	pools := apiv1.MKSUpgradeScopeNodePools

	// Two minor versions at once, and above the control plane (still 1.34).
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.36", Scope: pools, NodePools: []string{"a"}}); apiStatus(err) != 400 || !strings.Contains(err.Error(), "one minor version at a time") {
		t.Fatalf("two minors: %v", err)
	}
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.35", Scope: pools, NodePools: []string{"a"}}); apiStatus(err) != 400 || !strings.Contains(err.Error(), "above the control plane") {
		t.Fatalf("above the control plane: %v", err)
	}
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.33", Scope: pools, NodePools: []string{"a"}}); apiStatus(err) != 400 || !strings.Contains(err.Error(), "never downgraded") {
		t.Fatalf("downgrade: %v", err)
	}
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.34", Scope: pools, NodePools: []string{"nope"}}); apiStatus(err) != 400 || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown pool: %v", err)
	}
}

func TestMKSControlPlaneCannotLeaveAPoolMoreThanThreeMinorsBehind(t *testing.T) {
	clusters := poolVersionFixture(t)
	newVersionedCluster(t, clusters, "1.33")
	ctx := waitCtx(t)
	for _, v := range []string{"1.34", "1.35", "1.36"} {
		if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: v, Scope: apiv1.MKSUpgradeScopeControlPlane}); err != nil {
			t.Fatalf("control plane to %s: %v", v, err)
		}
		waitRunning(t, clusters)
	}
	// The pools are at 1.33: the control plane at 1.36 is the limit.
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.37", Scope: apiv1.MKSUpgradeScopeControlPlane}); apiStatus(err) != 400 || !strings.Contains(err.Error(), "upgrade the node pool first") {
		t.Fatalf("control plane past the window: %v", err)
	}
	// Upgrading a pool first makes room.
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.34", Scope: apiv1.MKSUpgradeScopeNodePools}); err != nil {
		t.Fatalf("pools to 1.34: %v", err)
	}
	waitRunning(t, clusters)
	time.Sleep(400 * time.Millisecond) // the workflow of the pool upgrade
	if _, err := clusters.Upgrade(ctx, "c1", apiv1.MKSUpgradeRequest{K8sVersion: "1.37", Scope: apiv1.MKSUpgradeScopeControlPlane}); err != nil {
		t.Fatalf("control plane after the pools moved: %v", err)
	}
}

// A declarative update: a pool sent with its stored version stays, even when the control plane moves; a pool sent
// without a version follows the control plane when that is a legal step.
func TestMKSDeclarativeUpdatePinsOrFollows(t *testing.T) {
	clusters := poolVersionFixture(t)
	cur := newVersionedCluster(t, clusters, "1.35")
	ctx := waitCtx(t)

	cur.Spec.KubernetesVersion = "1.36"
	cur.Spec.ControlPlane.KubernetesVersion = "" // only the cluster's version changes
	// pool a keeps what it holds (v1.35.4); pool b is sent without a version
	cur.Spec.WorkerPools[1].KubernetesVersion = ""
	if _, err := clusters.Update(ctx, cur, gpupaas.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	got := waitRunning(t, clusters)
	versions := poolVersions(got)
	if got.Spec.KubernetesVersion != "v1.36.4" || versions["a"] != "v1.35.4" || versions["b"] != "v1.36.4" {
		t.Fatalf("control plane %q, pools %v: want a pinned at v1.35.4 and b following to v1.36.4", got.Spec.KubernetesVersion, versions)
	}
}

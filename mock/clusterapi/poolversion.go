package clusterapi

import (
	"fmt"
	"strconv"
	"strings"

	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
)

// The rules of a controller build with per-pool Kubernetes versions (Options.PerPoolKubernetesVersion):
//
//   - every pool, control plane included, carries a version; the control plane's is the cluster's;
//   - a worker pool is never above the control plane and never more than three minor versions below it;
//   - a pool moves one minor version at a time and never down;
//   - a new pool is created at the control plane's version;
//   - an existing pool sent without a version keeps its own, unless the same write moves the control
//     plane: then it follows when that is a legal step (same or next minor) and stays otherwise.

const maxPoolSkew = 3

// k8sMinor returns the minor version of "v1.36.4", "1.36.4" or "1.36".
func k8sMinor(v string) (int, bool) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) < 2 {
		return 0, false
	}
	n, err := strconv.Atoi(parts[1])
	return n, err == nil
}

// sameVersion reports whether two versions are equal, one of them possibly in the minor form.
func sameVersion(a, b string) bool {
	a, b = strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v")
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}

// exactFor resolves the minor form: to the control plane's exact version when it is its minor, else to
// the minor's ".4" patch.
func exactFor(v, cp string) string {
	bare := strings.TrimPrefix(v, "v")
	if strings.Count(bare, ".") >= 2 {
		return "v" + bare
	}
	if sameVersion(v, cp) {
		return cp
	}
	return "v" + bare + ".4"
}

// poolVersion is the version a pool runs: its own, or the cluster's for a pool stored without one.
func poolVersion(g *apiv1.MKSNodeGroup, cp string) string {
	if g != nil && g.KubernetesVersion != "" {
		return g.KubernetesVersion
	}
	return cp
}

// resolvePoolVersions applies the rules to spec, whose control-plane version is already resolved, judged
// against prev (nil on create). It returns the pools whose version moved (name to the version they left)
// or a refusal.
func resolvePoolVersions(prev, spec *apiv1.MKSClusterSpec) (map[string]string, string) {
	cp, prevCP := spec.KubernetesVersion, ""
	if prev != nil {
		prevCP = prev.KubernetesVersion
	}
	// The control plane's version is also written as spec.controlPlane.kubernetesVersion: the field this
	// write changed wins, and changing both to different versions is refused.
	if spec.ControlPlane != nil && spec.ControlPlane.KubernetesVersion != "" && !sameVersion(spec.ControlPlane.KubernetesVersion, cp) {
		mirror := spec.ControlPlane.KubernetesVersion
		switch {
		case prev != nil && sameVersion(cp, prevCP):
			cp = exactFor(mirror, cp)
			spec.KubernetesVersion = cp
		case prev != nil && sameVersion(mirror, prevCP):
			// a stale mirror read before this write: ignore it
		default:
			return nil, "spec.kubernetesVersion and spec.controlPlane.kubernetesVersion are set to different versions"
		}
	}
	cpMinor, _ := k8sMinor(cp)
	cpMoved := prev != nil && !sameVersion(cp, prevCP)
	before := map[string]apiv1.MKSNodeGroup{}
	if prev != nil {
		for _, p := range prev.WorkerPools {
			before[p.Name] = p
		}
	}
	moved := map[string]string{}
	for i := range spec.WorkerPools {
		p := &spec.WorkerPools[i]
		old, existed := before[p.Name]
		pinned := false
		switch {
		case !existed:
			if p.KubernetesVersion != "" && !sameVersion(p.KubernetesVersion, cp) {
				return nil, fmt.Sprintf("worker pool %q is created at the control plane's version %s: %s is not allowed on a new pool", p.Name, cp, p.KubernetesVersion)
			}
			p.KubernetesVersion = cp
		case p.KubernetesVersion == "":
			stored := poolVersion(&old, prevCP)
			p.KubernetesVersion = stored
			if sm, ok := k8sMinor(stored); ok && cpMoved && (cpMinor-sm == 0 || cpMinor-sm == 1) {
				p.KubernetesVersion = cp
			}
		default:
			pinned = true
			stored := poolVersion(&old, prevCP)
			p.KubernetesVersion = exactFor(p.KubernetesVersion, cp)
			if !sameVersion(p.KubernetesVersion, stored) {
				sm, _ := k8sMinor(stored)
				tm, _ := k8sMinor(p.KubernetesVersion)
				switch {
				case tm < sm:
					return nil, fmt.Sprintf("worker pool %q is at %s: a pool is never downgraded (asked for %s)", p.Name, stored, p.KubernetesVersion)
				case tm != sm+1:
					return nil, fmt.Sprintf("worker pool %q is at %s: a pool is upgraded one minor version at a time (asked for %s)", p.Name, stored, p.KubernetesVersion)
				}
			}
		}
		if existed {
			if stored := poolVersion(&old, prevCP); !sameVersion(p.KubernetesVersion, stored) {
				moved[p.Name] = stored
			}
		}
		pm, _ := k8sMinor(p.KubernetesVersion)
		if pm > cpMinor {
			return nil, fmt.Sprintf("worker pool %q would run %s, above the control plane's %s", p.Name, p.KubernetesVersion, cp)
		}
		_, wasMoved := moved[p.Name]
		if (!existed || cpMoved || wasMoved || pinned) && cpMinor-pm > maxPoolSkew {
			return nil, fmt.Sprintf("worker pool %q would trail the control plane (%s) by more than %d minor versions: upgrade the node pool first", p.Name, cp, maxPoolSkew)
		}
	}
	if spec.ControlPlane != nil {
		spec.ControlPlane.KubernetesVersion = cp
	}
	return moved, ""
}

// poolTargets lists the versions a pool may be upgraded to: the profile's versions one minor above it,
// and for a worker pool never above the control plane's.
func poolTargets(pool, cp string, worker bool, p *apiv1.MKSClusterProfile) []string {
	pm, ok := k8sMinor(pool)
	if !ok || p == nil {
		return nil
	}
	cpMinor, _ := k8sMinor(cp)
	var out []string
	for _, v := range p.Spec.SupportedKubernetesVersions {
		if m, ok := k8sMinor(v); ok && m == pm+1 && (!worker || m <= cpMinor) {
			out = append(out, v)
		}
	}
	return out
}

// retargetForUpgrade writes an UpgradeCluster request onto spec the way the platform does: every pool
// leaves with an explicit version (untouched pools are pinned), and the pools the request moves carry the
// target. spec holds the stored cluster; the control-plane version is changed here too.
func retargetForUpgrade(spec *apiv1.MKSClusterSpec, req apiv1.MKSUpgradeRequest) string {
	oldCP := spec.KubernetesVersion
	if req.Scope == apiv1.MKSUpgradeScopeControlPlane && len(req.NodePools) > 0 {
		return "node pools cannot be named in a control plane upgrade"
	}
	named := map[string]bool{}
	for _, n := range req.NodePools {
		named[n] = true
		found := false
		for _, p := range spec.WorkerPools {
			found = found || p.Name == n
		}
		if !found {
			return fmt.Sprintf("node pool %q not found", n)
		}
	}
	for i := range spec.WorkerPools { // pin every pool where it is
		spec.WorkerPools[i].KubernetesVersion = poolVersion(&spec.WorkerPools[i], oldCP)
	}
	target := req.K8sVersion
	if req.Scope != apiv1.MKSUpgradeScopeNodePools && target != "" {
		spec.KubernetesVersion = target
	}
	if req.Scope == apiv1.MKSUpgradeScopeControlPlane {
		return ""
	}
	poolTarget := target
	if req.Scope == apiv1.MKSUpgradeScopeNodePools && poolTarget == "" {
		poolTarget = spec.KubernetesVersion // bring the pools level with the control plane
	}
	if poolTarget == "" {
		return ""
	}
	tm, _ := k8sMinor(poolTarget)
	for i := range spec.WorkerPools {
		p := &spec.WorkerPools[i]
		if len(named) > 0 && !named[p.Name] {
			continue
		}
		sm, _ := k8sMinor(p.KubernetesVersion)
		if len(named) == 0 && tm != sm+1 {
			continue // not a legal step for this pool: left where it is
		}
		p.KubernetesVersion = poolTarget
	}
	return ""
}

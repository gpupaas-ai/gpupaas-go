package devapi

import (
	"fmt"
	"net/http"
	"sort"

	"github.com/gpupaas-ai/gpupaas-go/convert"
)

// SeedVpc stores a VPC the way tenant onboarding would have created it. subnets are the subnets inside
// it. Every project sees the same VPCs, as on live controllers (they belong to the organization).
func (s *Server) SeedVpc(name, cidr string, subnets ...convert.DevVpcSubnet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vpcs[name] = &convert.DevVpc{
		APIVersion: convert.DevAPIVersion, Kind: convert.DevVpcKind,
		Metadata: convert.DevMetadata{Name: name, Project: "system-catalog"},
		Spec:     convert.DevVpcSpec{Name: name, CIDR: cidr, Subnets: subnets},
	}
}

// vpcRoute answers the read-only VPC list and get. The platform offers nothing else for VPCs.
func (s *Server) vpcRoute(w http.ResponseWriter, r *http.Request, rt route) {
	if r.Method != http.MethodGet || rt.workspace != "" {
		writeErr(w, http.StatusMethodNotAllowed, r.Method+" is not supported")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rt.name != "" {
		v, ok := s.vpcs[rt.name]
		if !ok {
			writeErr(w, http.StatusNotFound, fmt.Sprintf("vpc %q not found", rt.name))
			return
		}
		out := *v
		out.Metadata.Project = rt.project
		writeJSON(w, http.StatusOK, out)
		return
	}
	items := make([]convert.DevVpc, 0, len(s.vpcs))
	for _, v := range s.vpcs {
		out := *v
		out.Metadata.Project = rt.project
		items = append(items, out)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Metadata.Name < items[j].Metadata.Name })
	writeJSON(w, http.StatusOK, convert.DevVpcList{APIVersion: convert.DevAPIVersion, Kind: convert.DevVpcListKind, Items: items})
}

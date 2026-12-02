package devapi

import (
	"fmt"
	"net/http"
	"sort"

	"github.com/gpupaas-ai/gpupaas-go/convert"
)

// defaultDatacenter is the datacenter a VPC call is answered for when it names none, as on live controllers.
const defaultDatacenter = "default-dc"

// AddDatacenter registers a datacenter that has no VPC yet: listing it answers an empty list, while a datacenter
// nobody registered is refused with a 400 "datacenter not found", as on live controllers.
func (s *Server) AddDatacenter(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.datacenters[name] = true
}

// SeedVpc stores a VPC in the default datacenter ("default-dc"), the one a call without a datacenter answers for.
func (s *Server) SeedVpc(name, cidr string, subnets ...convert.DevVpcSubnet) {
	s.SeedVpcIn(defaultDatacenter, name, cidr, subnets...)
}

// SeedVpcIn stores a VPC the way tenant onboarding would have created it for a datacenter. subnets are the subnets
// inside it. The same name can exist in several datacenters with different contents. Every project sees the same VPCs.
func (s *Server) SeedVpcIn(datacenter, name, cidr string, subnets ...convert.DevVpcSubnet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.datacenters[datacenter] = true
	if s.vpcs[datacenter] == nil {
		s.vpcs[datacenter] = map[string]*convert.DevVpc{}
	}
	s.vpcs[datacenter][name] = &convert.DevVpc{
		APIVersion: convert.DevAPIVersion, Kind: convert.DevVpcKind,
		Metadata: convert.DevMetadata{Name: name, Project: "system-catalog"},
		Spec:     convert.DevVpcSpec{Name: name, CIDR: cidr, Subnets: subnets},
	}
}

// vpcRoute answers the read-only VPC list and get for one datacenter (?datacenter=<name>, default "default-dc").
// The platform offers nothing else for VPCs.
func (s *Server) vpcRoute(w http.ResponseWriter, r *http.Request, rt route) {
	if r.Method != http.MethodGet || rt.workspace != "" {
		writeErr(w, http.StatusMethodNotAllowed, r.Method+" is not supported")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dc := r.URL.Query().Get("datacenter")
	if dc == "" {
		dc = defaultDatacenter
	}
	if !s.datacenters[dc] {
		writeErr(w, http.StatusBadRequest, "unable to list vpcs: datacenter not found")
		return
	}
	if rt.name != "" {
		v, ok := s.vpcs[dc][rt.name]
		if !ok {
			writeErr(w, http.StatusNotFound, fmt.Sprintf("vpc %q not found", rt.name))
			return
		}
		out := *v
		out.Metadata.Project = rt.project
		writeJSON(w, http.StatusOK, out)
		return
	}
	items := make([]convert.DevVpc, 0, len(s.vpcs[dc]))
	for _, v := range s.vpcs[dc] {
		out := *v
		out.Metadata.Project = rt.project
		items = append(items, out)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Metadata.Name < items[j].Metadata.Name })
	writeJSON(w, http.StatusOK, convert.DevVpcList{APIVersion: convert.DevAPIVersion, Kind: convert.DevVpcListKind, Items: items})
}

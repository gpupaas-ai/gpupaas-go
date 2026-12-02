package convert

import (
	"fmt"
	"net/url"

	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
)

const (
	DevVpcKind     = "Vpc"
	DevVpcListKind = "VpcList"
)

// VpcPaths returns the collection and item path builders for VPCs. The platform lists the VPCs of the
// organization under every project, so the project only completes the URL.
func VpcPaths(project string) (collection func() string, item func(name string) string) {
	collection = func() string { return fmt.Sprintf(DevProjectVpcsPath, url.PathEscape(project)) }
	item = func(name string) string {
		return fmt.Sprintf(DevProjectVpcPath, url.PathEscape(project), url.PathEscape(name))
	}
	return
}

// DevVpcSubnet is the wire form of a subnet (snake_case).
type DevVpcSubnet struct {
	Name        string `json:"name,omitempty"`
	SubnetCIDR  string `json:"subnet_cidr,omitempty"`
	VlanID      string `json:"vlan_id,omitempty"`
	IPAMEnabled bool   `json:"ipam_enabled,omitempty"`
	DHCPStartIP string `json:"dhcp_start_ip,omitempty"`
	DHCPEndIP   string `json:"dhcp_end_ip,omitempty"`
}

// DevVpcSpec is the wire spec of a VPC. The list of subnets is named "subnet" on the wire.
type DevVpcSpec struct {
	Name    string         `json:"name,omitempty"`
	CIDR    string         `json:"cidr,omitempty"`
	Subnets []DevVpcSubnet `json:"subnet,omitempty"`
}

// DevVpc is the wire format of a VPC.
type DevVpc struct {
	APIVersion string      `json:"apiVersion"`
	Kind       string      `json:"kind"`
	Metadata   DevMetadata `json:"metadata"`
	Spec       DevVpcSpec  `json:"spec,omitempty"`
}

// DevVpcList is the wire format of a VPC list response.
type DevVpcList struct {
	APIVersion string           `json:"apiVersion"`
	Kind       string           `json:"kind"`
	Metadata   PaaSListMetadata `json:"metadata,omitempty"`
	Items      []DevVpc         `json:"items"`
}

// FromDevVpc converts a wire VPC to the SDK type.
func FromDevVpc(w *DevVpc, project string) *apiv1.Vpc {
	if w == nil {
		return nil
	}
	out := &apiv1.Vpc{
		TypeMeta: apiv1.TypeMeta{APIVersion: apiv1.APIVersion, Kind: apiv1.KindVpc},
		Metadata: devMetadataFromWire(w.Metadata, ""),
		Spec:     apiv1.VpcSpec{Name: w.Spec.Name, CIDR: w.Spec.CIDR},
	}
	if out.Metadata.Project == "" {
		out.Metadata.Project = project
	}
	for _, s := range w.Spec.Subnets {
		out.Spec.Subnets = append(out.Spec.Subnets, apiv1.VpcSubnet{
			Name: s.Name, CIDR: s.SubnetCIDR, VlanID: s.VlanID, IPAMEnabled: s.IPAMEnabled,
			DHCPStartIP: s.DHCPStartIP, DHCPEndIP: s.DHCPEndIP,
		})
	}
	return out
}

// FromDevVpcList converts a wire VPC list to the SDK list.
func FromDevVpcList(list *DevVpcList, project string) *apiv1.VpcList {
	out := &apiv1.VpcList{
		TypeMeta: apiv1.TypeMeta{APIVersion: apiv1.APIVersion, Kind: DevVpcListKind},
		Items:    make([]apiv1.Vpc, 0),
	}
	if list == nil {
		return out
	}
	out.Metadata.Continue = devListContinue(list.Metadata, len(list.Items))
	for i := range list.Items {
		if v := FromDevVpc(&list.Items[i], project); v != nil {
			out.Items = append(out.Items, *v)
		}
	}
	return out
}

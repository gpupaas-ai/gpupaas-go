package v1alpha1

import "github.com/gpupaas-ai/gpupaas-go/runtime"

// VpcSubnet is one subnet of a VPC. A subnet exists only inside its VPC: the same name can appear in
// another VPC, so a VM, bare-metal machine or cluster pool names the VPC and the subnet together.
type VpcSubnet struct {
	Name        string `json:"name" yaml:"name"`
	CIDR        string `json:"cidr,omitempty" yaml:"cidr,omitempty"`
	VlanID      string `json:"vlanId,omitempty" yaml:"vlanId,omitempty"`
	IPAMEnabled bool   `json:"ipamEnabled,omitempty" yaml:"ipamEnabled,omitempty"`
	DHCPStartIP string `json:"dhcpStartIp,omitempty" yaml:"dhcpStartIp,omitempty"`
	DHCPEndIP   string `json:"dhcpEndIp,omitempty" yaml:"dhcpEndIp,omitempty"`
}

// VpcSpec is what the platform reports for a VPC.
type VpcSpec struct {
	Name    string      `json:"name,omitempty" yaml:"name,omitempty"`
	CIDR    string      `json:"cidr,omitempty" yaml:"cidr,omitempty"`
	Subnets []VpcSubnet `json:"subnets,omitempty" yaml:"subnets,omitempty"`
}

// Vpc is a virtual private cloud of a datacenter (dev.envmgmt.io). It is read-only here: the platform
// creates VPCs and subnets during tenant onboarding, and users cannot create them. The record carries no
// datacenter: read it with the datacenter in the list or get options. The same name differs between
// datacenters (on one controller "default" is 192.168.29.0/24 on default-dc and 10.10.0.0/24 on another).
type Vpc struct {
	TypeMeta `json:",inline" yaml:",inline"`
	Metadata ObjectMeta `json:"metadata" yaml:"metadata"`
	Spec     VpcSpec    `json:"spec,omitempty" yaml:"spec,omitempty"`
}

func (v *Vpc) GetAPIVersion() string { return v.APIVersion }
func (v *Vpc) GetKind() string       { return v.Kind }
func (v *Vpc) GetName() string       { return v.Metadata.Name }
func (v *Vpc) GetProject() string    { return v.Metadata.Project }
func (v *Vpc) GetWorkspace() string  { return v.Metadata.Workspace }
func (v *Vpc) SetProject(val string) { v.Metadata.Project = val }
func (v *Vpc) SetWorkspace(val string) {
	v.Metadata.Workspace = val
}
func (v *Vpc) DeepCopyObject() runtime.Object {
	cp := *v
	cp.Metadata = copyObjectMeta(v.Metadata)
	cp.Spec.Subnets = append([]VpcSubnet(nil), v.Spec.Subnets...)
	return &cp
}

// VpcList is a list of Vpc resources.
type VpcList struct {
	TypeMeta `json:",inline" yaml:",inline"`
	Metadata ListMeta `json:"metadata,omitempty" yaml:"metadata,omitempty"`
	Items    []Vpc    `json:"items" yaml:"items"`
}

func (l *VpcList) GetAPIVersion() string { return l.APIVersion }
func (l *VpcList) GetKind() string       { return l.Kind }
func (l *VpcList) GetItems() []runtime.Object {
	out := make([]runtime.Object, len(l.Items))
	for i := range l.Items {
		out[i] = l.Items[i].DeepCopyObject()
	}
	return out
}
func (l *VpcList) SetItems(items []runtime.Object) {
	l.Items = make([]Vpc, len(items))
	for i, item := range items {
		if v, ok := item.(*Vpc); ok {
			l.Items[i] = *v
		}
	}
}

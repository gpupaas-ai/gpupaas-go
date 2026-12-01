package convert

import (
	"encoding/json"
	"testing"
)

// The body is the shape a live controller answers (names and numbers are illustrative).
const vpcListBody = `{"apiVersion":"dev.envmgmt.io/v1","kind":"VpcList","items":[{"apiVersion":"dev.envmgmt.io/v1","kind":"Vpc",
"metadata":{"name":"default","project":"system-catalog","id":"0x6f02a"},
"spec":{"name":"default","cidr":"192.168.29.0/24","subnet":[{"name":"default","subnet_cidr":"192.168.29.0/24","vlan_id":"1004",
"ipam_enabled":true,"dhcp_start_ip":"192.168.29.2","dhcp_end_ip":"192.168.29.254"}]},"status":{}}]}`

func TestFromDevVpcList(t *testing.T) {
	var wire DevVpcList
	if err := json.Unmarshal([]byte(vpcListBody), &wire); err != nil {
		t.Fatal(err)
	}
	got := FromDevVpcList(&wire, "p")
	if len(got.Items) != 1 {
		t.Fatalf("items = %d", len(got.Items))
	}
	v := got.Items[0]
	if v.Metadata.Name != "default" || v.Spec.CIDR != "192.168.29.0/24" || len(v.Spec.Subnets) != 1 {
		t.Fatalf("vpc = %+v", v)
	}
	s := v.Spec.Subnets[0]
	if s.CIDR != "192.168.29.0/24" || s.VlanID != "1004" || !s.IPAMEnabled || s.DHCPStartIP != "192.168.29.2" {
		t.Fatalf("subnet = %+v", s)
	}
}

func TestVpcPathsEscapeProject(t *testing.T) {
	collection, item := VpcPaths("a b")
	if collection() != "/apis/dev.envmgmt.io/v1/projects/a%20b/vpcs" || item("x y") != "/apis/dev.envmgmt.io/v1/projects/a%20b/vpcs/x%20y" {
		t.Fatalf("paths = %q %q", collection(), item("x y"))
	}
}

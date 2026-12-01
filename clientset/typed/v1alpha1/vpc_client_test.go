package v1alpha1_test

import (
	"context"
	"testing"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
	"github.com/gpupaas-ai/gpupaas-go/clientset"
	"github.com/gpupaas-ai/gpupaas-go/convert"
	"github.com/gpupaas-ai/gpupaas-go/mock/devapi"
)

func newVpcTestClient(t *testing.T) (*devapi.Server, *clientset.Clientset) {
	t.Helper()
	srv := devapi.New()
	t.Cleanup(srv.Close)
	srv.SeedVpc("default", "192.168.29.0/24", convert.DevVpcSubnet{
		Name: "default", SubnetCIDR: "192.168.29.0/24", VlanID: "1004", IPAMEnabled: true,
		DHCPStartIP: "192.168.29.2", DHCPEndIP: "192.168.29.254",
	})
	srv.SeedVpc("second", "10.0.0.0/16",
		convert.DevVpcSubnet{Name: "default", SubnetCIDR: "10.0.1.0/24"},
		convert.DevVpcSubnet{Name: "other", SubnetCIDR: "10.0.2.0/24"})
	cs, err := clientset.NewForConfig(gpupaas.NewConfig(srv.URL, "token"))
	if err != nil {
		t.Fatal(err)
	}
	return srv, cs
}

func TestVpcListNestsSubnets(t *testing.T) {
	_, cs := newVpcTestClient(t)
	got, err := cs.V1alpha1().Vpcs("system-catalog").List(context.Background(), gpupaas.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 || got.Items[0].Metadata.Name != "default" || got.Items[1].Metadata.Name != "second" {
		t.Fatalf("items = %+v", got.Items)
	}
	d := got.Items[0]
	if d.Spec.CIDR != "192.168.29.0/24" || len(d.Spec.Subnets) != 1 {
		t.Fatalf("default vpc = %+v", d.Spec)
	}
	sn := d.Spec.Subnets[0]
	if sn.Name != "default" || sn.CIDR != "192.168.29.0/24" || sn.VlanID != "1004" || !sn.IPAMEnabled ||
		sn.DHCPStartIP != "192.168.29.2" || sn.DHCPEndIP != "192.168.29.254" {
		t.Fatalf("subnet = %+v", sn)
	}
	// A subnet name belongs to its VPC: "default" exists in both.
	if got.Items[1].Spec.Subnets[0].Name != "default" || got.Items[1].Spec.Subnets[0].CIDR != "10.0.1.0/24" {
		t.Fatalf("second vpc subnets = %+v", got.Items[1].Spec.Subnets)
	}
}

func TestVpcSameFromEveryProject(t *testing.T) {
	_, cs := newVpcTestClient(t)
	a, err := cs.V1alpha1().Vpcs("system-catalog").List(context.Background(), gpupaas.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := cs.V1alpha1().Vpcs("other-project").List(context.Background(), gpupaas.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Items) != len(b.Items) || a.Items[0].Metadata.Name != b.Items[0].Metadata.Name {
		t.Fatalf("lists differ: %v vs %v", a.Items, b.Items)
	}
	if b.Items[0].Metadata.Project != "other-project" {
		t.Fatalf("project = %q", b.Items[0].Metadata.Project)
	}
}

func TestVpcGetAndNotFound(t *testing.T) {
	_, cs := newVpcTestClient(t)
	v, err := cs.V1alpha1().Vpcs("system-catalog").Get(context.Background(), "second", gpupaas.GetOptions{})
	if err != nil || len(v.Spec.Subnets) != 2 {
		t.Fatalf("get = %+v, %v", v, err)
	}
	_, err = cs.V1alpha1().Vpcs("system-catalog").Get(context.Background(), "missing", gpupaas.GetOptions{})
	if !gpupaas.IsNotFound(err) {
		t.Fatalf("err = %v, want not found", err)
	}
}

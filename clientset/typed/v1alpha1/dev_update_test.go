package v1alpha1_test

import (
	"testing"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
)

// VMAAS / Pranay: the console changes a security group's rules in place, also while instances use it. Update is the
// same POST that creates (the backend upserts by name), without Create's check that the name is free.
func TestSecurityGroupUpdateChangesTheRulesInPlace(t *testing.T) {
	srv, cs := newDevFixture(t)
	ctx := waitCtx(t)
	groups := cs.V1alpha1().SecurityGroups(testProject)
	ssh := apiv1.Rule{SourceCIDR: "0.0.0.0/0", Application: "ssh", Protocol: "tcp", Action: "allow"}
	https := apiv1.Rule{SourceCIDR: "10.0.0.0/8", Application: "https", ApplicationPort: "443", Protocol: "tcp", Action: "allow"}
	group := func(rules ...apiv1.Rule) *apiv1.SecurityGroup {
		return &apiv1.SecurityGroup{Metadata: apiv1.ObjectMeta{Name: "web"}, Spec: apiv1.SecurityGroupSpec{Rules: rules}}
	}

	if _, err := groups.Create(ctx, group(ssh), gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	// Create still refuses a taken name; Update does not.
	if _, err := groups.Create(ctx, group(ssh, https), gpupaas.CreateOptions{}); !gpupaas.IsConflict(err) {
		t.Fatalf("Create on a taken name must fail with 409, got %v", err)
	}
	got, err := groups.Update(ctx, group(ssh, https), gpupaas.UpdateOptions{})
	if err != nil || len(got.Spec.Rules) != 2 {
		t.Fatalf("update: %#v %v", got, err)
	}
	read, err := groups.Get(ctx, "web", gpupaas.GetOptions{})
	if err != nil || len(read.Spec.Rules) != 2 || read.Spec.Rules[1].ApplicationPort != "443" {
		t.Fatalf("the platform must hold both rules: %#v %v", read, err)
	}
	if n := len(srv.Requests()); n == 0 {
		t.Fatal("no requests recorded")
	}
	// The caller's object is not written to.
	in := group(ssh)
	if _, err := groups.Update(ctx, in, gpupaas.UpdateOptions{}); err != nil || in.Metadata.Project != "" {
		t.Fatalf("Update must not write the scope into the caller's object: %#v %v", in.Metadata, err)
	}
	if _, err := groups.Update(ctx, nil, gpupaas.UpdateOptions{}); err == nil {
		t.Fatal("a nil group must be refused")
	}
}

func TestSshKeyUpdateChangesThePublicKeyInPlace(t *testing.T) {
	_, cs := newDevFixture(t)
	ctx := waitCtx(t)
	keys := cs.V1alpha1().SshKeys(testProject)
	key := func(pub string) *apiv1.SshKey {
		return &apiv1.SshKey{Metadata: apiv1.ObjectMeta{Name: "admin"}, Spec: apiv1.SshKeySpec{PublicKey: pub}}
	}
	if _, err := keys.Create(ctx, key("ssh-ed25519 AAAA one"), gpupaas.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := keys.Create(ctx, key("ssh-ed25519 AAAA two"), gpupaas.CreateOptions{}); !gpupaas.IsConflict(err) {
		t.Fatalf("Create on a taken name must fail with 409, got %v", err)
	}
	got, err := keys.Update(ctx, key("ssh-ed25519 AAAA two"), gpupaas.UpdateOptions{})
	if err != nil || got.Spec.PublicKey != "ssh-ed25519 AAAA two" {
		t.Fatalf("update: %#v %v", got, err)
	}
	if read, err := keys.Get(ctx, "admin", gpupaas.GetOptions{}); err != nil || read.Spec.PublicKey != "ssh-ed25519 AAAA two" {
		t.Fatalf("the platform must hold the new key: %#v %v", read, err)
	}
	if _, err := keys.Update(ctx, nil, gpupaas.UpdateOptions{}); err == nil {
		t.Fatal("a nil key must be refused")
	}
}

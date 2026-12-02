package v1alpha1

import (
	"context"
	"net/url"

	gpupaas "github.com/gpupaas-ai/gpupaas-go"
	apiv1 "github.com/gpupaas-ai/gpupaas-go/apis/v1alpha1"
	"github.com/gpupaas-ai/gpupaas-go/convert"
	"github.com/gpupaas-ai/gpupaas-go/rest"
)

// vpcClient implements VpcInterface. VPCs are read-only and belong to a datacenter; the project only
// completes the URL. Without a datacenter the controller answers for the default datacenter.
type vpcClient struct {
	rest    *rest.Client
	project string
}

func (c *vpcClient) Get(ctx context.Context, name string, opts gpupaas.GetOptions) (*apiv1.Vpc, error) {
	_, item := convert.VpcPaths(c.project)
	path := item(name)
	if opts.Datacenter != "" {
		path += "?" + url.Values{"datacenter": {opts.Datacenter}}.Encode()
	}
	var out convert.DevVpc
	if err := c.rest.Get(ctx, path, &out); err != nil {
		return nil, err
	}
	return convert.FromDevVpc(&out, c.project), nil
}

func (c *vpcClient) List(ctx context.Context, opts gpupaas.ListOptions) (*apiv1.VpcList, error) {
	collection, _ := convert.VpcPaths(c.project)
	path := collection()
	if q := listQuery(opts); q != "" {
		path += "?" + q
	}
	var out convert.DevVpcList
	if err := c.rest.Get(ctx, path, &out); err != nil {
		return nil, err
	}
	return convert.FromDevVpcList(&out, c.project), nil
}

package vpcnatgateway

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestVPCNATGatewayDiffOmittedSubnetUUID(t *testing.T) {
	t.Parallel()

	res := ResourceDigitalOceanVPCNATGateway()
	vpcsElem := res.Schema["vpcs"].Elem.(*schema.Resource)
	hashFn := res.Schema["vpcs"].Set
	if hashFn == nil {
		hashFn = schema.HashResource(vpcsElem)
	}

	buildState := func(vpcUUID, subnetUUID, gatewayIP string, defaultGateway bool) *terraform.InstanceState {
		elem := map[string]interface{}{
			"vpc_uuid":        vpcUUID,
			"subnet_uuid":     subnetUUID,
			"gateway_ip":      gatewayIP,
			"default_gateway": defaultGateway,
		}
		h := hashFn(elem)
		return &terraform.InstanceState{
			ID: "3bdf59f5-596f-443d-ad9a-727207ae1472",
			Attributes: map[string]string{
				"id":                                  "3bdf59f5-596f-443d-ad9a-727207ae1472",
				"name":                                "fra1-vpc-nat-gateway",
				"type":                                "PUBLIC",
				"region":                              "fra1",
				"size":                                "1",
				"state":                               "ACTIVE",
				"udp_timeout_seconds":                 "30",
				"icmp_timeout_seconds":                "30",
				"tcp_timeout_seconds":                 "30",
				"egresses.#":                          "0",
				"vpcs.#":                              "1",
				fmt.Sprintf("vpcs.%d.vpc_uuid", h):    vpcUUID,
				fmt.Sprintf("vpcs.%d.subnet_uuid", h): subnetUUID,
				fmt.Sprintf("vpcs.%d.gateway_ip", h):  gatewayIP,
				fmt.Sprintf("vpcs.%d.default_gateway", h): fmt.Sprintf("%t", defaultGateway),
			},
		}
	}

	baseConfig := func(vpcBlock map[string]interface{}) *terraform.ResourceConfig {
		return terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":   "fra1-vpc-nat-gateway",
			"type":   "PUBLIC",
			"region": "fra1",
			"size":   1,
			"vpcs":   []interface{}{vpcBlock},
		})
	}

	const (
		vpcUUID    = "ef030b0c-3803-4bc7-aaec-07c21c61e6a9"
		subnetUUID = "9f098298-d93b-450d-98c3-843152321a56"
		gatewayIP  = "10.114.0.49"
	)

	t.Run("omitted subnet_uuid does not force replacement", func(t *testing.T) {
		state := buildState(vpcUUID, subnetUUID, gatewayIP, false)
		cfg := baseConfig(map[string]interface{}{
			"vpc_uuid": vpcUUID,
		})

		diff, err := res.Diff(context.Background(), state, cfg, nil)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff != nil && diff.RequiresNew() {
			t.Fatalf("expected no ForceNew when subnet_uuid is omitted, got diff: %v", diff)
		}
		if diff != nil && !diff.Empty() {
			t.Fatalf("expected empty diff when subnet_uuid is omitted, got diff: %v", diff)
		}
	})

	t.Run("matching explicit subnet_uuid produces no diff", func(t *testing.T) {
		state := buildState(vpcUUID, subnetUUID, gatewayIP, false)
		cfg := baseConfig(map[string]interface{}{
			"vpc_uuid":    vpcUUID,
			"subnet_uuid": subnetUUID,
		})

		diff, err := res.Diff(context.Background(), state, cfg, nil)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff != nil && !diff.Empty() {
			t.Fatalf("expected empty diff when subnet_uuid matches state, got diff: %v", diff)
		}
	})

	t.Run("changing default_gateway produces a diff", func(t *testing.T) {
		state := buildState(vpcUUID, subnetUUID, gatewayIP, false)
		cfg := baseConfig(map[string]interface{}{
			"vpc_uuid":        vpcUUID,
			"default_gateway": true,
		})

		diff, err := res.Diff(context.Background(), state, cfg, nil)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff == nil || diff.Empty() {
			t.Fatalf("expected diff when default_gateway changes, got empty diff")
		}
	})

	t.Run("changing vpc_uuid still forces replacement", func(t *testing.T) {
		state := buildState(vpcUUID, subnetUUID, gatewayIP, false)
		cfg := baseConfig(map[string]interface{}{
			"vpc_uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		})

		diff, err := res.Diff(context.Background(), state, cfg, nil)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff == nil || !diff.RequiresNew() {
			t.Fatalf("expected ForceNew when vpc_uuid changes, got diff: %v", diff)
		}
	})

	t.Run("omitted subnet_uuid with timeout change updates in place", func(t *testing.T) {
		state := buildState(vpcUUID, subnetUUID, gatewayIP, false)
		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name":                "fra1-vpc-nat-gateway",
			"type":                "PUBLIC",
			"region":              "fra1",
			"size":                1,
			"udp_timeout_seconds": 60,
			"vpcs": []interface{}{
				map[string]interface{}{
					"vpc_uuid": vpcUUID,
				},
			},
		})

		diff, err := res.Diff(context.Background(), state, cfg, nil)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff == nil || diff.Empty() {
			t.Fatalf("expected in-place diff for udp_timeout_seconds, got empty diff")
		}
		if diff.RequiresNew() {
			t.Fatalf("expected in-place update without ForceNew, got diff: %v", diff)
		}
		if attr, ok := diff.Attributes["udp_timeout_seconds"]; !ok || attr.New != "60" {
			t.Fatalf("expected udp_timeout_seconds diff to 60, got %#v", diff.Attributes)
		}
	})
}

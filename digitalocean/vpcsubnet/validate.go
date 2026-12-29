package vpcsubnet

import (
	"fmt"
	"net"
	"regexp"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const (
	subnetNamePattern      = `^[a-zA-Z0-9_-]+$`
	subnetIPRangeMinPrefix = 16
	subnetIPRangeMaxPrefix = 24
)

var validateSubnetName = validation.All(
	validation.StringLenBetween(1, 255),
	validation.StringMatch(
		regexp.MustCompile(subnetNamePattern),
		"must contain only letters, numbers, underscores, and hyphens",
	),
)

func validateSubnetIPRange(v interface{}, k string) (ws []string, es []error) {
	value, ok := v.(string)
	if !ok {
		es = append(es, fmt.Errorf("expected type of %q to be string", k))
		return
	}

	ip, network, err := net.ParseCIDR(value)
	if err != nil {
		es = append(es, fmt.Errorf("%q must be a valid CIDR, got %q", k, value))
		return
	}

	if !ip.Equal(network.IP) {
		es = append(es, fmt.Errorf("%q must be a network address, got %q", k, value))
	}

	ones, bits := network.Mask.Size()
	if bits != 32 || ones < subnetIPRangeMinPrefix || ones > subnetIPRangeMaxPrefix {
		es = append(es, fmt.Errorf("%q must be an IPv4 CIDR with a prefix length between /%d and /%d, got %q", k, subnetIPRangeMinPrefix, subnetIPRangeMaxPrefix, value))
	}

	if !cidrWithinRFC1918(network) {
		es = append(es, fmt.Errorf("%q must be an RFC1918 range, got %q", k, value))
	}

	return
}

func cidrWithinRFC1918(network *net.IPNet) bool {
	blocks := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
	}
	for _, block := range blocks {
		_, parent, err := net.ParseCIDR(block)
		if err != nil {
			return false
		}
		if parent.Contains(network.IP) && parent.Contains(lastIP(network)) {
			return true
		}
	}
	return false
}

func lastIP(network *net.IPNet) net.IP {
	last := make(net.IP, len(network.IP))
	for i := range network.IP {
		last[i] = network.IP[i] | ^network.Mask[i]
	}
	return last
}

package vpcsubnet

import "testing"

func TestParseVPCSubnetImportID(t *testing.T) {
	t.Parallel()

	vpcID, subnetID, err := parseVPCSubnetImportID("vpc-id,subnet-id")
	if err != nil {
		t.Fatalf("parseVPCSubnetImportID returned unexpected error: %s", err)
	}
	if vpcID != "vpc-id" || subnetID != "subnet-id" {
		t.Fatalf("parseVPCSubnetImportID = (%q, %q), want (%q, %q)", vpcID, subnetID, "vpc-id", "subnet-id")
	}

	for _, id := range []string{"subnet-id", ",subnet-id", "vpc-id,", "vpc-id,subnet-id,extra"} {
		if _, _, err := parseVPCSubnetImportID(id); err == nil {
			t.Errorf("parseVPCSubnetImportID(%q) accepted an invalid import ID", id)
		}
	}
}

func TestValidateSubnetIPRange(t *testing.T) {
	t.Parallel()

	valid := []string{
		"10.0.0.0/16",
		"10.10.10.0/24",
		"172.16.0.0/16",
		"172.31.5.0/24",
		"192.168.0.0/16",
		"192.168.1.0/24",
	}
	for _, cidr := range valid {
		_, errs := validateSubnetIPRange(cidr, "ip_range")
		if len(errs) > 0 {
			t.Errorf("validateSubnetIPRange(%q) returned unexpected errors: %v", cidr, errs)
		}
	}

	invalid := []string{
		"not-a-cidr",
		"10.0.0.1/24",
		"10.0.0.0/8",
		"10.0.0.0/15",
		"10.0.0.0/25",
		"192.168.1.0/28",
		"172.16.0.0/12",
		"8.8.8.0/24",
		"2001:db8::/32",
	}
	for _, cidr := range invalid {
		_, errs := validateSubnetIPRange(cidr, "ip_range")
		if len(errs) == 0 {
			t.Errorf("validateSubnetIPRange(%q) accepted an invalid range", cidr)
		}
	}
}

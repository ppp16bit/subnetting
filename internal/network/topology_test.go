package network

import (
	"net/netip"
	"testing"
)

func TestDevicesAreGroupedByNetwork(t *testing.T) {
	devices, failures := ParseDevices("pc1=192.168.1.10/26, pc2=192.168.1.20/26; srv=192.168.1.70/26 fd00::5/64", netip.Prefix{}, 0)
	lans := GroupDevices(devices)
	if len(failures) != 0 || len(lans) != 3 || len(lans[0].Devices) != 2 || lans[1].Prefix.String() != "192.168.1.64/26" || lans[2].Devices[0].Name != "pc4" {
		t.Fatalf("%+v %+v", lans, failures)
	}
	for _, lan := range lans {
		if len(lan.Overlaps) != 0 {
			t.Fatal(lan)
		}
	}
}

func TestDeviceIssues(t *testing.T) {
	parent := netip.MustParsePrefix("192.168.1.0/24")
	for text, want := range map[string]string{
		"192.168.1.10":                "",
		"192.168.1.64":                "network address",
		"192.168.1.63":                "broadcast address",
		"192.168.2.10":                "outside 192.168.1.0/24",
		"192.168.2.10/24":             "",
		"10.0.0.0/31":                 "",
		"10.0.0.1/32":                 "",
		"a=192.168.1.9 b=192.168.1.9": "same IP as a",
	} {
		devices, failures := ParseDevices(text, parent, 26)
		if len(failures) != 0 || devices[len(devices)-1].Issue != want {
			t.Fatalf("%s: %+v %+v", text, devices, failures)
		}
	}
	for _, text := range []string{"x", "a=", "1.2.3.4/33", "1.2.3.4/", "fd00::1", "fe80::1%eth0/64"} {
		if devices, failures := ParseDevices(text, parent, 26); len(devices) != 0 || len(failures) != 1 {
			t.Fatalf("accepted %q", text)
		}
	}
	if _, failures := ParseDevices("1.2.3.4", netip.Prefix{}, 0); len(failures) != 1 {
		t.Fatal("accepted a device without any prefix")
	}
}

func TestOverlappingLANs(t *testing.T) {
	devices, _ := ParseDevices("10.0.0.10/24 10.0.0.200/25", netip.Prefix{}, 0)
	lans := GroupDevices(devices)
	if len(lans) != 2 || len(lans[0].Overlaps) != 1 || len(lans[1].Overlaps) != 1 {
		t.Fatalf("%+v", lans)
	}
}

func TestExampleLAN(t *testing.T) {
	for prefix, want := range map[string]int{
		"192.168.1.0/24": 4, "10.0.0.0/30": 2, "10.0.0.0/31": 2, "255.255.255.255/32": 1, "0.0.0.0/0": 4, "fd00::/64": 4, "fd00::1/128": 1, "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/127": 2,
	} {
		lan := ExampleLAN(netip.MustParsePrefix(prefix), 3)
		if len(lan.Devices) != want {
			t.Fatalf("%s: %+v", prefix, lan)
		}
		for _, device := range lan.Devices {
			checked, failures := ParseDevices(device.Addr.String(), lan.Prefix, lan.Prefix.Bits())
			if len(failures) != 0 || checked[0].Issue != "" {
				t.Fatalf("%s: unusable example %+v", prefix, checked)
			}
		}
	}
}

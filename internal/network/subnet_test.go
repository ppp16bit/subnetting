package network

import (
	"encoding/binary"
	"fmt"
	"net"
	"testing"
)

func parseIPv4(input string) (*SubnetInfo, error) {
	n, err := ParseNetwork(input)
	if err != nil {
		return nil, err
	}
	return n.IPv4, nil
}

func TestEveryIPv4Prefix(t *testing.T) {
	for _, address := range []string{"0.0.0.0", "192.168.129.37", "255.255.255.255"} {
		for bits := 0; bits <= 32; bits++ {
			t.Run(fmt.Sprintf("%s/%d", address, bits), func(t *testing.T) {
				got, err := parseIPv4(fmt.Sprintf("%s/%d", address, bits))
				if err != nil {
					t.Fatal(err)
				}
				ip := net.ParseIP(address).To4()
				mask := net.CIDRMask(bits, 32)
				first := ip.Mask(mask)
				last := append(net.IP(nil), first...)
				for i := range last {
					last[i] |= ^mask[i]
				}
				want := SubnetInfo{IP: address, CIDR: bits, Mask: net.IP(mask).String(), Network: first.String(), Broadcast: last.String(), FirstUsable: "N/A", LastUsable: "N/A"}
				if bits <= 30 {
					want.UsableHosts = uint64(1)<<uint(32-bits) - 2
					binary.BigEndian.PutUint32(first, binary.BigEndian.Uint32(first)+1)
					binary.BigEndian.PutUint32(last, binary.BigEndian.Uint32(last)-1)
					want.FirstUsable, want.LastUsable = first.String(), last.String()
				}
				if bits >= 31 {
					want.Broadcast, want.UsableHosts = "N/A", uint64(33-bits)
					want.FirstUsable, want.LastUsable = first.String(), last.String()
				}
				if *got != want {
					t.Fatalf("got %+v; want %+v", *got, want)
				}
				learning := Explain(got)
				if learning.InterestingOctet < 1 || learning.InterestingOctet > 4 || learning.Increment != 256-learning.MaskOctet || learning.IPOctet < learning.BlockStart || learning.IPOctet > learning.BlockEnd {
					t.Fatalf("invalid explanation: %+v", learning)
				}
			})
		}
	}
}

func TestIPv4ParsingAndExplanation(t *testing.T) {
	for _, input := range []string{"192.168.1.1/+24", "192.168.1.1/024", "::ffff:192.168.1.1/24"} {
		got, err := parseIPv4(input)
		if err != nil || got.IP != "192.168.1.1" || got.CIDR != 24 {
			t.Fatalf("%s: %+v %v", input, got, err)
		}
	}
	for _, input := range []string{"", "1.2.3.4", "1.2.3.4/33", "1.2.3.4/-1", "1.2.3.4/a", "1.2.3.999/24", "1.2.3.4/24/1"} {
		if _, err := parseIPv4(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
	r, _ := parseIPv4("192.168.1.129/26")
	l := Explain(r)
	if l.InterestingOctet != 4 || l.MaskOctet != 192 || l.Increment != 64 || l.BlockStart != 128 || l.BlockEnd != 191 {
		t.Fatalf("%+v", l)
	}
	if got := BinaryIPv4("192.168.1.1"); got != "11000000.10101000.00000001.00000001" {
		t.Fatal(got)
	}
	if BinaryIPv4("::1") != "" {
		t.Fatal("accepted IPv6")
	}
}

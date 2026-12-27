package network

import (
	"fmt"
	"net/netip"
	"testing"
)

func TestIPv6Examples(t *testing.T) {
	for _, tc := range []struct{ input, first, last, count string }{
		{"2001:db8::/32", "2001:db8::", "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff", "79228162514264337593543950336"},
		{"2001:db8:1234::/48", "2001:db8:1234::", "2001:db8:1234:ffff:ffff:ffff:ffff:ffff", "1208925819614629174706176"},
		{"fd00::/8", "fd00::", "fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "1329227995784915872903807060280344576"},
		{"::/0", "::", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "340282366920938463463374607431768211456"},
		{"2001:db8::1234/64", "2001:db8::", "2001:db8::ffff:ffff:ffff:ffff", "18446744073709551616"},
		{"::1/127", "::", "::1", "2"},
		{"ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "1"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			n, err := ParseNetwork(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if n.First.String() != tc.first || n.Last.String() != tc.last || n.AddressCount().String() != tc.count || n.IPv4 != nil {
				t.Fatalf("%+v count=%s", n, n.AddressCount())
			}
			count := n.AddressCount()
			count.SetInt64(0)
			if n.AddressCount().String() != tc.count {
				t.Fatal("mutable count escaped")
			}
		})
	}
}

func TestEveryIPv6Prefix(t *testing.T) {
	a := netip.MustParseAddr("fedc:ba98:7654:3210:fedc:ba98:7654:3210")
	for bits := 0; bits <= 128; bits++ {
		n, err := CalculateNetwork(netip.PrefixFrom(a, bits))
		if err != nil {
			t.Fatal(err)
		}
		first, last, original := n.First.As16(), n.Last.As16(), a.As16()
		for bit := 0; bit < 128; bit++ {
			mask := byte(1 << uint(7-bit%8))
			wantFirst, wantLast := byte(0), mask
			if bit < bits {
				wantFirst, wantLast = original[bit/8]&mask, original[bit/8]&mask
			}
			if first[bit/8]&mask != wantFirst || last[bit/8]&mask != wantLast {
				t.Fatalf("/%d bit %d", bits, bit)
			}
		}
		if n.Input != a || !n.Prefix.Contains(a) || !n.Prefix.Contains(n.Last) || n.AddressCount().BitLen() != 129-bits {
			t.Fatalf("/%d: %+v", bits, n)
		}
	}
}

func TestNetworkParsing(t *testing.T) {
	for _, s := range []string{"2001:0DB8:0000:0000:0000:0000:0000:0001/64", "b::/1", "::ffff:192.0.2.1/120", "2001:db8::192.0.2.1/96", " ::1/128 "} {
		if _, err := ParseNetwork(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	for _, s := range []string{"", "::1", "::/129", "::/-1", "::/abc", "::/64/1", "2001::db8::/32", "fe80::1%eth0/64", "[::1]/128", "1.2.3.4/33"} {
		if _, err := ParseNetwork(s); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	n, _ := ParseNetwork("::ffff:192.0.2.1/24")
	if n.IPv4 == nil {
		t.Fatal("lost mapped compatibility")
	}
	n, _ = ParseNetwork("::ffff:192.0.2.1/120")
	if n.IPv4 != nil {
		t.Fatal("unmapped IPv6 prefix")
	}
	if _, err := CalculateNetwork(netip.Prefix{}); err == nil {
		t.Fatal("accepted invalid prefix")
	}
}

func FuzzParseNetwork(f *testing.F) {
	for _, s := range []string{"192.168.1.1/24", "::/0", "2001:db8::/64", "::ffff:192.0.2.1/120", "bad"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := ParseNetwork(s)
		if err != nil {
			return
		}
		if n.Prefix != n.Prefix.Masked() || !n.Prefix.Contains(n.Input) || !n.Prefix.Contains(n.Last) || n.First.Compare(n.Last) > 0 {
			t.Fatal(fmt.Sprint(n))
		}
	})
}

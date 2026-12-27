package network

import (
	"math/big"
	"net/netip"
	"testing"
)

func TestSplit(t *testing.T) {
	for _, parent := range []string{"192.168.1.37/24", "2001:db8:1234::1/48", "::/0"} {
		p := netip.MustParsePrefix(parent)
		s, err := NewSplit(p, p.Bits()+2)
		if err != nil {
			t.Fatal(err)
		}
		page, err := s.Page(big.NewInt(0), 20)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) != 4 || s.Count().String() != "4" {
			t.Fatal(page)
		}
		for i, c := range page {
			if c != c.Masked() || !p.Masked().Contains(c.Addr()) {
				t.Fatal(c)
			}
			if i > 0 {
				prev, _ := CalculateNetwork(page[i-1])
				if prev.Last.Next() != c.Addr() {
					t.Fatal("nonadjacent children")
				}
			}
		}
		tail, err := s.Page(big.NewInt(3), 20)
		if err != nil || len(tail) != 1 {
			t.Fatal(tail, err)
		}
		for _, index := range []*big.Int{nil, big.NewInt(-1), big.NewInt(4)} {
			if _, err := s.Child(index); err == nil {
				t.Fatal("accepted bad index")
			}
		}
		for _, limit := range []int{0, -1, MaxPageSize + 1} {
			if _, err := s.Page(big.NewInt(0), limit); err == nil {
				t.Fatal("accepted bad limit")
			}
		}
		if _, err := NewSplit(p, p.Bits()-1); err == nil {
			t.Fatal("accepted supernet")
		}
		if _, err := NewSplit(p, p.Addr().BitLen()+1); err == nil {
			t.Fatal("accepted invalid child")
		}
		same, _ := NewSplit(p, p.Bits())
		child, _ := same.Child(big.NewInt(0))
		if child != p.Masked() || same.Count().String() != "1" {
			t.Fatal(child)
		}
	}
	s, _ := NewSplit(netip.MustParsePrefix("::/0"), 128)
	final := new(big.Int).Sub(s.Count(), big.NewInt(1))
	page, err := s.Page(final, 20)
	if err != nil || len(page) != 1 || page[0].String() != "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128" {
		t.Fatal(page, err)
	}
	if final.String() != "340282366920938463463374607431768211455" {
		t.Fatal("mutated index")
	}
	cross := new(big.Int).Lsh(big.NewInt(1), 64)
	child, _ := s.Child(cross)
	if child.String() != "0:0:0:1::/128" {
		t.Fatal(child)
	}
}

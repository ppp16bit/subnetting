package network

import (
	"fmt"
	"net"
	"strings"
)

type SubnetInfo struct {
	IP          string
	CIDR        int
	Mask        string
	Network     string
	Broadcast   string
	FirstUsable string
	LastUsable  string
	UsableHosts uint64
}

type LearningInfo struct {
	InterestingOctet int
	IPOctet          int
	MaskOctet        int
	Increment        int
	SubnetStarts     []int
	BlockStart       int
	BlockEnd         int
}

func Explain(info *SubnetInfo) LearningInfo {
	ip := net.ParseIP(info.IP).To4()
	mask := net.ParseIP(info.Mask).To4()

	octet := info.CIDR / 8
	if octet > 3 {
		octet = 3
	}

	ipOctet := int(ip[octet])
	maskOctet := int(mask[octet])
	increment := 256 - maskOctet
	blockStart := (ipOctet / increment) * increment
	blockEnd := min(255, blockStart+increment-1)

	starts := make([]int, 0, 256/increment)
	for start := 0; start < 256; start += increment {
		starts = append(starts, start)
	}

	return LearningInfo{
		InterestingOctet: octet + 1,
		IPOctet:          ipOctet,
		MaskOctet:        maskOctet,
		Increment:        increment,
		SubnetStarts:     starts,
		BlockStart:       blockStart,
		BlockEnd:         blockEnd,
	}
}

func BinaryIPv4(address string) string {
	ip := net.ParseIP(address).To4()
	if ip == nil {
		return ""
	}

	parts := make([]string, len(ip))
	for i, octet := range ip {
		parts[i] = fmt.Sprintf("%08b", octet)
	}
	return strings.Join(parts, ".")
}

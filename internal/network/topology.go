package network

import (
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"strconv"
	"strings"
)

// Device is one machine and the network that its prefix puts it in.
type Device struct {
	Name   string
	Addr   netip.Addr
	Prefix netip.Prefix
	Issue  string // why the address cannot work, or empty
}

// LAN is a group of devices that reach each other without a router.
type LAN struct {
	Prefix   netip.Prefix
	Devices  []Device
	Overlaps []netip.Prefix // other LANs that share addresses with this one
}

type DeviceError struct {
	Token string
	Err   error
}

// ParseDevices reads entries such as "pc1=192.168.1.10/26" separated by commas,
// semicolons, or spaces. The name is optional. So is the prefix length when
// parent is valid: those devices use bits, and must be inside parent.
func ParseDevices(text string, parent netip.Prefix, bits int) ([]Device, []DeviceError) {
	var devices []Device
	var failures []DeviceError
	seen := map[netip.Addr]string{}
	tokens := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(",; \t\n", r) })
	for i, token := range tokens {
		device, err := parseDevice(token, parent, bits)
		if err != nil {
			failures = append(failures, DeviceError{Token: token, Err: err})
			continue
		}
		if device.Name == "" {
			device.Name = fmt.Sprintf("pc%d", i+1)
		}
		if other, exists := seen[device.Addr]; exists && device.Issue == "" {
			device.Issue = "same IP as " + other
		} else if !exists {
			seen[device.Addr] = device.Name
		}
		devices = append(devices, device)
	}
	return devices, failures
}

func parseDevice(token string, parent netip.Prefix, bits int) (Device, error) {
	name, address, named := strings.Cut(token, "=")
	if !named {
		name, address = "", token
	}
	host, length, hasLength := strings.Cut(address, "/")
	addr, err := netip.ParseAddr(host)
	if err != nil || addr.Zone() != "" {
		return Device{}, errors.New("invalid IP address")
	}
	addr = addr.Unmap()
	if hasLength {
		if bits, err = strconv.Atoi(length); err != nil || bits < 0 || bits > addr.BitLen() {
			return Device{}, fmt.Errorf("prefix must be between /0 and /%d", addr.BitLen())
		}
	} else if !parent.IsValid() || parent.Addr().BitLen() != addr.BitLen() {
		return Device{}, errors.New("add a prefix length, such as /24")
	}
	info, err := CalculateNetwork(netip.PrefixFrom(addr, bits))
	if err != nil {
		return Device{}, err
	}
	device := Device{Name: name, Addr: addr, Prefix: info.Prefix}
	switch {
	case !hasLength && !parent.Contains(addr):
		device.Issue = "outside " + parent.String()
	case addr.Is4() && bits <= 30 && addr == info.First:
		device.Issue = "network address"
	case addr.Is4() && bits <= 30 && addr == info.Last:
		device.Issue = "broadcast address"
	}
	return device, nil
}

// GroupDevices puts devices in LANs, in order of first appearance.
func GroupDevices(devices []Device) []LAN {
	var lans []LAN
	index := map[netip.Prefix]int{}
	for _, device := range devices {
		at, exists := index[device.Prefix]
		if !exists {
			at = len(lans)
			index[device.Prefix] = at
			lans = append(lans, LAN{Prefix: device.Prefix})
		}
		lans[at].Devices = append(lans[at].Devices, device)
	}
	for i := range lans {
		for j := range lans {
			if i != j && lans[i].Prefix.Overlaps(lans[j].Prefix) {
				lans[i].Overlaps = append(lans[i].Overlaps, lans[j].Prefix)
			}
		}
	}
	return lans
}

// ExampleLAN fills a network with a gateway and up to hosts further machines.
func ExampleLAN(prefix netip.Prefix, hosts int) LAN {
	prefix = prefix.Masked()
	lan := LAN{Prefix: prefix}
	hostBits := prefix.Addr().BitLen() - prefix.Bits()
	addr, usable := prefix.Addr(), powerOfTwo(hostBits)
	if hostBits >= 2 {
		addr = addr.Next()
		usable.Sub(usable, big.NewInt(2))
	}
	for i := 0; i <= hosts && big.NewInt(int64(i)).Cmp(usable) < 0; i++ {
		name := fmt.Sprintf("pc%d", i)
		if i == 0 && hostBits > 0 {
			name = "gateway"
		} else if i == 0 {
			name = "host"
		}
		lan.Devices = append(lan.Devices, Device{Name: name, Addr: addr, Prefix: prefix})
		addr = addr.Next()
	}
	return lan
}

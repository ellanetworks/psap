package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
)

func (s *SIP) resolveInterface() error {
	if s.Name == "" {
		return nil
	}

	if len(s.Addresses) > 0 {
		return errors.New("sip.name and sip.addresses cannot both be set")
	}

	addrs, err := interfaceAddrs(s.Name)
	if err != nil {
		return fmt.Errorf("sip.name %s: %w", s.Name, err)
	}

	s.Addresses = addrs

	return nil
}

func interfaceAddrs(name string) ([]netip.Addr, error) {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}

	ifaddrs, err := iface.Addrs()
	if err != nil {
		return nil, err
	}

	var addrs []netip.Addr

	for _, ifaddr := range ifaddrs {
		prefix, err := netip.ParsePrefix(ifaddr.String())
		if err != nil {
			continue
		}

		if a := prefix.Addr().Unmap(); !a.IsUnspecified() && !a.IsMulticast() && !a.IsLinkLocalUnicast() {
			addrs = append(addrs, a)
		}
	}

	if len(addrs) == 0 {
		return nil, errors.New("the interface has no usable address")
	}

	return addrs, nil
}

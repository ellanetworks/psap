package api

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
)

const (
	MaxAddresses  = 8
	maxSystemID   = 15
	maxPassword   = 8
	maxNameLength = 63
)

var nameRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

func validName(name string) string {
	if len(name) > maxNameLength || !nameRE.MatchString(name) {
		return fmt.Sprintf("name must be 1 to %d lowercase letters, digits and inner hyphens", maxNameLength)
	}

	return ""
}

func validAddresses(addresses []string) string {
	if len(addresses) == 0 || len(addresses) > MaxAddresses {
		return fmt.Sprintf("addresses must have 1 to %d addresses", MaxAddresses)
	}

	seen := map[string]bool{}

	for _, a := range addresses {
		host, port, err := net.SplitHostPort(a)
		if err != nil || host == "" {
			return fmt.Sprintf("addresses: %q is not host:port", a)
		}

		if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
			return fmt.Sprintf("addresses: %q has no port between 1 and 65535", a)
		}

		if seen[a] {
			return fmt.Sprintf("addresses: %s appears twice", a)
		}

		seen[a] = true
	}

	return ""
}

// SMPP 3.4 section 5.2.1
// SMPP 3.4 section 5.2.2
// SMPP 3.4 section 5.2.3
func validSMPPField(field, value string, minLen, maxLen int) string {
	if len(value) < minLen || len(value) > maxLen {
		return fmt.Sprintf("%s must be %d to %d characters", field, minLen, maxLen)
	}

	for i := range len(value) {
		if value[i] < 0x20 || value[i] > 0x7E {
			return field + " must be printable ASCII"
		}
	}

	return ""
}

func validDigits(field, value string, required bool) string {
	if value == "" && !required {
		return ""
	}

	if len(value) < 1 || len(value) > 20 {
		return field + " must be 1 to 20 digits"
	}

	for i := range len(value) {
		if value[i] < '0' || value[i] > '9' {
			return field + " must be 1 to 20 digits"
		}
	}

	return ""
}

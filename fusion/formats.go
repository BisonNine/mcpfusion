/******************************************************************************
 * Copyright (c) 2025-2026 Tenebris Technologies Inc.                         *
 * Please see LICENSE file for details.                                       *
 ******************************************************************************/

package fusion

import (
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// valueFormat is a "format" the validator enforces on string parameters.
type valueFormat struct {
	// valid reports whether s is in the format.
	valid func(s string) bool
	// expected describes the format to a caller, with an example.
	expected string
}

// uuidPattern is the RFC 9562 string form of a UUID: 32 hexadecimal digits
// in groups of 8-4-4-4-12, either case.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// hostnameLabel is one RFC 1123 host name label.
var hostnameLabel = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// valueFormats are the formats the validator enforces, by name. A format
// that is not here is a hint only.
var valueFormats = map[string]valueFormat{
	"date": {
		valid:    func(s string) bool { _, err := time.Parse(time.DateOnly, s); return err == nil },
		expected: "an RFC 3339 date (YYYY-MM-DD), such as 2026-01-31",
	},
	"date-time": {
		valid:    func(s string) bool { _, err := time.Parse(time.RFC3339Nano, s); return err == nil },
		expected: "an RFC 3339 date and time with a time zone, such as 2026-01-31T14:30:00Z",
	},
	"time": {
		valid:    func(s string) bool { _, err := time.Parse("15:04:05.999999999Z07:00", s); return err == nil },
		expected: "an RFC 3339 time with a time zone, such as 14:30:00Z",
	},
	"email": {
		valid:    validEmail,
		expected: "an email address without a display name, such as alice@example.com",
	},
	"uri": {
		valid:    validAbsoluteURL,
		expected: "an absolute URI with a scheme and a host, such as https://example.com/path",
	},
	"url": {
		valid:    validAbsoluteURL,
		expected: "an absolute URL with a scheme and a host, such as https://example.com/path",
	},
	"uuid": {
		valid:    uuidPattern.MatchString,
		expected: "a UUID, such as 123e4567-e89b-12d3-a456-426614174000",
	},
	"ipv4": {
		valid: func(s string) bool {
			addr, err := netip.ParseAddr(s)
			return err == nil && addr.Is4()
		},
		expected: "an IPv4 address in dotted decimal, such as 192.0.2.1",
	},
	"ipv6": {
		valid: func(s string) bool {
			addr, err := netip.ParseAddr(s)
			return err == nil && addr.Is6() && addr.Zone() == ""
		},
		expected: "an IPv6 address, such as 2001:db8::1",
	},
	"hostname": {
		valid:    validHostname,
		expected: "a host name, such as www.example.com",
	},
}

// validEmail reports whether s is a bare email address (RFC 5322
// addr-spec), with no display name or angle brackets.
func validEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Name == "" && addr.Address == s
}

// validAbsoluteURL reports whether s parses as a URL with a scheme and a
// host.
func validAbsoluteURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme != "" && u.Host != ""
}

// validHostname reports whether s is an RFC 1123 host name: dot-separated
// labels of 1 to 63 letters, digits and hyphens, not starting or ending
// with a hyphen, 253 characters at most, with no trailing dot.
func validHostname(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if !hostnameLabel.MatchString(label) {
			return false
		}
	}
	return true
}

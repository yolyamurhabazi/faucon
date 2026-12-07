package iprestrictions

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
)

type Client struct {
	Address netip.Addr
	Country string
}

type Resolver struct {
	trusted       []netip.Prefix
	countryHeader string
}

func NewResolver(cidrs []string, countryHeader string) (*Resolver, error) {
	resolver := &Resolver{countryHeader: http.CanonicalHeaderKey(strings.TrimSpace(countryHeader))}
	for _, raw := range cidrs {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", raw, err)
		}
		resolver.trusted = append(resolver.trusted, prefix.Masked())
	}
	return resolver, nil
}

func (resolver *Resolver) Resolve(request *http.Request) Client {
	peer := remoteAddress(request.RemoteAddr)
	client := Client{Address: peer}
	if !peer.IsValid() || !resolver.isTrusted(peer) {
		return client
	}
	chain := forwardedAddresses(request.Header.Values("X-Forwarded-For"))
	client.Address = netip.Addr{}
	for index := len(chain) - 1; index >= 0; index-- {
		candidate := chain[index]
		if !resolver.isTrusted(candidate) {
			client.Address = candidate
			break
		}
	}
	if !client.Address.IsValid() && len(chain) > 0 {
		client.Address = chain[0]
	}
	if resolver.countryHeader != "" {
		country := strings.ToUpper(strings.TrimSpace(request.Header.Get(resolver.countryHeader)))
		if len(country) == 2 && country[0] >= 'A' && country[0] <= 'Z' && country[1] >= 'A' && country[1] <= 'Z' {
			client.Country = country
		}
	}
	return client
}

func (resolver *Resolver) CountryEnabled() bool {
	return resolver.countryHeader != "" && len(resolver.trusted) > 0
}
func (resolver *Resolver) isTrusted(address netip.Addr) bool {
	for _, prefix := range resolver.trusted {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}
func remoteAddress(value string) netip.Addr {
	host, _, err := net.SplitHostPort(value)
	if err != nil {
		host = value
	}
	address, _ := netip.ParseAddr(strings.Trim(host, "[]"))
	return address.Unmap()
}
func forwardedAddresses(values []string) []netip.Addr {
	result := make([]netip.Addr, 0, 4)
	for _, value := range values {
		for _, raw := range strings.Split(value, ",") {
			if address, err := netip.ParseAddr(strings.TrimSpace(raw)); err == nil {
				result = append(result, address.Unmap())
			}
		}
	}
	return result
}

func normalizeRule(kind, value string) (string, error) {
	kind, value = strings.ToLower(strings.TrimSpace(kind)), strings.TrimSpace(value)
	switch kind {
	case "full_ip":
		address, err := netip.ParseAddr(value)
		if err != nil {
			return "", err
		}
		if address.Zone() != "" {
			return "", errorsInvalidRule
		}
		return address.Unmap().String(), nil
	case "ip_range":
		if strings.Contains(value, "*") {
			return wildcardPrefix(value)
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return "", err
		}
		return prefix.Masked().String(), nil
	case "country":
		value = strings.ToUpper(value)
		if len(value) != 2 || value[0] < 'A' || value[0] > 'Z' || value[1] < 'A' || value[1] > 'Z' {
			return "", errorsInvalidRule
		}
		return value, nil
	default:
		return "", errorsInvalidRule
	}
}

var errorsInvalidRule = fmt.Errorf("invalid restriction rule")

func wildcardPrefix(value string) (string, error) {
	parts := strings.Split(value, ".")
	if len(parts) != 4 {
		return "", errorsInvalidRule
	}
	bits, addressParts, wildcard := 0, make([]string, 4), false
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "*" {
			wildcard = true
			addressParts[i] = "0"
			continue
		}
		if wildcard {
			return "", errorsInvalidRule
		}
		octet, err := strconv.Atoi(part)
		if err != nil || octet < 0 || octet > 255 {
			return "", errorsInvalidRule
		}
		addressParts[i], bits = fmt.Sprintf("%d", octet), bits+8
	}
	if bits == 32 {
		return "", errorsInvalidRule
	}
	prefix, err := netip.ParsePrefix(strings.Join(addressParts, ".") + fmt.Sprintf("/%d", bits))
	if err != nil {
		return "", err
	}
	return prefix.Masked().String(), nil
}

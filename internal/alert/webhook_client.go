package alert

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

type webhookResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

type webhookDialFunc func(context.Context, string, string) (net.Conn, error)

var webhookMetadataIPs = map[netip.Addr]struct{}{
	netip.MustParseAddr("100.100.100.200"): {},
	netip.MustParseAddr("169.254.169.254"): {},
	netip.MustParseAddr("fd00:ec2::254"):   {},
}

// newWebhookClient is the shared HTTP client for every webhook sender. Its
// dialer validates DNS answers at connection time so a hostname cannot be
// rebound to a link-local or cloud metadata address after URL validation.
func newWebhookClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return newWebhookClientWith(net.DefaultResolver, dialer.DialContext)
}

func newWebhookClientWith(resolver webhookResolver, dial webhookDialFunc) *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				return dialValidatedWebhook(ctx, resolver, dial, network, address)
			},
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func dialValidatedWebhook(ctx context.Context, resolver webhookResolver, dial webhookDialFunc, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if blockedWebhookIP(ip, false) {
			return nil, fmt.Errorf("webhook dial to %s blocked", ip)
		}
		return dial(ctx, network, net.JoinHostPort(ip.String(), port))
	}

	explicitLocalhost := strings.EqualFold(strings.TrimSuffix(host, "."), "localhost")
	addrs, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("webhook dial to %s blocked: DNS returned no addresses", host)
	}

	ips := make([]netip.Addr, 0, len(addrs))
	for _, addr := range addrs {
		ip, ok := netip.AddrFromSlice(addr.IP)
		if !ok {
			return nil, fmt.Errorf("webhook dial to %s blocked: DNS returned an invalid address", host)
		}
		ip = ip.Unmap()
		if blockedWebhookIP(ip, !explicitLocalhost) || (explicitLocalhost && !ip.IsLoopback()) {
			return nil, fmt.Errorf("webhook dial to %s blocked: DNS resolved to %s", host, ip)
		}
		ips = append(ips, ip)
	}

	var lastErr error
	attempted := false
	for _, ip := range ips {
		if network == "tcp4" && !ip.Is4() {
			continue
		}
		if network == "tcp6" && !ip.Is6() {
			continue
		}
		attempted = true
		conn, err := dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if !attempted {
		return nil, fmt.Errorf("webhook dial to %s blocked: no DNS address matches %s", host, network)
	}
	return nil, lastErr
}

func blockedWebhookIP(ip netip.Addr, resolved bool) bool {
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if _, ok := webhookMetadataIPs[ip]; ok {
		return true
	}
	if ip.Is4() {
		ipv4 := ip.As4()
		if ipv4[0] == 0 || ipv4 == [4]byte{255, 255, 255, 255} {
			return true
		}
	}
	return resolved && ip.IsLoopback()
}

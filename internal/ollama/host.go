package ollama

import (
	"cmp"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const (
	defaultAddress = "127.0.0.1:11434"
	defaultPort    = "11434"
	loopback       = "127.0.0.1"
	cloudDomain    = "ollama.com"
)

type (
	Host struct {
		url  string
		name string
	}
)

// ParseHost never quotes the address in its error, because it could hold a password.
func ParseHost(address string) (Host, error) {
	address = cmp.Or(strings.TrimSpace(address), defaultAddress)
	port := defaultPort
	scheme, _, hasScheme := strings.Cut(address, "://")
	if hasScheme {
		port = map[string]string{
			"http":  "80",
			"https": "443",
		}[strings.ToLower(scheme)]
	}
	if !hasScheme {
		address = "http://" + address
	}

	parsed, err := url.Parse(address)
	if err != nil || port == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return Host{}, ErrInvalidHost
	}
	port = cmp.Or(parsed.Port(), port)
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return Host{}, ErrInvalidHost
	}
	name := reachableName(parsed.Hostname())
	if isCloud(name) {
		return Host{}, ErrInvalidHost
	}
	server := url.URL{
		Scheme: parsed.Scheme,
		Host:   net.JoinHostPort(name, port),
	}
	return Host{
		url:  server.String() + strings.TrimRight(parsed.EscapedPath(), "/"),
		name: name,
	}, nil
}

func (h Host) String() string {
	return h.url
}

func (h Host) IsLocal() bool {
	if strings.EqualFold(h.name, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(h.name)
	return err == nil && ip.IsLoopback()
}

// reachableName answers the loopback for a server that listens on every address,
// because OLLAMA_HOST often holds 0.0.0.0 and a client cannot connect to that.
func reachableName(name string) string {
	ip, err := netip.ParseAddr(name)
	if name == "" || (err == nil && ip.IsUnspecified()) {
		return loopback
	}
	return name
}

func isCloud(name string) bool {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	return name == cloudDomain || strings.HasSuffix(name, "."+cloudDomain)
}

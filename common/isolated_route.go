package common

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
)

// RoutePolicy contains routing metadata only. The existing channel owns authentication.
type RoutePolicy struct {
	Alias, Upstream, Group, Channel, BaseURL, InspectionPath string
}

// Read the deployment policy once. The digest pins the exact reviewed bytes.
// Do not include configuration values or parse errors in diagnostics.
var isolatedRoute = sync.OnceValue(func() RoutePolicy {
	return parseRoutePolicy(os.Getenv("ISOLATED_RELAY_POLICY"), os.Getenv("ISOLATED_RELAY_SHA256"))
})

func IsolatedRoute() RoutePolicy { return isolatedRoute() }

func parseRoutePolicy(raw, expected string) RoutePolicy {
	sum := sha256.Sum256([]byte(raw))
	var fields map[string]string
	if hex.EncodeToString(sum[:]) != expected || DecodeStrictJSONObject(strings.NewReader(raw), &fields, 4096) != nil || len(fields) != 6 {
		return RoutePolicy{}
	}
	p := RoutePolicy{
		Alias: fields["alias"], Upstream: fields["upstream"],
		Group: fields["group"], Channel: fields["channel"],
		BaseURL: fields["base_url"], InspectionPath: fields["inspection_path"],
	}
	name := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	if !name.MatchString(p.Alias) || !name.MatchString(p.Group) || !name.MatchString(p.Channel) ||
		p.Group == "auto" || p.Group == "default" || p.Alias == p.Upstream ||
		!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`).MatchString(p.Upstream) ||
		!regexp.MustCompile(`^/[a-z][a-z0-9-]*$`).MatchString(p.InspectionPath) {
		return RoutePolicy{}
	}
	u, err := url.Parse(p.BaseURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery ||
		strings.ContainsAny(p.BaseURL, "#% ") || u.String() != p.BaseURL || strings.HasSuffix(p.BaseURL, "/") || strings.Contains(u.Path, "..") {
		return RoutePolicy{}
	}
	return p
}

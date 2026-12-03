package config

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

type RealtimeConfig struct {
	TrustedProxies                                               []netip.Prefix
	Enabled, Native                                              bool
	Origins                                                      []string
	Connections, Pending, PendingPerIP, PerUser, PerInstallation int
	Instance                                                     string
}

func LoadRealtime(lookup LookupEnv) (c RealtimeConfig, e error) {
	c.Instance = "local"
	for _, v := range []struct {
		key string
		dst *bool
	}{{"WS_ENABLED", &c.Enabled}, {"WS_NATIVE_ENABLED", &c.Native}} {
		raw, ok := lookup(v.key)
		if ok {
			*v.dst, e = strconv.ParseBool(raw)
			if e != nil {
				return c, invalid(v.key, "must be boolean")
			}
		}
	}
	if instance, ok := lookup("INSTANCE_ID"); ok {
		if !validName(instance) {
			return c, invalid("INSTANCE_ID", "invalid instance name")
		}
		c.Instance = instance
	}
	for _, v := range []struct {
		key, def string
		dst      *int
		max      int64
	}{{"WS_MAX_CONNECTIONS", "64", &c.Connections, 4096}, {"WS_MAX_PENDING", "32", &c.Pending, 256}, {"WS_MAX_PENDING_PER_IP", "4", &c.PendingPerIP, 32}, {"WS_MAX_PER_USER", "4", &c.PerUser, 16}, {"WS_MAX_PER_INSTALLATION", "2", &c.PerInstallation, 8}} {
		n, err := integer(lookup, v.key, v.def, 1, v.max)
		if err != nil {
			return c, err
		}
		*v.dst = int(n)
	}
	if raw, ok := lookup("WS_ORIGINS"); ok {
		for _, origin := range strings.Split(raw, ",") {
			u, err := url.Parse(origin)
			if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || strings.ContainsAny(origin, "*# \t\r\n") {
				return c, invalid("WS_ORIGINS", "must be exact HTTPS origins without paths or wildcards")
			}
			c.Origins = append(c.Origins, origin)
		}
	}
	if raw, ok := lookup("WS_TRUSTED_PROXY_CIDRS"); ok {
		for _, entry := range strings.Split(raw, ",") {
			prefix, err := netip.ParsePrefix(entry)
			if err != nil || prefix.Bits() == 0 {
				return c, invalid("WS_TRUSTED_PROXY_CIDRS", "must be explicit bounded proxy CIDRs")
			}
			c.TrustedProxies = append(c.TrustedProxies, prefix.Masked())
		}
	}
	if c.Enabled && len(c.Origins) == 0 && !c.Native {
		return c, invalid("WS_ORIGINS", "browser origins or explicit native policy required")
	}
	return c, nil
}

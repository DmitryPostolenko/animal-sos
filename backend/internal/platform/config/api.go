package config

import (
	"errors"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

func (cfg *Settings) apiSettings() error {
	var err error
	cfg.Mail, err = ReadMail(cfg.Environment)
	if err != nil {
		return err
	}
	if raw := os.Getenv("TRUSTED_PROXY_IPS"); raw != "" {
		for address := range strings.SplitSeq(raw, ",") {
			ip, err := netip.ParseAddr(strings.TrimSpace(address))
			if err != nil || ip.Zone() != "" || ip.IsUnspecified() {
				return errors.New("TRUSTED_PROXY_IPS requires exact proxy IP addresses")
			}
			cfg.TrustedProxyIPs = append(cfg.TrustedProxyIPs, ip.String())
		}
	}
	switch os.Getenv("REPORTS_ENABLED") {
	case "true":
		cfg.ReportsEnabled = true
	case "", "false":
	default:
		return errors.New("REPORTS_ENABLED must be true or false")
	}
	if value, ok := os.LookupEnv("API_DB_POOL_CAP"); ok {
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < 1 {
			return errors.New("API_DB_POOL_CAP must be a positive integer")
		}
		cfg.APIPoolCap = int32(n)
	}
	cfg.WorkerReadyURL = os.Getenv("WORKER_READY_URL")
	endpoint, err := url.Parse(cfg.WorkerReadyURL)
	if err != nil || endpoint.Scheme != "http" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.EscapedPath() != "/readyz" ||
		endpoint.ForceQuery || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return errors.New("WORKER_READY_URL must be an HTTP readiness endpoint")
	}
	return cfg.geocodingSettings()
}

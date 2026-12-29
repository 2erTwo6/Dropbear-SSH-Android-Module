package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type config map[string]string

var fields = strings.Fields("LISTEN_ADDRESS PORT AUTOSTART AUTH_MODE MAX_AUTH_TRIES KEEPALIVE IDLE_TIMEOUT LOCAL_FORWARDING REMOTE_FORWARDING GATEWAY_PORTS")
var hostname = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validAddress(s string) bool {
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		return strings.Contains(s, ":") && net.ParseIP(s[1:len(s)-1]) != nil
	}
	if net.ParseIP(s) != nil {
		return true
	}
	if len(s) > 253 || strings.Trim(s, "0123456789.") == "" {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if !hostname.MatchString(label) {
			return false
		}
	}
	return true
}

func (c config) validate() error {
	for _, key := range fields {
		val := c[key]
		ok := false
		switch key {
		case "LISTEN_ADDRESS":
			ok = validAddress(val)
		case "PORT", "KEEPALIVE", "IDLE_TIMEOUT", "MAX_AUTH_TRIES":
			n, err := strconv.ParseUint(val, 10, 32)
			ok = err == nil && strconv.FormatUint(n, 10) == val
			switch key {
			case "PORT":
				ok = ok && n >= 1 && n <= 65535
			case "MAX_AUTH_TRIES":
				ok = ok && n >= 1 && n <= 20
			default:
				ok = ok && n <= 604800
			}
		case "AUTH_MODE":
			ok = val == "key" || val == "password" || val == "any" || val == "both"
		default:
			ok = val == "0" || val == "1"
		}
		if !ok {
			return fmt.Errorf("invalid %s", key)
		}
	}
	if c["GATEWAY_PORTS"] == "1" && c["REMOTE_FORWARDING"] != "1" {
		return errors.New("GATEWAY_PORTS requires REMOTE_FORWARDING")
	}
	return nil
}

func (c config) apply(lines []string) error {
	seen := map[string]bool{}
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, found := strings.Cut(line, "=")
		keys := []string{key}
		// v1 had a single switch for both directions. Never infer gateway access.
		if key == "ALLOW_PORT_FORWARDING" {
			keys = []string{"LOCAL_FORWARDING", "REMOTE_FORWARDING"}
		}
		for _, k := range keys {
			if _, ok := c[k]; !found || !ok || seen[k] {
				return fmt.Errorf("unknown or duplicate setting at line %d", i+1)
			}
			c[k] = val
			seen[k] = true
		}
	}
	return c.validate()
}

func load() (config, error) {
	c := config{}
	for _, key := range fields {
		c[key] = ""
	}
	for _, path := range []string{filepath.Join(binDir, "..", "config.default"), "config"} {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		// v1 files lack AUTH_MODE and must keep their key-only policy.
		if path == "config" {
			c["AUTH_MODE"] = "key"
		}
		if err = c.apply(strings.Split(string(b), "\n")); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return c, nil
}

func (c config) serialize() []byte {
	var b strings.Builder
	for _, key := range fields {
		fmt.Fprintf(&b, "%s=%s\n", key, c[key])
	}
	return []byte(b.String())
}

func (c config) args() []string {
	addr := strings.TrimSuffix(strings.TrimPrefix(c["LISTEN_ADDRESS"], "["), "]")
	args := []string{"-F", "-r", filepath.Join(dataDir, hostKey), "-D", dataDir, "-p", net.JoinHostPort(addr, c["PORT"]),
		"-P", filepath.Join(dataDir, pidFile), "-K", c["KEEPALIVE"], "-I", c["IDLE_TIMEOUT"], "-T", c["MAX_AUTH_TRIES"]}
	switch c["AUTH_MODE"] {
	case "key":
		args = append(args, "-s")
	case "password":
		args = append(args, "-U")
	case "both":
		args = append(args, "-t")
	}
	if c["LOCAL_FORWARDING"] == "0" {
		args = append(args, "-j")
	}
	if c["REMOTE_FORWARDING"] == "0" {
		args = append(args, "-k")
	}
	if c["GATEWAY_PORTS"] == "1" {
		args = append(args, "-a")
	}
	return args
}

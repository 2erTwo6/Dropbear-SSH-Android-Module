package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func defaults(t *testing.T) config {
	t.Helper()
	b, err := os.ReadFile("../../module/config.default")
	if err != nil {
		t.Fatal(err)
	}
	c := config{}
	for _, key := range fields {
		c[key] = ""
	}
	if err = c.apply(strings.Split(string(b), "\n")); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestStrictSettings(t *testing.T) {
	for _, input := range []string{
		"PORT=0", "PORT=65536", "PORT=+22", "PORT=08", "PORT=1\nPORT=2",
		"LISTEN_ADDRESS=1.2.3.999", "LISTEN_ADDRESS=bad:2222", "LISTEN_ADDRESS=[broken]",
		"LISTEN_ADDRESS=$(id)", "AUTH_MODE=off", "KEEPALIVE=-1", "IDLE_TIMEOUT=999999999999999999999999",
		"AUTOSTART=true", "MAX_AUTH_TRIES=0", "LOCAL_FORWARDING=2", "GATEWAY_PORTS=1",
		"LOCAL_FORWARDING=1\nALLOW_PORT_FORWARDING=0", "UNKNOWN=1",
	} {
		if err := defaults(t).apply(strings.Split(input, "\n")); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestOptions(t *testing.T) {
	c := defaults(t)
	if c["AUTH_MODE"] != "any" || c["AUTOSTART"] != "1" {
		t.Fatal("unexpected first-install settings")
	}
	for _, flag := range []string{"-j", "-k", "127.0.0.1:2222"} {
		if !slices.Contains(c.args(), flag) {
			t.Errorf("missing %s", flag)
		}
	}
	for _, addr := range []string{"::1", "[::1]"} {
		if err := c.apply([]string{"LISTEN_ADDRESS=" + addr}); err != nil || !slices.Contains(c.args(), "[::1]:2222") {
			t.Error(addr, c.args())
		}
	}
	for _, mode := range []string{"key", "password", "any", "both"} {
		if err := c.apply([]string{"AUTH_MODE=" + mode, "REMOTE_FORWARDING=1", "GATEWAY_PORTS=1"}); err != nil {
			t.Fatal(err)
		}
		for flag, wanted := range map[string]bool{"-s": mode == "key", "-U": mode == "password", "-t": mode == "both", "-j": true, "-k": false, "-a": true} {
			if slices.Contains(c.args(), flag) != wanted {
				t.Error(mode, flag, c.args())
			}
		}
	}
}

func TestPasswordInput(t *testing.T) {
	for _, p := range []string{"", "short", "Ax3!Kk9!", strings.Repeat("x", 101), "line break\nmore", "nul\x00in password", "             "} {
		if setPassword([]byte(p)) == nil {
			t.Error("invalid password accepted")
		}
	}
}

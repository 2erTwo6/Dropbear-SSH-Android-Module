package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

const (
	hostKey          = "dropbear_ed25519_host_key"
	keysFile         = "authorized_keys"
	passwordFile     = "password.hash"
	minPasswordBytes = 12
)

// Read terminal input twice with echo off. Pipelines supply exactly one line.
func readPassword() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 103))
		return bytes.TrimSuffix(bytes.TrimSuffix(b, []byte("\n")), []byte("\r")), err
	}
	fmt.Fprint(os.Stderr, "New SSH password: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, err
	}
	fmt.Fprint(os.Stderr, "Confirm: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	defer clear(second)
	if err != nil || !bytes.Equal(b, second) {
		clear(b)
		return nil, errors.New("passwords do not match")
	}
	return b, nil
}

// Rejection sampling keeps all generated passwords that meet the
// four character-class requirements equally likely, with no fixed positions.
func initialPassword() ([]byte, error) {
	const upper = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	const lower = "abcdefghijkmnopqrstuvwxyz"
	const digits = "23456789"
	const symbols = "!@#$^&*+-_=?.,:~"
	const alphabet = upper + lower + digits + symbols
	limit := big.NewInt(int64(len(alphabet)))
	p := make([]byte, minPasswordBytes)
	for {
		for i := range p {
			n, err := rand.Int(rand.Reader, limit)
			if err != nil {
				return nil, err
			}
			p[i] = alphabet[n.Int64()]
		}
		if bytes.ContainsAny(p, upper) && bytes.ContainsAny(p, lower) &&
			bytes.ContainsAny(p, digits) && bytes.ContainsAny(p, symbols) {
			return p, nil
		}
	}
}

// Callers clear p after any one-time installer output.
func setPassword(p []byte) error {
	if len(p) < minPasswordBytes || len(p) > 100 || bytes.ContainsAny(p, "\x00\r\n") || len(bytes.TrimSpace(p)) == 0 {
		return fmt.Errorf("use %d–100 bytes, no line breaks or NUL", minPasswordBytes)
	}
	// Keep DBA1 parameters in sync with verify_password in the Dropbear patch.
	salt := make([]byte, 16)
	rand.Read(salt)
	hash := argon2.IDKey(p, salt, 2, 19456, 1, 32)
	return replace(passwordFile, append(append([]byte("DBA1"), salt...), hash...))
}

func hasPassword() bool {
	info, err := os.Lstat(passwordFile)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 52 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return false
	}
	b, err := os.ReadFile(passwordFile)
	return err == nil && len(b) == 52 && string(b[:4]) == "DBA1"
}

type keyInfo struct {
	Fingerprint string
	Comment     string
	Type        string
}

func parseKey(line string, allowOptions bool) (keyInfo, error) {
	var info keyInfo
	if len(line) >= 3000 || strings.ContainsAny(line, "\x00\r\n") {
		return info, errors.New("expected one public key")
	}
	k, comment, options, rest, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil || len(rest) > 0 || (!allowOptions && len(options) > 0) {
		return info, errors.New("expected an OpenSSH public key")
	}
	switch k.Type() {
	case ssh.KeyAlgoED25519, ssh.KeyAlgoRSA, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoSKECDSA256, ssh.KeyAlgoSKED25519:
	default:
		return info, fmt.Errorf("unsupported key type %s", k.Type())
	}
	return keyInfo{ssh.FingerprintSHA256(k), comment, k.Type()}, nil
}

func readKeys() ([]keyInfo, error) {
	b, err := os.ReadFile(keysFile)
	if err != nil {
		return nil, err
	}
	keys := []keyInfo{}
	for i, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		line = strings.TrimSpace(line)
		if i >= 300 {
			return nil, errors.New("authorized_keys exceeds Dropbear's 300 line limit")
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, err := parseKey(line, true)
		if err != nil {
			return nil, fmt.Errorf("authorized_keys line %d: %w", i+1, err)
		}
		keys = append(keys, key)
	}
	return keys, nil
}

func editKeys(remove string, raw []byte) error {
	keys, err := readKeys()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(keysFile)
	if err != nil {
		return err
	}
	if remove == "" {
		line := strings.TrimSpace(string(raw))
		key, err := parseKey(line, false)
		if err != nil {
			return err
		}
		for _, item := range keys {
			if item.Fingerprint == key.Fingerprint {
				return errors.New("key already authorized")
			}
		}
		b = bytes.TrimRight(b, "\r\n")
		if bytes.Count(b, []byte("\n")) >= 299 {
			return errors.New("authorized_keys is full")
		}
		if len(b) > 0 {
			b = append(b, '\n')
		}
		return replace(keysFile, append(b, line+"\n"...))
	}
	var kept []string
	found := false
	for _, line := range strings.Split(string(b), "\n") {
		key, err := parseKey(strings.TrimSpace(line), true)
		if err == nil && key.Fingerprint == remove {
			found = true
			continue
		}
		kept = append(kept, line)
	}
	if !found {
		return errors.New("unknown key fingerprint")
	}
	return replace(keysFile, []byte(strings.Join(kept, "\n")))
}

func generateHostKey() error {
	dir, err := os.MkdirTemp(".", ".host-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "key")
	if err = exec.Command(filepath.Join(binDir, "dropbearkey"), "-t", "ed25519", "-f", path).Run(); err != nil {
		return fmt.Errorf("host key generation: %w", err)
	}
	if err = os.Chmod(path, 0600); err != nil {
		return err
	}
	return os.Rename(path, hostKey)
}

func fingerprint() (string, error) {
	out, err := exec.Command(filepath.Join(binDir, "dropbearkey"), "-y", "-f", hostKey).Output()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(line, "ssh-ed25519 ") {
				key, err := parseKey(line, false)
				return key.Fingerprint, err
			}
		}
	}
	return "", errors.New("missing or invalid Ed25519 host key")
}

func (c config) ready() error {
	if _, err := fingerprint(); err != nil {
		return err
	}
	keys, err := readKeys()
	if c["AUTH_MODE"] != "password" && err != nil {
		return err
	}
	return c.checkCredentials(len(keys) > 0, hasPassword())
}

func (c config) checkCredentials(hasKey, hasPass bool) error {
	mode := c["AUTH_MODE"]
	if !hasKey && (mode == "key" || mode == "both" || (mode == "any" && !hasPass)) {
		return errors.New("add a public key with sshctl key-add first")
	}
	if !hasPass && (mode == "password" || mode == "both") {
		return errors.New("set a password with sshctl passwd first")
	}
	return nil
}

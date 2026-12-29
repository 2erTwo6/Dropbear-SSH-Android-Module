// sshctl runs locally as root. No RPC listener or shell evaluation is involved.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

var dataDir = "/data/adb/dropbear-ksu"
var binDir string

const usage = `sshctl init | status | check | start | stop | restart | toggle
sshctl config | set KEY=VALUE ...
sshctl passwd | passwd-clear | key-add < client.pub | key-remove SHA256:...
sshctl host-rotate | log | log-clear`

func replace(path string, b []byte) error {
	f, err := os.CreateTemp(".", ".sshctl-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func initData() error {
	// An upgrade, reinstall or explicit passwd-clear must never create a password.
	entries, err := os.ReadDir(".")
	if err != nil {
		return err
	}
	fresh := len(entries) == 1 && entries[0].Name() == ".lock"
	for _, name := range []string{"config", keysFile, hostKey, passwordFile} {
		if _, err := os.Stat(name); err == nil {
			if err = os.Chmod(name, 0600); err != nil {
				return err
			}
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		switch name {
		case "config":
			b, err := os.ReadFile(filepath.Join(binDir, "..", "config.default"))
			if err != nil {
				return err
			}
			if err = replace(name, b); err != nil {
				return err
			}
		case keysFile:
			if err := replace(name, nil); err != nil {
				return err
			}
		case hostKey:
			if err := generateHostKey(); err != nil {
				return err
			}
		}
	}
	fp, err := fingerprint()
	if err != nil {
		return err
	}
	fmt.Println("Host key:", fp)
	if !fresh {
		return nil
	}
	password, err := initialPassword()
	if err != nil {
		return err
	}
	defer clear(password)
	if err = writePasswordHash(password); err != nil {
		return err
	}
	_, err = fmt.Printf("Initial SSH password: %s\n", password)
	return err
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" {
		fmt.Println(usage)
		return nil
	}
	op := args[0]
	validArgs := len(args) == 1
	switch op {
	case "key-remove":
		validArgs = len(args) == 2 && args[1] != ""
	case "set":
		validArgs = len(args) > 1
	}
	if !validArgs {
		return errors.New(usage)
	}
	var err error
	var password, publicKey []byte
	// Do not hold the service lock while waiting on input from a terminal.
	if op == "key-add" {
		publicKey, err = io.ReadAll(io.LimitReader(os.Stdin, 3002))
		if err != nil {
			return err
		}
		if len(publicKey) >= 3002 {
			return errors.New("public key line too long")
		}
	}
	if op == "passwd" {
		password, err = readPassword()
		if err != nil {
			return err
		}
		defer clear(password)
	}
	syscall.Umask(0077)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	binDir = filepath.Dir(exe)
	if op == "init" {
		if err = os.MkdirAll(dataDir, 0700); err != nil {
			return err
		}
		if err = os.Chmod(dataDir, 0700); err != nil {
			return err
		}
	}
	if err = os.Chdir(dataDir); err != nil {
		return err
	}
	lock, err := os.OpenFile(".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("sshctl busy, try again")
	}
	switch op {
	case "init":
		return initData()
	case "passwd":
		return setPassword(password)
	case "passwd-clear":
		return os.Remove(passwordFile)
	case "key-add":
		return editKeys("", publicKey)
	case "key-remove":
		return editKeys(args[1], nil)
	case "host-rotate":
		return generateHostKey()
	case "start", "boot", "restart":
		return start(op == "restart", op == "boot")
	case "stop":
		return stop()
	case "toggle":
		pids, err := processes()
		if err != nil {
			return err
		}
		if len(pids) > 0 {
			return stop()
		}
		return start(false, false)
	case "status":
		return json.NewEncoder(os.Stdout).Encode(inspect())
	case "log":
		fmt.Print(inspect().Log)
		return nil
	case "log-clear":
		if err = os.WriteFile(logFile, nil, 0600); err != nil {
			return err
		}
		if err = os.Remove(logFile + ".1"); os.IsNotExist(err) {
			return nil
		}
		return err
	case "config", "set", "check":
		c, err := load()
		if err != nil {
			return err
		}
		if op == "check" {
			return c.ready()
		}
		if op == "set" {
			if err = c.apply(args[1:]); err != nil {
				return err
			}
			if err = replace("config", c.serialize()); err != nil {
				return err
			}
		}
		_, err = os.Stdout.Write(c.serialize())
		return err
	}
	return errors.New(usage)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "sshctl:", err)
		os.Exit(1)
	}
}

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	pidFile = "dropbear.pid"
	logFile = "dropbear.log"
)

func owned(pid int) bool {
	if pid <= 1 {
		return false
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	return err == nil && strings.TrimSuffix(exe, " (deleted)") == filepath.Join(binDir, "dropbear")
}

func listener() int {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if !owned(pid) {
		return 0
	}
	return pid
}

// Sessions detach from the listener and can outlive a lost PID file.
func processes() ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil && owned(pid) {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

func stop() error {
	deadline := time.Now().Add(3 * time.Second)
	for {
		pids, err := processes()
		if err != nil {
			return err
		}
		if len(pids) == 0 {
			os.Remove(pidFile)
			os.Remove("active.config")
			fmt.Println("Stopped")
			return nil
		}
		sig := syscall.SIGTERM
		if time.Now().After(deadline) {
			sig = syscall.SIGKILL
		}
		if time.Since(deadline) > time.Second {
			return fmt.Errorf("Dropbear still running: %v", pids)
		}
		for _, pid := range pids {
			if owned(pid) {
				if err = syscall.Kill(pid, sig); err != nil && err != syscall.ESRCH {
					return err
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func start(restart, boot bool) error {
	c, err := load()
	if err != nil {
		return err
	}
	if boot && c["AUTOSTART"] == "0" {
		return nil
	}
	if !restart && listener() != 0 {
		fmt.Println("Already running")
		return nil
	}
	if err = c.ready(); err != nil {
		return err
	}
	if restart {
		if err = stop(); err != nil {
			return err
		}
	} else if pids, err := processes(); err != nil || len(pids) > 0 {
		return errors.New("untracked Dropbear processes, use restart")
	}
	if info, err := os.Stat(logFile); err == nil && info.Size() >= 1<<20 {
		if err = os.Rename(logFile, logFile+".1"); err != nil {
			return err
		}
	}
	log, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	if err = replace("active.config", c.serialize()); err != nil {
		return err
	}
	os.Remove(pidFile)
	cmd := exec.Command(filepath.Join(binDir, "dropbear"), c.args()...)
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err = cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	// Only Dropbear writes the PID file, after it has bound a listening socket.
	deadline := time.After(5 * time.Second)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return fmt.Errorf("Dropbear exited during startup, see %s/%s", dataDir, logFile)
		case <-deadline:
			cmd.Process.Kill()
			<-done
			return errors.New("Dropbear startup timed out")
		case <-tick.C:
			if listener() == cmd.Process.Pid {
				fmt.Printf("Listening on %s port %s (PID %d)\n", c["LISTEN_ADDRESS"], c["PORT"], cmd.Process.Pid)
				return nil
			}
		}
	}
}

type status struct {
	PID             int
	Sessions        int
	Config          config
	Active          config
	Keys            []keyInfo
	PasswordSet     bool
	HostFingerprint string
	Problems        []string
	Log             string
}

func inspect() status {
	var s status
	report := func(err error) {
		if err != nil {
			s.Problems = append(s.Problems, err.Error())
		}
	}
	pids, err := processes()
	report(err)
	s.PID = listener()
	for _, pid := range pids {
		if pid != s.PID {
			s.Sessions++
		}
	}
	s.Config, err = load()
	report(err)
	if s.PID != 0 {
		if b, err := os.ReadFile("active.config"); err == nil {
			active := config{}
			for _, k := range fields {
				active[k] = ""
			}
			if active.apply(strings.Split(string(b), "\n")) == nil {
				s.Active = active
			}
		}
	}
	s.HostFingerprint, err = fingerprint()
	report(err)
	s.Keys, err = readKeys()
	report(err)
	s.PasswordSet = hasPassword()
	if s.Config != nil && len(s.Problems) == 0 {
		report(s.Config.checkCredentials(len(s.Keys) > 0, s.PasswordSet))
	}
	if f, err := os.Open(logFile); err == nil {
		defer f.Close()
		if _, err = f.Seek(-8192, io.SeekEnd); err != nil {
			f.Seek(0, io.SeekStart)
		}
		b, _ := io.ReadAll(io.LimitReader(f, 8192))
		s.Log = string(b)
	}
	return s
}

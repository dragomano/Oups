package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const portableUpdateCommand = "--apply-portable-update"
const portableUpdateStageEnv = "OUPS_PORTABLE_UPDATE_STAGE"
const portableUpdateFailedEnv = "OUPS_PORTABLE_UPDATE_FAILED"

func portableUpdateStartup() bool {
	if len(os.Args) == 5 && os.Args[1] == portableUpdateCommand {
		if err := runPortableUpdateHelper(os.Args[2], os.Args[3], os.Args[4]); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	stage := os.Getenv(portableUpdateStageEnv)
	failed := os.Getenv(portableUpdateFailedEnv) == "true"
	_ = os.Unsetenv(portableUpdateStageEnv)
	_ = os.Unsetenv(portableUpdateFailedEnv)
	if executable, err := os.Executable(); err == nil && isPortableUpdateStage(stage, filepath.Dir(executable)) {
		// The helper is running from this directory. Windows releases its file
		// lock after the helper exits, which can be after the new app starts.
		go func() {
			for range 30 {
				if os.RemoveAll(stage) == nil {
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
		}()
	}
	return failed
}

func isPortableUpdateStage(stage, parent string) bool {
	return filepath.IsAbs(stage) && strings.EqualFold(filepath.Dir(stage), parent) &&
		strings.HasPrefix(filepath.Base(stage), portableUpdatePrefix)
}

func startPortableUpdate(stage, executable string) error {
	target, err := os.Executable()
	if err != nil {
		return err
	}
	if !isPortableUpdateStage(stage, filepath.Dir(target)) {
		return errors.New("invalid portable update directory")
	}
	root, err := os.OpenRoot(filepath.Dir(target))
	if err != nil {
		return err
	}
	defer root.Close()
	helper := filepath.Join(filepath.Base(stage), "helper.exe")
	ready := filepath.Join(filepath.Base(stage), "ready")
	for _, file := range []string{helper, ready} {
		if err := os.Remove(filepath.Join(filepath.Dir(target), file)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	// Run a copy so replacing the original executable does not depend on
	// Windows allowing a rename of the image that is still mapped.
	if err := backupPortableFile(root, filepath.Base(target), helper); err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(stage, "helper.exe"), portableUpdateCommand, strconv.Itoa(os.Getpid()), filepath.Base(target), executable)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return fmt.Errorf("portable update helper exited before signalling readiness: %v", err)
		case <-deadline.C:
			_ = cmd.Process.Kill()
			<-done
			return errors.New("portable update helper did not signal readiness")
		case <-tick.C:
			if _, err := root.Stat(ready); err == nil {
				return nil
			}
		}
	}
}

func runPortableUpdateHelper(parentPID, targetName, executable string) error {
	pid, err := strconv.ParseUint(parentPID, 10, 32)
	if err != nil || pid == 0 {
		return errors.New("invalid portable update parent PID")
	}
	if !validPortableExecutable(targetName) || !validPortableExecutable(executable) {
		return errors.New("invalid portable update executable")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	stage := filepath.Dir(self)
	install := filepath.Dir(stage)
	if !isPortableUpdateStage(stage, install) || filepath.Base(self) != "helper.exe" {
		return errors.New("invalid portable update helper path")
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	if err := os.WriteFile(filepath.Join(stage, "ready"), nil, 0600); err != nil {
		return err
	}
	if result, err := windows.WaitForSingleObject(process, 30_000); err != nil || result != windows.WAIT_OBJECT_0 {
		_ = os.Remove(filepath.Join(stage, "ready"))
		return fmt.Errorf("waiting for Oups to exit: %d, %v", result, err)
	}
	launch := func(target, cleanup string, failed bool) error {
		cmd := exec.Command(target)
		cmd.Env = append(os.Environ(), portableUpdateStageEnv+"="+cleanup, portableUpdateFailedEnv+"="+strconv.FormatBool(failed))
		if err := cmd.Start(); err != nil {
			return err
		}
		_ = cmd.Process.Release()
		return nil
	}
	target := filepath.Join(install, targetName)
	restored, err := applyPortableUpdate(stage, target, executable, func(target string) error {
		return launch(target, stage, false)
	})
	if err == nil {
		return nil
	}
	cleanup := ""
	if restored {
		cleanup = stage
	}
	_ = os.WriteFile(filepath.Join(stage, "failure.log"), []byte(err.Error()), 0600)
	return errors.Join(err, launch(target, cleanup, true))
}

func validPortableExecutable(name string) bool {
	return filepath.IsLocal(name) && filepath.Base(name) == name && strings.EqualFold(filepath.Ext(name), ".exe")
}

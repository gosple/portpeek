//go:build windows && portpeek_gui

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestDesktopDuplicateDuringSlowStartup(t *testing.T) {
	className := fmt.Sprintf("PortPeek.Test.Starting.%d.%d", os.Getpid(), time.Now().UnixNano())
	// Hold the first instance's marker without creating its window.
	mutex, err := windows.CreateMutex(nil, false, desktopText(`Local\`+className+".Instance"))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(mutex)

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	duplicate := exec.CommandContext(ctx, executable, "-test.run=^TestDesktopFixtureProcess$")
	duplicate.Env = append(os.Environ(), "PORTPEEK_GUI_TEST_CLASS="+className)
	if output, err := duplicate.CombinedOutput(); err != nil {
		t.Fatalf("duplicate launch during startup: %v\n%s", err, output)
	}
}

func TestDesktopSingleInstanceAcrossProcesses(t *testing.T) {
	if os.Getenv("PORTPEEK_GUI_INTERACTIVE_TEST") != "1" {
		t.Skip("requires a Windows desktop and notification area")
	}
	className := fmt.Sprintf("PortPeek.Test.Instance.%d.%d", os.Getpid(), time.Now().UnixNano())
	t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, `Software\`+className) })
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	type child struct {
		cmd    *exec.Cmd
		done   chan struct{}
		err    error
		output bytes.Buffer
	}
	start := func() *child {
		t.Helper()
		c := &child{cmd: exec.Command(executable, "-test.run=^TestDesktopFixtureProcess$"), done: make(chan struct{})}
		c.cmd.Env = append(os.Environ(), "PORTPEEK_GUI_TEST_CLASS="+className)
		c.cmd.Stdout, c.cmd.Stderr = &c.output, &c.output
		if err := c.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() {
			c.err = c.cmd.Wait()
			close(c.done)
		}()
		t.Cleanup(func() {
			select {
			case <-c.done:
			default:
				c.cmd.Process.Kill()
				<-c.done
			}
		})
		return c
	}
	waitExit := func(c *child) {
		t.Helper()
		select {
		case <-c.done:
			if c.err != nil {
				t.Fatalf("fixture %d exited: %v\n%s", c.cmd.Process.Pid, c.err, &c.output)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("fixture %d did not exit", c.cmd.Process.Pid)
		}
	}
	waitWindow := func(visible bool, wantPID int) (win.HWND, int) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
			hwnd := win.FindWindow(desktopText(className), nil)
			var pid uint32
			if hwnd != 0 && win.GetWindowThreadProcessId(hwnd, &pid) != 0 &&
				(wantPID == 0 || int(pid) == wantPID) && win.IsWindowVisible(hwnd) == visible {
				return hwnd, int(pid)
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for fixture window (visible=%t, pid=%d)", visible, wantPID)
		return 0, 0
	}

	// Start both processes before waiting for either one to register its window.
	owner, duplicate := start(), start()
	hwnd, pid := waitWindow(true, 0)
	if pid == duplicate.cmd.Process.Pid {
		owner, duplicate = duplicate, owner
	}
	if pid != owner.cmd.Process.Pid {
		t.Fatalf("unexpected owner %d for %s", pid, className)
	}
	waitExit(duplicate)
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	waitWindow(false, pid)
	waitExit(start())
	if restored, _ := waitWindow(true, pid); restored != hwnd {
		t.Fatalf("relaunch replaced window %#x with %#x", hwnd, restored)
	}
	win.PostMessage(hwnd, win.WM_COMMAND, menuExit, 0)
	waitExit(owner)

	restarted := start()
	hwnd, _ = waitWindow(true, restarted.cmd.Process.Pid)
	win.PostMessage(hwnd, win.WM_COMMAND, menuExit, 0)
	waitExit(restarted)
}

//go:build windows

package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestWindowsStopProcess(t *testing.T) {
	if os.Getenv("NANO_TEST_WAIT_FOR_STOP") == "1" {
		fmt.Println("ready")
		time.Sleep(30 * time.Second)
		return
	}

	stopProcess(nil, nil, 0)
	stopProcess(&exec.Cmd{}, nil, 0)

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestWindowsStopProcess$")
	cmd.Env = append(os.Environ(), "NANO_TEST_WAIT_FOR_STOP=1")
	configureProcess(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scan := bufio.NewScanner(stdout)
	if !scan.Scan() || scan.Text() != "ready" {
		cancel()
		_ = cmd.Wait()
		t.Fatalf("child not ready: %q (%v)", scan.Text(), scan.Err())
	}

	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	// Windows cannot deliver os.Interrupt. The fallback must kill and reap
	// the live process without relying on the context timeout.
	stopProcess(cmd, exited, 50*time.Millisecond)
	select {
	case <-exited:
		var exitErr *exec.ExitError
		if ctx.Err() != nil || !errors.As(waitErr, &exitErr) {
			t.Fatalf("expected forced exit: wait=%v context=%v", waitErr, ctx.Err())
		}
	default:
		t.Fatal("stop returned before Wait")
	}
	stopProcess(cmd, exited, time.Second)
}

func TestWindowsDevContext(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx, stop := devNotifyContext(parent)
	defer stop()
	if ctx.Err() != nil {
		t.Fatal("unexpected early shutdown")
	}
	cancel()
	select {
	case <-ctx.Done():
		if ctx.Err() != context.Canceled {
			t.Fatal(ctx.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("parent cancellation ignored")
	}
}

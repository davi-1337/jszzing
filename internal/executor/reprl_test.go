package executor

import (
	"context"
	"encoding/binary"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestREPRLRunnerWithFakeTarget(t *testing.T) {
	r, err := NewREPRL(Options{
		Target:  os.Args[0],
		Args:    []string{"-test.run=TestFakeREPRLTarget"},
		Env:     map[string]string{"JSZZING_FAKE_REPRL": "1"},
		WorkDir: t.TempDir(),
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	result, err := r.Run(context.Background(), "PRINT\n1 + 1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeSucceeded {
		t.Fatalf("outcome = %s, want %s", result.Outcome, OutcomeSucceeded)
	}
	if !strings.Contains(result.Fuzzout, "fake-print") {
		t.Fatalf("missing fuzzout: %#v", result)
	}

	result, err = r.Run(context.Background(), "FAIL")
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeFailed || result.Status != 1 {
		t.Fatalf("failed result = %#v", result)
	}
}

func TestREPRLRunnerDetectsCrash(t *testing.T) {
	r, err := NewREPRL(Options{
		Target:  os.Args[0],
		Args:    []string{"-test.run=TestFakeREPRLTarget"},
		Env:     map[string]string{"JSZZING_FAKE_REPRL": "1"},
		WorkDir: t.TempDir(),
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	result, err := r.Run(context.Background(), "CRASH")
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeCrashed || result.Signal != syscall.SIGKILL {
		t.Fatalf("crash result = %#v", result)
	}
}

func TestFakeREPRLTarget(t *testing.T) {
	if os.Getenv("JSZZING_FAKE_REPRL") != "1" {
		return
	}
	ctrlRead := os.NewFile(fdCtrlRead, "ctrl-read")
	ctrlWrite := os.NewFile(fdCtrlWrite, "ctrl-write")
	dataRead := os.NewFile(fdDataRead, "data-read")
	dataWrite := os.NewFile(fdDataWrite, "data-write")

	_, _ = ctrlWrite.Write([]byte("HELO"))
	var helo [4]byte
	if _, err := io.ReadFull(ctrlRead, helo[:]); err != nil || string(helo[:]) != "HELO" {
		os.Exit(70)
	}

	for {
		var action [4]byte
		if _, err := io.ReadFull(ctrlRead, action[:]); err != nil {
			os.Exit(0)
		}
		if string(action[:]) != "exec" {
			os.Exit(71)
		}
		var sizeBytes [8]byte
		if _, err := io.ReadFull(ctrlRead, sizeBytes[:]); err != nil {
			os.Exit(72)
		}
		size := binary.LittleEndian.Uint64(sizeBytes[:])
		buf := make([]byte, size)
		if _, err := io.ReadFull(dataRead, buf); err != nil {
			os.Exit(73)
		}
		script := string(buf)
		if strings.Contains(script, "CRASH") {
			_ = syscall.Kill(syscall.Getpid(), syscall.SIGKILL)
			time.Sleep(time.Second)
		}
		if strings.Contains(script, "PRINT") {
			_, _ = dataWrite.Write([]byte("fake-print\n"))
		}
		var status int32
		if strings.Contains(script, "FAIL") {
			status = 1
		}
		var out [4]byte
		binary.LittleEndian.PutUint32(out[:], uint32(status))
		_, _ = ctrlWrite.Write(out[:])
	}
}

package executor

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	MaxDataSize = 16 << 20

	fdCtrlRead  = 100
	fdCtrlWrite = 101
	fdDataRead  = 102
	fdDataWrite = 103
)

type Outcome string

const (
	OutcomeSucceeded Outcome = "succeeded"
	OutcomeFailed    Outcome = "failed"
	OutcomeCrashed   Outcome = "crashed"
	OutcomeTimedOut  Outcome = "timed_out"
)

type Options struct {
	Target             string
	Args               []string
	Env                map[string]string
	WorkDir            string
	Timeout            time.Duration
	MaxExecsPerProcess int
}

type Result struct {
	Outcome    Outcome
	Status     int
	Signal     syscall.Signal
	Duration   time.Duration
	Fuzzout    string
	Stdout     string
	Stderr     string
	FreshSpawn bool
}

type Runner struct {
	options Options
	tmpDir  string

	script *os.File
	fuzz   *os.File
	stdout *os.File
	stderr *os.File

	ctrlIn  *os.File
	ctrlOut *os.File
	pid     int
	execs   int
}

func NewREPRL(options Options) (*Runner, error) {
	if options.Target == "" {
		return nil, errors.New("target is required")
	}
	if !filepath.IsAbs(options.Target) {
		abs, err := filepath.Abs(options.Target)
		if err != nil {
			return nil, err
		}
		options.Target = abs
	}
	if options.Timeout <= 0 {
		options.Timeout = 500 * time.Millisecond
	}
	if options.MaxExecsPerProcess <= 0 {
		options.MaxExecsPerProcess = 10000
	}
	base := options.WorkDir
	if base == "" {
		base = os.TempDir()
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, err
	}
	tmpDir, err := os.MkdirTemp(base, "reprl-")
	if err != nil {
		return nil, err
	}
	r := &Runner{options: options, tmpDir: tmpDir}
	if err := r.openChannels(); err != nil {
		_ = r.Close()
		return nil, err
	}
	return r, nil
}

func (r *Runner) Run(ctx context.Context, script string) (Result, error) {
	if len(script) > MaxDataSize {
		return Result{Outcome: OutcomeTimedOut}, fmt.Errorf("script is larger than %d bytes", MaxDataSize)
	}
	freshSpawn := false
	if r.pid == 0 || r.execs >= r.options.MaxExecsPerProcess {
		r.killChild()
		if err := r.spawn(); err != nil {
			return Result{}, err
		}
		freshSpawn = true
	}

	if err := r.resetChannels(); err != nil {
		return Result{}, err
	}
	if _, err := r.script.WriteAt([]byte(script), 0); err != nil {
		return Result{}, err
	}
	if _, err := r.script.Seek(0, io.SeekStart); err != nil {
		return Result{}, err
	}

	start := time.Now()
	if _, err := r.ctrlOut.Write([]byte("exec")); err != nil {
		r.killChild()
		return Result{}, err
	}
	var size [8]byte
	binary.LittleEndian.PutUint64(size[:], uint64(len(script)))
	if _, err := r.ctrlOut.Write(size[:]); err != nil {
		r.killChild()
		return Result{}, err
	}

	timeout := r.options.Timeout
	if deadline, ok := ctx.Deadline(); ok {
		if left := time.Until(deadline); left < timeout {
			timeout = left
		}
	}

	statusCh := make(chan statusRead, 1)
	go func() {
		var status [4]byte
		_, err := io.ReadFull(r.ctrlIn, status[:])
		statusCh <- statusRead{status: int(int32(binary.LittleEndian.Uint32(status[:]))), err: err}
	}()

	var read statusRead
	select {
	case read = <-statusCh:
	case <-ctx.Done():
		r.killChild()
		return Result{Outcome: OutcomeTimedOut, Duration: time.Since(start)}, ctx.Err()
	case <-time.After(timeout):
		r.killChild()
		return Result{Outcome: OutcomeTimedOut, Duration: time.Since(start)}, nil
	}

	result := Result{Duration: time.Since(start), FreshSpawn: freshSpawn}
	if read.err != nil {
		r.fillOutput(&result)
		result.Outcome = OutcomeCrashed
		r.collectExit(&result)
		r.pid = 0
		r.execs = 0
		r.closeControl()
		return result, nil
	}

	r.execs++
	result.Status = read.status & 0xffff
	if result.Status == 0 {
		result.Outcome = OutcomeSucceeded
	} else {
		result.Outcome = OutcomeFailed
	}
	r.fillOutput(&result)
	return result, nil
}

func (r *Runner) Close() error {
	r.killChild()
	for _, file := range []*os.File{r.ctrlIn, r.ctrlOut, r.script, r.fuzz, r.stdout, r.stderr} {
		if file != nil {
			_ = file.Close()
		}
	}
	if r.tmpDir != "" {
		return os.RemoveAll(r.tmpDir)
	}
	return nil
}

type statusRead struct {
	status int
	err    error
}

func (r *Runner) openChannels() error {
	var err error
	r.script, err = openDataFile(r.tmpDir, "script")
	if err != nil {
		return err
	}
	r.fuzz, err = openDataFile(r.tmpDir, "fuzzout")
	if err != nil {
		return err
	}
	r.stdout, err = openDataFile(r.tmpDir, "stdout")
	if err != nil {
		return err
	}
	r.stderr, err = openDataFile(r.tmpDir, "stderr")
	return err
}

func openDataFile(dir, name string) (*os.File, error) {
	path := filepath.Join(dir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Truncate(MaxDataSize); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func (r *Runner) resetChannels() error {
	for _, file := range []*os.File{r.script, r.fuzz, r.stdout, r.stderr} {
		if err := file.Truncate(MaxDataSize); err != nil {
			return err
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) spawn() error {
	ctrlChildRead, ctrlParentWrite, err := os.Pipe()
	if err != nil {
		return err
	}
	ctrlParentRead, ctrlChildWrite, err := os.Pipe()
	if err != nil {
		_ = ctrlChildRead.Close()
		_ = ctrlParentWrite.Close()
		return err
	}

	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devnull.Close()

	files := make([]uintptr, fdDataWrite+1)
	for i := range files {
		files[i] = devnull.Fd()
	}
	files[0] = devnull.Fd()
	files[1] = r.stdout.Fd()
	files[2] = r.stderr.Fd()
	files[fdCtrlRead] = ctrlChildRead.Fd()
	files[fdCtrlWrite] = ctrlChildWrite.Fd()
	files[fdDataRead] = r.script.Fd()
	files[fdDataWrite] = r.fuzz.Fd()

	args := append([]string{r.options.Target}, r.options.Args...)
	pid, err := syscall.ForkExec(r.options.Target, args, &syscall.ProcAttr{
		Dir:   r.options.WorkDir,
		Env:   mergeEnv(os.Environ(), r.options.Env),
		Files: files,
	})
	_ = ctrlChildRead.Close()
	_ = ctrlChildWrite.Close()
	if err != nil {
		_ = ctrlParentRead.Close()
		_ = ctrlParentWrite.Close()
		return err
	}

	r.ctrlIn = ctrlParentRead
	r.ctrlOut = ctrlParentWrite
	r.pid = pid
	r.execs = 0

	var helo [4]byte
	if _, err := io.ReadFull(r.ctrlIn, helo[:]); err != nil {
		r.killChild()
		return fmt.Errorf("reprl handshake read failed: %w", err)
	}
	if string(helo[:]) != "HELO" {
		r.killChild()
		return fmt.Errorf("reprl handshake got %q", string(helo[:]))
	}
	if _, err := r.ctrlOut.Write(helo[:]); err != nil {
		r.killChild()
		return fmt.Errorf("reprl handshake write failed: %w", err)
	}
	return nil
}

func (r *Runner) fillOutput(result *Result) {
	result.Fuzzout = readCurrentContent(r.fuzz)
	result.Stdout = readCurrentContent(r.stdout)
	result.Stderr = readCurrentContent(r.stderr)
}

func readCurrentContent(file *os.File) string {
	pos, err := file.Seek(0, io.SeekCurrent)
	if err != nil || pos <= 0 {
		return ""
	}
	if pos > MaxDataSize {
		pos = MaxDataSize
	}
	buf := make([]byte, pos)
	n, _ := file.ReadAt(buf, 0)
	return string(buf[:n])
}

func (r *Runner) killChild() {
	if r.pid == 0 {
		return
	}
	_ = syscall.Kill(r.pid, syscall.SIGKILL)
	var status syscall.WaitStatus
	_, _ = syscall.Wait4(r.pid, &status, 0, nil)
	r.pid = 0
	r.execs = 0
	if r.ctrlIn != nil {
		_ = r.ctrlIn.Close()
		r.ctrlIn = nil
	}
	if r.ctrlOut != nil {
		_ = r.ctrlOut.Close()
		r.ctrlOut = nil
	}
}

func (r *Runner) closeControl() {
	if r.ctrlIn != nil {
		_ = r.ctrlIn.Close()
		r.ctrlIn = nil
	}
	if r.ctrlOut != nil {
		_ = r.ctrlOut.Close()
		r.ctrlOut = nil
	}
}

func (r *Runner) collectExit(result *Result) {
	if r.pid == 0 {
		return
	}
	var status syscall.WaitStatus
	_, err := syscall.Wait4(r.pid, &status, 0, nil)
	if err != nil {
		return
	}
	if status.Signaled() {
		result.Signal = status.Signal()
		return
	}
	if status.Exited() {
		result.Status = status.ExitStatus()
	}
}

func mergeEnv(base []string, overlay map[string]string) []string {
	if len(overlay) == 0 {
		return base
	}
	index := map[string]int{}
	for i, entry := range base {
		for j, ch := range entry {
			if ch == '=' {
				index[entry[:j]] = i
				break
			}
		}
	}
	out := append([]string(nil), base...)
	for key, value := range overlay {
		entry := key + "=" + value
		if i, ok := index[key]; ok {
			out[i] = entry
		} else {
			out = append(out, entry)
		}
	}
	return out
}

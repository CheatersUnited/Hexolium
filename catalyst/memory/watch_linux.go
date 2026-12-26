package memory

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const (
	debugRegisters = 848
	addressSlot    = debugRegisters
	statusSlot     = debugRegisters + 6*8
	controlSlot    = debugRegisters + 7*8
	breakpointHit  = 1
	stopTimeout    = 2 * time.Second
	pollInterval   = 200 * time.Microsecond
)

var errStopTimeout = errors.New("the game does not respond")

type stop struct {
	event  int
	signal unix.Signal
}

type tracer struct {
	process *LinuxProcess
	options int
	stops   map[int]stop
}

type linuxWatcher struct {
	tracer   *tracer
	address  uint64
	control  uint64
	armed    map[int]bool
	accesses map[uint64]*Access
	hits     int
}

func (process *LinuxProcess) WriteCode(address uint64, content []byte) (result error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tracer, err := process.halt(0)
	defer func() { result = errors.Join(result, tracer.release()) }()
	if err != nil {
		return fmt.Errorf("suspend process: %w", err)
	}

	return process.Write(address, content)
}

func (process *LinuxProcess) WatchWrites(address uint64, size int, duration time.Duration) (accesses []Access, err error) {
	control, err := breakpointControl(process, address, size)
	if err != nil {
		return nil, err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tracer, err := process.halt(unix.PTRACE_O_TRACECLONE)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("attach debugger: %w", err), tracer.release())
	}

	watcher := &linuxWatcher{tracer: tracer, address: address, control: control, armed: map[int]bool{}, accesses: map[uint64]*Access{}}
	watchError := watcher.run(duration)
	if errors.Is(watchError, errProcessHasExited) {
		return nil, watchError
	}

	err = errors.Join(watchError, watcher.detach())
	return describeAccesses(process, watcher.accesses), err
}

func (process *LinuxProcess) halt(options int) (*tracer, error) {
	tracer := &tracer{process: process, options: options, stops: map[int]stop{}}
	for {
		threads, err := process.threads()
		if err != nil {
			return tracer, err
		}

		found := false
		for _, thread := range threads {
			if _, known := tracer.stops[thread]; known {
				continue
			}

			attached, err := tracer.attach(thread)
			if err != nil {
				return tracer, err
			}

			found = found || attached
		}

		if !found {
			return tracer, nil
		}
	}
}

func (tracer *tracer) attach(thread int) (bool, error) {
	err := trace(unix.PTRACE_SEIZE, thread, 0, uintptr(tracer.options))
	if errors.Is(err, unix.ESRCH) {
		return false, nil
	}

	if err != nil && !tracer.owns(thread) {
		return false, err
	}

	return tracer.interrupt(thread)
}

func (tracer *tracer) owns(thread int) bool {
	content, err := os.ReadFile(tracer.process.file("task/" + strconv.Itoa(thread) + "/status"))
	return err == nil && strings.Contains(string(content), fmt.Sprintf("\nTracerPid:\t%d\n", unix.Gettid()))
}

func (tracer *tracer) interrupt(thread int) (bool, error) {
	if err := unix.PtraceInterrupt(thread); err != nil {
		return false, ignoreExited(err)
	}

	return tracer.await(thread)
}

func (tracer *tracer) await(thread int) (bool, error) {
	for deadline := time.Now().Add(stopTimeout); time.Now().Before(deadline); time.Sleep(pollInterval) {
		current, state, err := poll(thread)
		if err != nil || state == threadGone {
			delete(tracer.stops, thread)
			return false, err
		}

		if state == threadStopped {
			tracer.stops[thread] = current
			return true, nil
		}
	}

	return false, errStopTimeout
}

func (tracer *tracer) release() error {
	var problems []error
	for thread, current := range tracer.stops {
		problems = append(problems, ignoreExited(trace(unix.PTRACE_DETACH, thread, 0, uintptr(current.pending()))))
	}

	return errors.Join(problems...)
}

func (current stop) pending() unix.Signal {
	if current.event != 0 {
		return 0
	}

	return current.signal
}

func (current stop) isSuspension() bool {
	return current.event == unix.PTRACE_EVENT_STOP && current.signal != unix.SIGTRAP
}

type threadState int

const (
	threadRunning threadState = iota
	threadStopped
	threadGone
)

func poll(thread int) (stop, threadState, error) {
	var status unix.WaitStatus
	found, err := unix.Wait4(thread, &status, unix.WALL|unix.WNOHANG, nil)
	switch {
	case errors.Is(err, unix.ECHILD):
		return stop{}, threadGone, nil
	case errors.Is(err, unix.EINTR), err == nil && found == 0:
		return stop{}, threadRunning, nil
	case err != nil:
		return stop{}, threadGone, err
	case !status.Stopped():
		return stop{}, threadGone, nil
	default:
		return stop{event: int(status) >> 16, signal: status.StopSignal()}, threadStopped, nil
	}
}

func (watcher *linuxWatcher) run(duration time.Duration) error {
	for thread, current := range watcher.tracer.stops {
		if err := watcher.handle(thread, current); err != nil {
			return err
		}
	}

	for deadline := time.Now().Add(duration); watcher.hits < maximumHits && time.Now().Before(deadline); {
		handled, err := watcher.step()
		if err != nil {
			return err
		}

		if !handled {
			time.Sleep(pollInterval)
		}
	}

	return nil
}

func (watcher *linuxWatcher) step() (bool, error) {
	handled := false
	for thread := range watcher.armed {
		current, state, err := poll(thread)
		if err != nil {
			return handled, err
		}

		if state == threadRunning {
			continue
		}

		handled = true
		if state == threadGone {
			delete(watcher.armed, thread)
			delete(watcher.tracer.stops, thread)
			continue
		}

		if err := watcher.handle(thread, current); err != nil {
			return handled, err
		}
	}

	if len(watcher.armed) == 0 {
		return handled, errProcessHasExited
	}

	return handled, nil
}

func (watcher *linuxWatcher) handle(thread int, current stop) error {
	if !watcher.armed[thread] {
		if err := setBreakpoint(thread, watcher.address, watcher.control); err != nil {
			return ignoreExited(err)
		}

		watcher.armed[thread] = true
	}

	signal, err := watcher.settle(thread, current)
	if err != nil {
		return ignoreExited(err)
	}

	if current.isSuspension() {
		return ignoreExited(trace(unix.PTRACE_LISTEN, thread, 0, 0))
	}

	return ignoreExited(trace(unix.PTRACE_CONT, thread, 0, uintptr(signal)))
}

func (watcher *linuxWatcher) settle(thread int, current stop) (unix.Signal, error) {
	if current.event == unix.PTRACE_EVENT_CLONE {
		child, err := unix.PtraceGetEventMsg(thread)
		if _, known := watcher.armed[int(child)]; err == nil && !known {
			watcher.armed[int(child)] = false
		}

		return 0, err
	}

	if current.event != 0 || current.signal != unix.SIGTRAP {
		return current.pending(), nil
	}

	hit, err := wasHit(thread)
	if err != nil || !hit {
		return current.signal, err
	}

	return 0, watcher.record(thread)
}

func (watcher *linuxWatcher) record(thread int) error {
	var registers unix.PtraceRegsAmd64
	if err := unix.PtraceGetRegsAmd64(thread, &registers); err != nil {
		return err
	}

	access, ok := watcher.accesses[registers.Rip]
	if !ok {
		access = &Access{NextInstruction: registers.Rip, Registers: nameRegisters(registers, watcher.tracer.process.pointerSize)}
		watcher.accesses[registers.Rip] = access
	}

	access.Count++
	watcher.hits++
	return writeSlot(thread, statusSlot, 0)
}

func (watcher *linuxWatcher) detach() error {
	var problems []error
	for len(watcher.armed) > 0 {
		for thread := range watcher.armed {
			problems = append(problems, ignoreExited(watcher.detachThread(thread)))
			delete(watcher.armed, thread)
		}
	}

	return errors.Join(problems...)
}

func (watcher *linuxWatcher) detachThread(thread int) error {
	stopped, err := watcher.tracer.interrupt(thread)
	if err != nil || !stopped {
		return err
	}

	current := watcher.tracer.stops[thread]
	signal, err := watcher.settle(thread, current)
	if err != nil {
		return err
	}

	if err := setBreakpoint(thread, 0, 0); err != nil {
		return err
	}

	hit, err := wasHit(thread)
	if err != nil {
		return err
	}

	if hit {
		if err := writeSlot(thread, statusSlot, 0); err != nil {
			return err
		}

		if err := trace(unix.PTRACE_CONT, thread, 0, uintptr(signal)); err != nil {
			return err
		}

		if stopped, err := watcher.tracer.await(thread); err != nil || !stopped {
			return err
		}

		if current = watcher.tracer.stops[thread]; current.signal == unix.SIGTRAP {
			signal = 0
		} else {
			signal = current.pending()
		}
	}

	return trace(unix.PTRACE_DETACH, thread, 0, uintptr(signal))
}

func (process *LinuxProcess) threads() ([]int, error) {
	entries, err := os.ReadDir(process.file("task"))
	if err != nil {
		return nil, err
	}

	threads := make([]int, 0, len(entries))
	for _, entry := range entries {
		if thread, err := strconv.Atoi(entry.Name()); err == nil {
			threads = append(threads, thread)
		}
	}

	return threads, nil
}

func setBreakpoint(thread int, address, control uint64) error {
	if err := writeSlot(thread, controlSlot, 0); err != nil {
		return err
	}

	if err := writeSlot(thread, addressSlot, address); err != nil || control == 0 {
		return err
	}

	return writeSlot(thread, controlSlot, control)
}

func wasHit(thread int) (bool, error) {
	content := make([]byte, 8)
	_, err := unix.PtracePeekUser(thread, statusSlot, content)
	return binary.LittleEndian.Uint64(content)&breakpointHit != 0, err
}

func writeSlot(thread int, slot uintptr, value uint64) error {
	return trace(unix.PTRACE_POKEUSR, thread, slot, uintptr(value))
}

func trace(request, thread int, address, data uintptr) error {
	if _, _, code := unix.Syscall6(unix.SYS_PTRACE, uintptr(request), uintptr(thread), address, data, 0, 0); code != 0 {
		return code
	}

	return nil
}

func ignoreExited(err error) error {
	if errors.Is(err, unix.ESRCH) {
		return nil
	}

	return err
}

func nameRegisters(registers unix.PtraceRegsAmd64, pointerSize int) map[string]uint64 {
	if pointerSize == 4 {
		return map[string]uint64{
			"eax": registers.Rax, "ebx": registers.Rbx, "ecx": registers.Rcx, "edx": registers.Rdx,
			"esi": registers.Rsi, "edi": registers.Rdi, "ebp": registers.Rbp, "esp": registers.Rsp,
		}
	}

	return map[string]uint64{
		"rax": registers.Rax, "rbx": registers.Rbx, "rcx": registers.Rcx, "rdx": registers.Rdx,
		"rsi": registers.Rsi, "rdi": registers.Rdi, "rbp": registers.Rbp, "rsp": registers.Rsp,
		"r8": registers.R8, "r9": registers.R9, "r10": registers.R10, "r11": registers.R11,
		"r12": registers.R12, "r13": registers.R13, "r14": registers.R14, "r15": registers.R15,
	}
}

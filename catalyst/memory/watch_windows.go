package memory

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	exceptionEvent        = 1
	createThreadEvent     = 2
	createProcessEvent    = 3
	exitThreadEvent       = 4
	exitProcessEvent      = 5
	loadLibraryEvent      = 6
	breakpointException   = 0x80000003
	singleStepException   = 0x80000004
	emulatedBreakpoint    = 0x4000001F
	emulatedSingleStep    = 0x4000001E
	continueHandled       = 0x00010002
	continueUnhandled     = 0x80010001
	eventTimeout          = 50
	contextAlignment      = 16
	codeWindow            = 48
	writeAccess           = 1
	maximumHits           = 1000
	drainTimeout          = 2 * time.Second
	breakpointEnabled     = 1
	accessShift           = 16
	lengthShift           = 18
	invalidSuspendedCount = 0xFFFFFFFF
)

var (
	attachDebugger      = kernelLibrary.NewProc("DebugActiveProcess")
	detachDebugger      = kernelLibrary.NewProc("DebugActiveProcessStop")
	setKillOnExit       = kernelLibrary.NewProc("DebugSetProcessKillOnExit")
	waitForEvent        = kernelLibrary.NewProc("WaitForDebugEvent")
	continueEvent       = kernelLibrary.NewProc("ContinueDebugEvent")
	suspendThread       = kernelLibrary.NewProc("SuspendThread")
	resumeThread        = kernelLibrary.NewProc("ResumeThread")
	getContext          = kernelLibrary.NewProc("GetThreadContext")
	setContext          = kernelLibrary.NewProc("SetThreadContext")
	getEmulatedContext  = kernelLibrary.NewProc("Wow64GetThreadContext")
	setEmulatedContext  = kernelLibrary.NewProc("Wow64SetThreadContext")
	breakpointLengths   = map[int]uint64{1: 0, 2: 1, 4: 3, 8: 2}
	errProcessHasExited = errors.New("process has exited")
)

type debugEvent struct {
	code     uint32
	process  uint32
	thread   uint32
	reserved uint32
	content  [20]uint64
}

type registerLayout struct {
	size        int
	wordSize    int
	flagsOffset int
	flags       uint32
	address     int
	status      int
	control     int
	instruction int
	registers   map[string]int
	get         *windows.LazyProc
	set         *windows.LazyProc
}

var emulatedLayout = registerLayout{
	size: 716, wordSize: 4, flagsOffset: 0, flags: 0x10013, address: 4, status: 20, control: 24, instruction: 184,
	registers: map[string]int{
		"edi": 156, "esi": 160, "ebx": 164, "edx": 168, "ecx": 172, "eax": 176, "ebp": 180, "esp": 196,
	},
	get: getEmulatedContext, set: setEmulatedContext,
}

var nativeLayout = registerLayout{
	size: 1232, wordSize: 8, flagsOffset: 48, flags: 0x100013, address: 72, status: 104, control: 112, instruction: 248,
	registers: map[string]int{
		"rax": 120, "rcx": 128, "rdx": 136, "rbx": 144, "rsp": 152, "rbp": 160, "rsi": 168, "rdi": 176,
		"r8": 184, "r9": 192, "r10": 200, "r11": 208, "r12": 216, "r13": 224, "r14": 232, "r15": 240,
	},
	get: getContext, set: setContext,
}

type watcher struct {
	process  *WindowsProcess
	layout   registerLayout
	address  uint64
	control  uint64
	threads  map[uint32]windows.Handle
	accesses map[uint64]*Access
	hits     int
}

func (process *WindowsProcess) WatchWrites(address uint64, size int, duration time.Duration) (accesses []Access, err error) {
	length, ok := breakpointLengths[size]
	if !ok || size > process.pointerSize || address%uint64(size) != 0 {
		return nil, fmt.Errorf("cannot watch %d bytes at %#x", size, address)
	}

	watcher := &watcher{
		process:  process,
		layout:   nativeLayout,
		address:  address,
		control:  breakpointEnabled | writeAccess<<accessShift | length<<lengthShift,
		threads:  map[uint32]windows.Handle{},
		accesses: map[uint64]*Access{},
	}

	if process.pointerSize == 4 {
		watcher.layout = emulatedLayout
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if result, _, callError := attachDebugger.Call(uintptr(process.ID)); result == 0 {
		return nil, fmt.Errorf("attach debugger: %w", callError)
	}

	setKillOnExit.Call(0)
	watchError := watcher.run(duration)
	if errors.Is(watchError, errProcessHasExited) {
		return nil, watchError
	}

	err = errors.Join(watchError, watcher.detach())
	return watcher.results(), err
}

func (watcher *watcher) run(duration time.Duration) error {
	deadline := time.Now().Add(duration)
	for watcher.hits < maximumHits && time.Now().Before(deadline) {
		if _, err := watcher.step(eventTimeout, true); err != nil {
			return err
		}
	}

	return nil
}

func (watcher *watcher) step(timeout uint32, arm bool) (bool, error) {
	var event debugEvent
	if result, _, _ := waitForEvent.Call(uintptr(unsafe.Pointer(&event)), uintptr(timeout)); result == 0 {
		return false, nil
	}

	status, handleError := watcher.handle(&event, arm)
	if result, _, err := continueEvent.Call(uintptr(event.process), uintptr(event.thread), uintptr(status)); result == 0 {
		handleError = errors.Join(handleError, fmt.Errorf("continue process: %w", err))
	}

	return true, handleError
}

func (watcher *watcher) handle(event *debugEvent, arm bool) (uint32, error) {
	switch event.code {
	case createProcessEvent:
		closeHandle(windows.Handle(event.content[0]))
		return continueHandled, watcher.addThread(event.thread, windows.Handle(event.content[2]), arm)
	case createThreadEvent:
		return continueHandled, watcher.addThread(event.thread, windows.Handle(event.content[0]), arm)
	case exitThreadEvent:
		delete(watcher.threads, event.thread)
	case exitProcessEvent:
		return continueHandled, errProcessHasExited
	case loadLibraryEvent:
		closeHandle(windows.Handle(event.content[0]))
	case exceptionEvent:
		switch uint32(event.content[0]) {
		case breakpointException, emulatedBreakpoint:
			return continueHandled, nil
		case singleStepException, emulatedSingleStep:
			return continueHandled, watcher.record(event.thread, arm)
		default:
			return continueUnhandled, nil
		}
	}

	return continueHandled, nil
}

func (watcher *watcher) addThread(id uint32, handle windows.Handle, arm bool) error {
	watcher.threads[id] = handle
	if !arm {
		return nil
	}

	return watcher.setBreakpoint(handle, watcher.address, watcher.control)
}

func (watcher *watcher) setBreakpoint(thread windows.Handle, address, control uint64) error {
	context, err := watcher.readContext(thread)
	if err != nil {
		return err
	}

	watcher.layout.write(context, watcher.layout.address, address)
	watcher.layout.write(context, watcher.layout.status, 0)
	watcher.layout.write(context, watcher.layout.control, control)
	return watcher.writeContext(thread, context)
}

func (watcher *watcher) record(id uint32, arm bool) error {
	thread, ok := watcher.threads[id]
	if !ok {
		return nil
	}

	context, err := watcher.readContext(thread)
	if err != nil {
		return err
	}

	instruction := watcher.layout.read(context, watcher.layout.instruction)
	access, ok := watcher.accesses[instruction]
	if !ok {
		access = &Access{NextInstruction: instruction, Registers: map[string]uint64{}}
		for name, offset := range watcher.layout.registers {
			access.Registers[name] = watcher.layout.read(context, offset)
		}

		watcher.accesses[instruction] = access
	}

	access.Count++
	watcher.hits++
	if !arm {
		return nil
	}

	return watcher.setBreakpoint(thread, watcher.address, watcher.control)
}

func (watcher *watcher) detach() error {
	var problems []error
	for _, thread := range watcher.threads {
		if previous, _, _ := suspendThread.Call(uintptr(thread)); uint32(previous) == invalidSuspendedCount {
			continue
		}

		if err := watcher.setBreakpoint(thread, 0, 0); err != nil {
			problems = append(problems, err)
		}

		resumeThread.Call(uintptr(thread))
	}

	deadline := time.Now().Add(drainTimeout)
	for time.Now().Before(deadline) {
		handled, err := watcher.step(0, false)
		if errors.Is(err, errProcessHasExited) {
			return err
		}

		if err != nil {
			problems = append(problems, err)
		}

		if !handled {
			break
		}
	}

	if result, _, err := detachDebugger.Call(uintptr(watcher.process.ID)); result == 0 {
		problems = append(problems, fmt.Errorf("detach debugger: %w", err))
	}

	return errors.Join(problems...)
}

func (watcher *watcher) results() []Access {
	modules, _ := watcher.process.Modules()
	accesses := make([]Access, 0, len(watcher.accesses))
	for _, access := range watcher.accesses {
		for _, module := range modules {
			if access.NextInstruction >= module.Base && access.NextInstruction < module.Base+module.Size {
				access.Module = module.Name
				access.ModuleOffset = access.NextInstruction - module.Base
			}
		}

		code := make([]byte, 2*codeWindow)
		if err := watcher.process.Read(access.NextInstruction-codeWindow, code); err == nil {
			access.Before = code[:codeWindow]
			access.After = code[codeWindow:]
		}

		accesses = append(accesses, *access)
	}

	slices.SortFunc(accesses, func(left, right Access) int { return cmp.Compare(right.Count, left.Count) })
	return accesses
}

func (watcher *watcher) readContext(thread windows.Handle) ([]byte, error) {
	buffer := make([]byte, watcher.layout.size+contextAlignment)
	start := (contextAlignment - int(uintptr(unsafe.Pointer(&buffer[0]))%contextAlignment)) % contextAlignment
	context := buffer[start : start+watcher.layout.size]
	binary.LittleEndian.PutUint32(context[watcher.layout.flagsOffset:], watcher.layout.flags)
	if result, _, err := watcher.layout.get.Call(uintptr(thread), uintptr(unsafe.Pointer(&context[0]))); result == 0 {
		return nil, fmt.Errorf("read thread registers: %w", err)
	}

	return context, nil
}

func (watcher *watcher) writeContext(thread windows.Handle, context []byte) error {
	debugFlags := watcher.layout.flags &^ 0xF
	binary.LittleEndian.PutUint32(context[watcher.layout.flagsOffset:], debugFlags)
	if result, _, err := watcher.layout.set.Call(uintptr(thread), uintptr(unsafe.Pointer(&context[0]))); result == 0 {
		return fmt.Errorf("write thread registers: %w", err)
	}

	return nil
}

func (layout registerLayout) read(context []byte, offset int) uint64 {
	if layout.wordSize == 4 {
		return uint64(binary.LittleEndian.Uint32(context[offset:]))
	}

	return binary.LittleEndian.Uint64(context[offset:])
}

func (layout registerLayout) write(context []byte, offset int, value uint64) {
	if layout.wordSize == 4 {
		binary.LittleEndian.PutUint32(context[offset:], uint32(value))
		return
	}

	binary.LittleEndian.PutUint64(context[offset:], value)
}

func closeHandle(handle windows.Handle) {
	if handle != 0 {
		windows.CloseHandle(handle)
	}
}

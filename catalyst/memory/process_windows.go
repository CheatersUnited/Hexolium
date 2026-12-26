package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	processAccess = windows.PROCESS_VM_READ | windows.PROCESS_VM_WRITE | windows.PROCESS_VM_OPERATION |
		windows.PROCESS_QUERY_INFORMATION | windows.PROCESS_SUSPEND_RESUME | windows.SYNCHRONIZE
	unreadable             = windows.PAGE_NOACCESS | windows.PAGE_GUARD
	uncached               = windows.PAGE_NOCACHE | windows.PAGE_WRITECOMBINE
	writable               = windows.PAGE_READWRITE | windows.PAGE_WRITECOPY | windows.PAGE_EXECUTE_READWRITE | windows.PAGE_EXECUTE_WRITECOPY
	mappedMemory           = 0x40000
	lowestAddress          = 0x10000
	highestEmulatedAddress = 0xFFFF0000
	highestNativeAddress   = 0x7FFFFFFF0000
)

var (
	nativeLibrary    = windows.NewLazySystemDLL("ntdll.dll")
	suspendProcess   = nativeLibrary.NewProc("NtSuspendProcess")
	resumeProcess    = nativeLibrary.NewProc("NtResumeProcess")
	kernelLibrary    = windows.NewLazySystemDLL("kernel32.dll")
	flushInstruction = kernelLibrary.NewProc("FlushInstructionCache")
)

type WindowsProcess struct {
	ID          uint32
	path        string
	handle      windows.Handle
	pointerSize int
	hashes      map[uint64]string
}

func Open(executable string) (*WindowsProcess, error) {
	identifier, err := findProcess(executable)
	if err != nil {
		return nil, err
	}

	handle, err := windows.OpenProcess(processAccess, false, identifier)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", executable, err)
	}

	process := &WindowsProcess{ID: identifier, handle: handle, pointerSize: 8, hashes: map[uint64]string{}}
	var emulated bool
	if err := windows.IsWow64Process(handle, &emulated); err != nil {
		process.Close()
		return nil, fmt.Errorf("detect architecture of %s: %w", executable, err)
	}

	if emulated {
		process.pointerSize = 4
	}

	if process.path, err = imagePath(handle); err != nil {
		process.Close()
		return nil, fmt.Errorf("locate %s: %w", executable, err)
	}

	return process, nil
}

func (process *WindowsProcess) Close() error {
	return windows.CloseHandle(process.handle)
}

func (process *WindowsProcess) Wait() error {
	_, err := windows.WaitForSingleObject(process.handle, windows.INFINITE)
	return err
}

func (process *WindowsProcess) Hash() (string, error) {
	return hashFile(process.path)
}

func (process *WindowsProcess) ModuleHash(module Module) (string, error) {
	if known, ok := process.hashes[module.Base]; ok {
		return known, nil
	}

	name := make([]uint16, windows.MAX_LONG_PATH)
	if err := windows.GetModuleFileNameEx(process.handle, windows.Handle(module.Base), &name[0], uint32(len(name))); err != nil {
		return "", fmt.Errorf("locate module %s: %w", module.Name, err)
	}

	hash, err := hashFile(windows.UTF16ToString(name))
	if err == nil {
		process.hashes[module.Base] = hash
	}

	return hash, err
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}

	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (process *WindowsProcess) Started() (time.Time, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process.handle, &created, &exited, &kernel, &user); err != nil {
		return time.Time{}, err
	}

	return time.Unix(0, created.Nanoseconds()).UTC(), nil
}

func (process *WindowsProcess) ImagePath() string {
	return process.path
}

func (process *WindowsProcess) PointerSize() int {
	return process.pointerSize
}

func (process *WindowsProcess) Modules() ([]Module, error) {
	handles, err := process.moduleHandles()
	if err != nil {
		return nil, fmt.Errorf("list modules: %w", err)
	}

	modules := make([]Module, 0, len(handles))
	for _, handle := range handles {
		var information windows.ModuleInfo
		if err := windows.GetModuleInformation(process.handle, handle, &information, uint32(unsafe.Sizeof(information))); err != nil {
			return nil, fmt.Errorf("inspect module at %#x: %w", handle, err)
		}

		name := make([]uint16, windows.MAX_PATH)
		if err := windows.GetModuleBaseName(process.handle, handle, &name[0], uint32(len(name))); err != nil {
			return nil, fmt.Errorf("name module at %#x: %w", handle, err)
		}

		modules = append(modules, Module{
			Name: windows.UTF16ToString(name),
			Base: uint64(information.BaseOfDll),
			Size: uint64(information.SizeOfImage),
		})
	}

	return modules, nil
}

func (process *WindowsProcess) ReadableRegions(module Module) ([]Region, error) {
	return process.regions(module.Base, module.Base+module.Size, func(information windows.MemoryBasicInformation) bool {
		return information.Protect&unreadable == 0
	})
}

func (process *WindowsProcess) WritableRegions() ([]Region, error) {
	end := uint64(highestNativeAddress)
	if process.pointerSize == 4 {
		end = highestEmulatedAddress
	}

	return process.regions(lowestAddress, end, func(information windows.MemoryBasicInformation) bool {
		return information.Type != mappedMemory && information.Protect&writable != 0 && information.Protect&(unreadable|uncached) == 0
	})
}

func (process *WindowsProcess) regions(start, end uint64, accept func(windows.MemoryBasicInformation) bool) ([]Region, error) {
	var regions []Region
	for address := start; address < end; {
		var information windows.MemoryBasicInformation
		if err := windows.VirtualQueryEx(process.handle, uintptr(address), &information, unsafe.Sizeof(information)); err != nil {
			if errors.Is(err, windows.ERROR_INVALID_PARAMETER) && len(regions) > 0 {
				break
			}

			return nil, fmt.Errorf("query memory at %#x: %w", address, err)
		}

		next := min(uint64(information.BaseAddress)+uint64(information.RegionSize), end)
		if next <= address {
			return nil, fmt.Errorf("query memory at %#x: region is empty", address)
		}

		if information.State == windows.MEM_COMMIT && accept(information) {
			last := len(regions) - 1
			if last >= 0 && regions[last].Base+regions[last].Size == address {
				regions[last].Size += next - address
			} else {
				regions = append(regions, Region{Base: address, Size: next - address})
			}
		}

		address = next
	}

	return regions, nil
}

func (process *WindowsProcess) Read(address uint64, content []byte) error {
	if len(content) == 0 {
		return nil
	}

	var count uintptr
	if err := windows.ReadProcessMemory(process.handle, uintptr(address), &content[0], uintptr(len(content)), &count); err != nil {
		return fmt.Errorf("read memory at %#x: %w", address, err)
	}

	if count != uintptr(len(content)) {
		return fmt.Errorf("read memory at %#x: incomplete", address)
	}

	return nil
}

func (process *WindowsProcess) Write(address uint64, content []byte) error {
	if len(content) == 0 {
		return nil
	}

	var count uintptr
	if err := windows.WriteProcessMemory(process.handle, uintptr(address), &content[0], uintptr(len(content)), &count); err != nil {
		return fmt.Errorf("write memory at %#x: %w", address, err)
	}

	if count != uintptr(len(content)) {
		return fmt.Errorf("write memory at %#x: incomplete", address)
	}

	return nil
}

func (process *WindowsProcess) WriteCode(address uint64, content []byte) (result error) {
	if status, _, _ := suspendProcess.Call(uintptr(process.handle)); status != 0 {
		return fmt.Errorf("suspend process: %w", windows.NTStatus(status))
	}

	defer func() {
		if status, _, _ := resumeProcess.Call(uintptr(process.handle)); status != 0 {
			result = errors.Join(result, fmt.Errorf("resume process: %w", windows.NTStatus(status)))
		}
	}()

	size := uintptr(len(content))
	var protection uint32
	if err := windows.VirtualProtectEx(process.handle, uintptr(address), size, windows.PAGE_EXECUTE_READWRITE, &protection); err != nil {
		return fmt.Errorf("unlock memory at %#x: %w", address, err)
	}

	writeError := process.Write(address, content)
	flushInstruction.Call(uintptr(process.handle), uintptr(address), size)
	if err := windows.VirtualProtectEx(process.handle, uintptr(address), size, protection, &protection); err != nil {
		return errors.Join(writeError, fmt.Errorf("lock memory at %#x: %w", address, err))
	}

	return writeError
}

func (process *WindowsProcess) moduleHandles() ([]windows.Handle, error) {
	filter := uint32(windows.LIST_MODULES_64BIT)
	if process.pointerSize == 4 {
		filter = windows.LIST_MODULES_32BIT
	}

	handles := make([]windows.Handle, 256)
	handleSize := uint32(unsafe.Sizeof(handles[0]))
	for {
		var needed uint32
		size := uint32(len(handles)) * handleSize
		if err := windows.EnumProcessModulesEx(process.handle, &handles[0], size, &needed, filter); err != nil {
			return nil, err
		}

		if needed <= size {
			return handles[:needed/handleSize], nil
		}

		handles = make([]windows.Handle, needed/handleSize*2)
	}
}

func findProcess(executable string) (uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, fmt.Errorf("list processes: %w", err)
	}

	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var identifiers []uint32
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(filepath.Base(windows.UTF16ToString(entry.ExeFile[:])), executable) {
			identifiers = append(identifiers, entry.ProcessID)
		}
	}

	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return 0, fmt.Errorf("list processes: %w", err)
	}

	switch len(identifiers) {
	case 0:
		return 0, fmt.Errorf("%s is not running", executable)
	case 1:
		return identifiers[0], nil
	default:
		return 0, fmt.Errorf("%s is running %d times", executable, len(identifiers))
	}
}

func ProgramPaths() ([]string, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}

	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var paths []string
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if path, err := programPath(entry.ProcessID); err == nil {
			paths = append(paths, path)
		}
	}

	return paths, nil
}

func programPath(identifier uint32) (string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, identifier)
	if err != nil {
		return "", err
	}

	defer windows.CloseHandle(handle)
	return imagePath(handle)
}

func imagePath(handle windows.Handle) (string, error) {
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", err
	}

	return windows.UTF16ToString(buffer[:size]), nil
}

func IsRunning(executable string) bool {
	_, err := findProcess(executable)
	return err == nil
}

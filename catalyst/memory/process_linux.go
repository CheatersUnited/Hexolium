package memory

import (
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	pageSize       = 0x1000
	clockTick      = 10 * time.Millisecond
	startTimeField = 19
	deletedSuffix  = " (deleted)"
)

type LinuxProcess struct {
	ID          int
	path        string
	memory      *os.File
	handle      int
	pointerSize int
	files       map[uint64]string
	hashes      map[uint64]string
}

type mapping struct {
	start       uint64
	end         uint64
	offset      uint64
	permissions string
	path        string
}

func Open(executable string) (*LinuxProcess, error) {
	identifier, path, err := findProcess(executable)
	if err != nil {
		return nil, err
	}

	handle, err := unix.PidfdOpen(identifier, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", executable, err)
	}

	process := &LinuxProcess{ID: identifier, path: path, handle: handle, files: map[uint64]string{}, hashes: map[uint64]string{}}
	if process.memory, err = os.OpenFile(process.file("mem"), os.O_RDWR, 0); err != nil {
		process.Close()
		if errors.Is(err, fs.ErrPermission) {
			return nil, fmt.Errorf("Linux refuses access to the memory of %s", executable)
		}

		return nil, fmt.Errorf("open %s: %w", executable, err)
	}

	if process.pointerSize, err = pointerSize(process.file("exe")); err != nil {
		process.Close()
		return nil, fmt.Errorf("detect architecture of %s: %w", executable, err)
	}

	return process, nil
}

func (process *LinuxProcess) Close() error {
	var memoryError error
	if process.memory != nil {
		memoryError = process.memory.Close()
	}

	return errors.Join(memoryError, unix.Close(process.handle))
}

func (process *LinuxProcess) Wait() error {
	descriptors := []unix.PollFd{{Fd: int32(process.handle), Events: unix.POLLIN}}
	for {
		if _, err := unix.Poll(descriptors, -1); !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

func (process *LinuxProcess) Hash() (string, error) {
	return hashFile(process.file("exe"))
}

func (process *LinuxProcess) ModuleHash(module Module) (string, error) {
	if known, ok := process.hashes[module.Base]; ok {
		return known, nil
	}

	path, ok := process.files[module.Base]
	if !ok {
		return "", fmt.Errorf("locate module %s: it is not loaded", module.Name)
	}

	hash, err := hashFile(process.file("root") + path)
	if err == nil {
		process.hashes[module.Base] = hash
	}

	return hash, err
}

func (process *LinuxProcess) Started() (time.Time, error) {
	content, err := os.ReadFile(process.file("stat"))
	if err != nil {
		return time.Time{}, err
	}

	fields := strings.Fields(string(content[strings.LastIndexByte(string(content), ')')+1:]))
	if len(fields) <= startTimeField {
		return time.Time{}, errors.New("process status is incomplete")
	}

	ticks, err := strconv.ParseInt(fields[startTimeField], 10, 64)
	return time.Unix(0, ticks*int64(clockTick)).UTC(), err
}

func (process *LinuxProcess) ImagePath() string {
	return process.path
}

func (process *LinuxProcess) PointerSize() int {
	return process.pointerSize
}

func (process *LinuxProcess) Modules() ([]Module, error) {
	mappings, err := process.mappings()
	if err != nil {
		return nil, fmt.Errorf("list modules: %w", err)
	}

	var modules []Module
	known := map[string]bool{}
	for _, mapping := range mappings {
		if mapping.offset != 0 || !strings.HasPrefix(mapping.path, "/") || known[mapping.path] {
			continue
		}

		size, ok := process.imageSize(mapping.start)
		if !ok {
			continue
		}

		known[mapping.path] = true
		process.files[mapping.start] = mapping.path
		module := Module{Name: filepath.Base(mapping.path), Base: mapping.start, Size: size}
		if mapping.path == process.path {
			modules = append([]Module{module}, modules...)
		} else {
			modules = append(modules, module)
		}
	}

	if !known[process.path] {
		return nil, fmt.Errorf("%s is not loaded", process.path)
	}

	return modules, nil
}

func (process *LinuxProcess) imageSize(base uint64) (uint64, bool) {
	identification := make([]byte, elf.EI_NIDENT)
	if process.Read(base, identification) != nil || string(identification[:len(elf.ELFMAG)]) != elf.ELFMAG {
		return 0, false
	}

	lowest, highest := uint64(math.MaxUint64), uint64(0)
	extend := func(kind, address, size uint64) {
		if elf.ProgType(kind) == elf.PT_LOAD {
			lowest = min(lowest, address&^(pageSize-1))
			highest = max(highest, address+size)
		}
	}

	if elf.Class(identification[elf.EI_CLASS]) == elf.ELFCLASS32 {
		var header elf.Header32
		if process.readStructure(base, &header) != nil {
			return 0, false
		}

		segments := make([]elf.Prog32, header.Phnum)
		if process.readStructure(base+uint64(header.Phoff), segments) != nil {
			return 0, false
		}

		for _, segment := range segments {
			extend(uint64(segment.Type), uint64(segment.Vaddr), uint64(segment.Memsz))
		}
	} else {
		var header elf.Header64
		if process.readStructure(base, &header) != nil {
			return 0, false
		}

		segments := make([]elf.Prog64, header.Phnum)
		if process.readStructure(base+header.Phoff, segments) != nil {
			return 0, false
		}

		for _, segment := range segments {
			extend(uint64(segment.Type), segment.Vaddr, segment.Memsz)
		}
	}

	if highest <= lowest {
		return 0, false
	}

	return (highest - lowest + pageSize - 1) &^ (pageSize - 1), true
}

func (process *LinuxProcess) readStructure(address uint64, target any) error {
	content := make([]byte, binary.Size(target))
	if err := process.Read(address, content); err != nil {
		return err
	}

	_, err := binary.Decode(content, binary.LittleEndian, target)
	return err
}

func (process *LinuxProcess) ReadableRegions(module Module) ([]Region, error) {
	return process.regions(module.Base, module.Base+module.Size, func(mapping mapping) bool {
		return mapping.permissions[0] == 'r'
	})
}

func (process *LinuxProcess) WritableRegions() ([]Region, error) {
	return process.regions(0, math.MaxInt64, func(mapping mapping) bool {
		return strings.HasPrefix(mapping.permissions, "rw") && mapping.permissions[3] == 'p' && !strings.HasPrefix(mapping.path, "/dev/")
	})
}

func (process *LinuxProcess) regions(start, end uint64, accept func(mapping) bool) ([]Region, error) {
	mappings, err := process.mappings()
	if err != nil {
		return nil, fmt.Errorf("list memory: %w", err)
	}

	var regions []Region
	for _, mapping := range mappings {
		first, next := max(mapping.start, start), min(mapping.end, end)
		if first >= next || !accept(mapping) {
			continue
		}

		last := len(regions) - 1
		if last >= 0 && regions[last].Base+regions[last].Size == first {
			regions[last].Size += next - first
		} else {
			regions = append(regions, Region{Base: first, Size: next - first})
		}
	}

	return regions, nil
}

func (process *LinuxProcess) mappings() ([]mapping, error) {
	content, err := os.ReadFile(process.file("maps"))
	if err != nil {
		return nil, err
	}

	return parseMappings(string(content))
}

func parseMappings(content string) ([]mapping, error) {
	var mappings []mapping
	for line := range strings.Lines(content) {
		fields := strings.SplitN(strings.TrimSuffix(line, "\n"), " ", 6)
		if len(fields) < 5 || len(fields[1]) != 4 {
			return nil, fmt.Errorf("unexpected memory mapping %q", line)
		}

		first, last, _ := strings.Cut(fields[0], "-")
		start, startError := strconv.ParseUint(first, 16, 64)
		end, endError := strconv.ParseUint(last, 16, 64)
		offset, offsetError := strconv.ParseUint(fields[2], 16, 64)
		if err := errors.Join(startError, endError, offsetError); err != nil {
			return nil, err
		}

		found := mapping{start: start, end: end, offset: offset, permissions: fields[1]}
		if len(fields) == 6 {
			found.path = strings.TrimSuffix(strings.TrimLeft(fields[5], " "), deletedSuffix)
		}

		mappings = append(mappings, found)
	}

	return mappings, nil
}

func (process *LinuxProcess) Read(address uint64, content []byte) error {
	if address > math.MaxInt64 {
		return fmt.Errorf("read memory at %#x: invalid address", address)
	}

	if _, err := process.memory.ReadAt(content, int64(address)); err != nil {
		return fmt.Errorf("read memory at %#x: %w", address, err)
	}

	return nil
}

func (process *LinuxProcess) Write(address uint64, content []byte) error {
	if address > math.MaxInt64 {
		return fmt.Errorf("write memory at %#x: invalid address", address)
	}

	if _, err := process.memory.WriteAt(content, int64(address)); err != nil {
		return fmt.Errorf("write memory at %#x: %w", address, err)
	}

	return nil
}

func (process *LinuxProcess) file(name string) string {
	return filepath.Join("/proc", strconv.Itoa(process.ID), name)
}

func pointerSize(path string) (int, error) {
	file, err := elf.Open(path)
	if err != nil {
		return 0, err
	}

	defer file.Close()
	switch file.Machine {
	case elf.EM_X86_64:
		return 8, nil
	case elf.EM_386:
		return 4, nil
	default:
		return 0, fmt.Errorf("%s is not supported", file.Machine)
	}
}

func findProcess(executable string) (int, string, error) {
	programs, err := programs()
	if err != nil {
		return 0, "", fmt.Errorf("list processes: %w", err)
	}

	var identifier, count int
	for candidate, path := range programs {
		if strings.EqualFold(filepath.Base(path), executable) {
			identifier = candidate
			count++
		}
	}

	switch count {
	case 0:
		return 0, "", fmt.Errorf("%s is not running", executable)
	case 1:
		return identifier, programs[identifier], nil
	default:
		return 0, "", fmt.Errorf("%s is running %d times", executable, count)
	}
}

func ProgramPaths() ([]string, error) {
	programs, err := programs()
	paths := make([]string, 0, len(programs))
	for _, path := range programs {
		paths = append(paths, path)
	}

	return paths, err
}

func programs() (map[int]string, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}

	found := map[int]string{}
	for _, entry := range entries {
		identifier, err := strconv.Atoi(entry.Name())
		if err != nil || !isOwn(entry) {
			continue
		}

		path, err := os.Readlink(filepath.Join("/proc", entry.Name(), "exe"))
		if path = strings.TrimSuffix(path, deletedSuffix); err == nil && IsLinuxGame(path) {
			found[identifier] = path
		}
	}

	return found, nil
}

func isOwn(entry fs.DirEntry) bool {
	information, err := entry.Info()
	if err != nil {
		return false
	}

	status, ok := information.Sys().(*syscall.Stat_t)
	return ok && int(status.Uid) == os.Getuid()
}

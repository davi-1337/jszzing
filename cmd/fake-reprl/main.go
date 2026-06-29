package main

import (
	"encoding/binary"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	fdCtrlRead  = 100
	fdCtrlWrite = 101
	fdDataRead  = 102
	fdDataWrite = 103
	shmSize     = 2 * 1024 * 1024
	numEdges    = 512
)

func main() {
	ctrlRead := os.NewFile(fdCtrlRead, "ctrl-read")
	ctrlWrite := os.NewFile(fdCtrlWrite, "ctrl-write")
	dataRead := os.NewFile(fdDataRead, "data-read")
	dataWrite := os.NewFile(fdDataWrite, "data-write")
	cov := openCoverage()
	if cov != nil {
		defer syscall.Munmap(cov)
		binary.LittleEndian.PutUint32(cov[:4], numEdges)
	}

	_, _ = ctrlWrite.Write([]byte("HELO"))
	var helo [4]byte
	if _, err := io.ReadFull(ctrlRead, helo[:]); err != nil || string(helo[:]) != "HELO" {
		os.Exit(70)
	}

	for {
		var action [4]byte
		if _, err := io.ReadFull(ctrlRead, action[:]); err != nil {
			return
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
		source := string(buf)
		if cov != nil {
			recordCoverage(cov, source)
		}
		if strings.Contains(source, "TIMEOUT") {
			time.Sleep(30 * time.Second)
		}
		if strings.Contains(source, "CRASH") {
			_ = syscall.Kill(syscall.Getpid(), syscall.SIGKILL)
			time.Sleep(time.Second)
		}
		if strings.Contains(source, "FUZZILLI_PRINT") {
			_, _ = dataWrite.Write([]byte("fake-reprl print\n"))
		} else {
			_, _ = dataWrite.Write([]byte("fake-reprl\n"))
		}
		var status int32
		trimmed := strings.TrimSpace(source)
		if strings.Contains(source, "FAIL") || strings.HasPrefix(trimmed, "throw ") {
			status = 1
		}
		var out [4]byte
		binary.LittleEndian.PutUint32(out[:], uint32(status))
		_, _ = ctrlWrite.Write(out[:])
	}
}

func openCoverage() []byte {
	name := os.Getenv("SHM_ID")
	if name == "" {
		return nil
	}
	path := filepath.Join("/dev/shm", name)
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil
	}
	size := int(info.Size())
	if size <= 0 || size > shmSize {
		size = shmSize
	}
	data, err := syscall.Mmap(int(file.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return nil
	}
	return data
}

func recordCoverage(data []byte, source string) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(source))
	v := h.Sum64()
	for i := 0; i < 4; i++ {
		edge := uint32((v >> (i * 12)) % numEdges)
		offset := 4 + edge/8
		if int(offset) >= len(data) {
			continue
		}
		data[offset] |= 1 << (edge % 8)
	}
}

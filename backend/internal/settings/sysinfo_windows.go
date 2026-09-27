//go:build windows

package settings

import (
	"syscall"
	"unsafe"
)

// memoryStatusEx 对应 Windows 的 MEMORYSTATUSEX 结构体
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// readMemInfo 通过 GlobalMemoryStatusEx 读取物理内存总量与可用量（MB）
func readMemInfo() (int, int, bool) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	globalMemoryStatusEx := kernel32.NewProc("GlobalMemoryStatusEx")

	var status memoryStatusEx
	status.Length = uint32(unsafe.Sizeof(status))
	ret, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if ret == 0 {
		return 0, 0, false
	}

	const mb = 1024 * 1024
	return int(status.TotalPhys / mb), int(status.AvailPhys / mb), true
}

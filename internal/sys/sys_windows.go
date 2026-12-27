// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package sys

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	k32 = syscall.NewLazyDLL("kernel32.dll")
	u32 = syscall.NewLazyDLL("user32.dll")
	pdh = syscall.NewLazyDLL("pdh.dll")

	pLockFileEx       = k32.NewProc("LockFileEx")
	pUnlockFileEx     = k32.NewProc("UnlockFileEx")
	pGlobalMemory     = k32.NewProc("GlobalMemoryStatusEx")
	pGetSystemTimes   = k32.NewProc("GetSystemTimes")
	pPowerStatus      = k32.NewProc("GetSystemPowerStatus")
	pDiskFree         = k32.NewProc("GetDiskFreeSpaceExW")
	pQueryImage       = k32.NewProc("QueryFullProcessImageNameW")
	pTickCount        = k32.NewProc("GetTickCount")
	pForeground       = u32.NewProc("GetForegroundWindow")
	pWindowPID        = u32.NewProc("GetWindowThreadProcessId")
	pLastInput        = u32.NewProc("GetLastInputInfo")
	pPdhOpen          = pdh.NewProc("PdhOpenQueryW")
	pPdhAdd           = pdh.NewProc("PdhAddEnglishCounterW")
	pPdhCollect       = pdh.NewProc("PdhCollectQueryData")
	pPdhArray         = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pPdhClose         = pdh.NewProc("PdhCloseQuery")
	queryLimited      = uint32(0x1000)
	stillActive       = uint32(259)
	pdhFmtDouble      = uintptr(0x200)
	pdhMoreData       = uintptr(0x800007D2)
	lockfileExclusive = uintptr(2)
)

func lockFile(f *os.File) error {
	var ov syscall.Overlapped
	r, _, e := pLockFileEx.Call(f.Fd(), lockfileExclusive, 0, 1, 0, uintptr(unsafe.Pointer(&ov)))
	if r == 0 {
		return e
	}
	return nil
}

func unlockFile(f *os.File) {
	var ov syscall.Overlapped
	pUnlockFileEx.Call(f.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&ov)))
}

func ft(t syscall.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }

func procStart(pid int) (int64, bool) {
	h, err := syscall.OpenProcess(queryLimited, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer syscall.CloseHandle(h)
	// A process whose handle someone keeps open can still be opened after it
	// ended, so the exit code decides.
	var code uint32
	if syscall.GetExitCodeProcess(h, &code) != nil || code != stillActive {
		return 0, false
	}
	var c, e, k, u syscall.Filetime
	if syscall.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return 0, false
	}
	return int64(ft(c)), true
}

var snapshot map[int]Proc

func procInfo(pid int) (Proc, bool) {
	if snapshot == nil {
		snapshot = map[int]Proc{}
		h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
		if err != nil {
			return Proc{}, false
		}
		defer syscall.CloseHandle(h)
		var e syscall.ProcessEntry32
		e.Size = uint32(unsafe.Sizeof(e))
		for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
			snapshot[int(e.ProcessID)] = Proc{PID: int(e.ProcessID), Parent: int(e.ParentProcessID), Name: syscall.UTF16ToString(e.ExeFile[:])}
		}
	}
	p, ok := snapshot[pid]
	if ok {
		p.Start, ok = procStart(pid)
	}
	return p, ok
}

// Read takes one snapshot. slow also queries the thermal counters, which cost
// more than the rest together.
func Read(dir string, slow bool) Reading {
	r := Reading{Cores: runtime.NumCPU(), TempSource: "unknown"}
	var m struct {
		Length, Load                                                    uint32
		TotalPhys, AvailPhys, TotalPage, AvailPage, TotalV, AvailV, Ext uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	if ok, _, _ := pGlobalMemory.Call(uintptr(unsafe.Pointer(&m))); ok != 0 {
		r.MemTotal, r.MemAvailable = &m.TotalPhys, &m.AvailPhys
	}
	var idle, kern, user syscall.Filetime
	if ok, _, _ := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user))); ok != 0 {
		total := ft(kern) + ft(user) // kernel time includes idle time
		r.CPUTotal, r.CPUBusy = ptr(total), ptr(total-ft(idle))
	}
	var pw struct {
		AC, Flag, Percent, Saver byte
		Life, Full               uint32
	}
	if ok, _, _ := pPowerStatus.Call(uintptr(unsafe.Pointer(&pw))); ok != 0 {
		if pw.AC <= 1 {
			r.OnBattery = ptr(pw.AC == 0)
		}
		if pw.Percent <= 100 && pw.Flag&128 == 0 {
			r.BatteryPct = ptr(int(pw.Percent))
		}
	}
	if p, err := syscall.UTF16PtrFromString(dir); err == nil {
		var free uint64
		if ok, _, _ := pDiskFree.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), 0, 0); ok != 0 {
			r.DiskFree = &free
		}
	}
	if slow {
		thermal(&r)
	}
	return r
}

// thermal reads the ACPI thermal zone through performance counters. It needs no
// administrator rights, but it is a board zone and not the CPU core sensor.
func thermal(r *Reading) {
	if pPdhOpen.Find() != nil {
		return
	}
	var q uintptr
	if s, _, _ := pPdhOpen.Call(0, 0, uintptr(unsafe.Pointer(&q))); s != 0 {
		return
	}
	defer pPdhClose.Call(q)
	add := func(path string) uintptr {
		var c uintptr
		p, _ := syscall.UTF16PtrFromString(path)
		if s, _, _ := pPdhAdd.Call(q, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&c))); s != 0 {
			return 0
		}
		return c
	}
	temp := add(`\Thermal Zone Information(*)\Temperature`)
	limit := add(`\Thermal Zone Information(*)\% Passive Limit`)
	if temp == 0 {
		return
	}
	if s, _, _ := pPdhCollect.Call(q); s != 0 {
		return
	}
	hi := 0.0
	for _, v := range counterValues(temp) {
		if v > hi {
			hi = v
		}
	}
	if c := hi - 273.15; c > 1 && c < 130 { // firmware that reports nonsense counts as unknown
		r.TempC, r.TempSource = &c, "acpi_zone"
	}
	if limit != 0 {
		low := 100.0
		vals := counterValues(limit)
		for _, v := range vals {
			if v > 0 && v < low {
				low = v
			}
		}
		if len(vals) > 0 {
			r.Throttled = ptr(low < 100)
		}
	}
}

func counterValues(c uintptr) []float64 {
	var size, count uint32
	s, _, _ := pPdhArray.Call(c, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if s != pdhMoreData || size == 0 {
		return nil
	}
	type item struct {
		Name   *uint16
		Status uint32
		Value  float64
	}
	buf := make([]uint64, size/8+1) // 8-byte aligned
	s, _, _ = pPdhArray.Call(c, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])))
	if s != 0 {
		return nil
	}
	var out []float64
	for _, it := range unsafe.Slice((*item)(unsafe.Pointer(&buf[0])), count) {
		if it.Status <= 1 {
			out = append(out, it.Value)
		}
	}
	return out
}

// ForegroundApp returns only the program name of the active window. Titles and
// document names are never read.
func ForegroundApp() (string, bool) {
	w, _, _ := pForeground.Call()
	if w == 0 {
		return "", false
	}
	var pid uint32
	pWindowPID.Call(w, uintptr(unsafe.Pointer(&pid)))
	h, err := syscall.OpenProcess(queryLimited, false, pid)
	if err != nil {
		return "", false
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if ok, _, _ := pQueryImage.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); ok == 0 {
		return "", false
	}
	return BaseName(syscall.UTF16ToString(buf[:n])), true
}

// IdleSeconds is the time since the last input. Which input it was is unknown.
func IdleSeconds() (float64, bool) {
	var li struct{ Size, Time uint32 }
	li.Size = uint32(unsafe.Sizeof(li))
	if ok, _, _ := pLastInput.Call(uintptr(unsafe.Pointer(&li))); ok == 0 {
		return 0, false
	}
	now, _, _ := pTickCount.Call()
	return float64(uint32(now)-li.Time) / 1000, true
}

func platformEnvironment() (string, string) { return "", "" }

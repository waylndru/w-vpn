package api

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// cpuSampler turns /proc counters into load percentages between two samples:
// the whole router (a container shares the host kernel, so /proc/stat is the
// router's) and Xray's own process. 100% means every core busy.
type cpuSampler struct {
	mu        sync.Mutex
	prevTotal uint64
	prevIdle  uint64
	prevProc  uint64
	prevPid   int
	load      cpuLoad
}

type cpuLoad struct {
	Router float64 `json:"router"`          // percent of all cores
	Xray   float64 `json:"xray"`            // percent of all cores
	Cores  int     `json:"cores,omitempty"` // as the kernel reports them
	Ok     bool    `json:"ok"`              // false until two samples exist
}

func (c *cpuSampler) snapshot() cpuLoad {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.load
}

func (c *cpuSampler) sample(pid int) {
	total, idle, ok := readProcStat()
	if !ok {
		return
	}
	var proc uint64
	if pid > 0 {
		proc, _ = readProcTicks(pid)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.prevTotal > 0 && total > c.prevTotal {
		dt := float64(total - c.prevTotal)
		l := cpuLoad{Cores: runtime.NumCPU(), Ok: true}
		if idle >= c.prevIdle {
			l.Router = clampPct(100 * (dt - float64(idle-c.prevIdle)) / dt)
		}
		if pid > 0 && pid == c.prevPid && proc >= c.prevProc {
			l.Xray = clampPct(100 * float64(proc-c.prevProc) / dt)
		}
		c.load = l
	}
	c.prevTotal, c.prevIdle, c.prevProc, c.prevPid = total, idle, proc, pid
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// readProcStat sums the aggregate "cpu" line: all jiffies, and idle+iowait.
func readProcStat() (total, idle uint64, ok bool) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0, false
	}
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		if i >= 8 { // guest time is already counted in user
			break
		}
		total += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	return total, idle, true
}

// readProcTicks is a process's utime+stime, in the same jiffies as /proc/stat.
func readProcTicks(pid int) (uint64, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, false
	}
	// the command name may hold spaces; fields resume after its ')'
	i := strings.LastIndexByte(string(b), ')')
	if i < 0 {
		return 0, false
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 13 {
		return 0, false
	}
	ut, _ := strconv.ParseUint(f[11], 10, 64)
	st, _ := strconv.ParseUint(f[12], 10, 64)
	return ut + st, true
}

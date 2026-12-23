package api

import (
	"runtime"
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

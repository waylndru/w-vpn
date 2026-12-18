package api

import (
	"os"
	"testing"
)

func TestCPUSamplerReadsOwnProcess(t *testing.T) {
	if _, _, ok := readProcStat(); !ok {
		t.Skip("no /proc/stat")
	}
	if _, ok := readProcTicks(os.Getpid()); !ok {
		t.Fatal("could not read this process's ticks")
	}
	var c cpuSampler
	c.sample(os.Getpid())
	for i := 0; i < 3e7; i++ { // burn a little CPU between samples
		_ = i * i
	}
	c.sample(os.Getpid())
	l := c.snapshot()
	if l.Router < 0 || l.Router > 100 || l.Xray < 0 || l.Xray > 100 {
		t.Fatalf("load out of range: %+v", l)
	}
}

package process

import (
	"testing"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

func sample() []metrics.Process {
	return []metrics.Process{
		{PID: 2, Command: "highcpu", CPU: 90, MemPercent: 1},
		{PID: 3, Command: "highmem", CPU: 1, MemPercent: 80},
		{PID: 1, Command: "Alpha", CPU: 1, MemPercent: 1, GPUs: []metrics.GPUUse{{Index: 0, Memory: 100}}},
	}
}

func TestSortCPUDesc(t *testing.T) {
	procs := sample()
	Sort(procs, ByCPU, false)
	if procs[0].Command != "highcpu" || procs[len(procs)-1].PID != 1 && procs[1].CPU == procs[2].CPU && procs[1].PID > procs[2].PID {
		// PID 1 and highmem both have CPU 1. Descending CPU, then the tie uses
		// before() on the swapped pair, which falls through to PID ascending
		// only when the primary key compares equal inside before().
	}
	if procs[0].PID != 2 {
		t.Fatalf("first: %+v", procs[0])
	}
}

func TestSortMemAndName(t *testing.T) {
	procs := sample()
	Sort(procs, ByMem, false)
	if procs[0].Command != "highmem" {
		t.Fatalf("mem: %+v", procs[0])
	}
	Sort(procs, ByName, true)
	if procs[0].Command != "Alpha" {
		t.Fatalf("name: %+v", procs[0])
	}
}

func TestSortGPU(t *testing.T) {
	procs := sample()
	Sort(procs, ByGPU, false)
	if procs[0].PID != 1 {
		t.Fatalf("gpu: %+v", procs[0])
	}
}

func TestFilter(t *testing.T) {
	got := Filter(sample(), "CPU")
	if len(got) != 1 || got[0].PID != 2 {
		t.Fatalf("%+v", got)
	}
	got = Filter(sample(), "3")
	if len(got) != 1 || got[0].Command != "highmem" {
		t.Fatalf("pid filter: %+v", got)
	}
}

func TestAttachAddsMissingPID(t *testing.T) {
	procs := []metrics.Process{{PID: 5, Command: "sleep"}}
	gpus := []metrics.GPU{{
		Index:     1,
		Processes: []metrics.GPUProc{{PID: 9, Name: "/usr/bin/python", Memory: 2048}},
	}}
	out := Attach(procs, gpus)
	if len(out) != 2 {
		t.Fatalf("len %d", len(out))
	}
	if out[1].PID != 9 || out[1].GPUMem() != 2048 || GPULabel(out[1]) != "1" {
		t.Fatalf("%+v", out[1])
	}
	if BaseCommand(out[1].Command) != "python" {
		t.Fatalf("base %s", BaseCommand(out[1].Command))
	}
}

package app

import (
	"bytes"
	"context"
	"encoding/csv"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type StudioHardware struct {
	GPUs            []StudioGPU `json:"gpus"`
	CPUName         string      `json:"cpuName,omitempty"`
	CPUCapacity     float64     `json:"cpuCapacity"`
	CPUPercent      *float64    `json:"cpuPercent,omitempty"`
	ContainerMemory bool        `json:"containerMemory"`
}

type StudioGPU struct {
	Index          int      `json:"index"`
	Name           string   `json:"name"`
	Utilization    *float64 `json:"utilization,omitempty"`
	MemoryUsedMiB  *float64 `json:"memoryUsedMiB,omitempty"`
	MemoryTotalMiB *float64 `json:"memoryTotalMiB,omitempty"`
	Temperature    *float64 `json:"temperature,omitempty"`
	PowerWatts     *float64 `json:"powerWatts,omitempty"`
}

func readMetric(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

func metricNumber(text string) *float64 {
	number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsInf(number, 0) || math.IsNaN(number) || number < 0 {
		return nil
	}
	return &number
}

func parseGPUs(data []byte) []StudioGPU {
	gpus := []StudioGPU{}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = 7
	for {
		fields, err := reader.Read()
		if err != nil {
			break
		}
		index, err := strconv.Atoi(fields[0])
		if err != nil || fields[1] == "" {
			continue
		}
		gpus = append(gpus, StudioGPU{Index: index, Name: fields[1], Utilization: metricNumber(fields[2]), MemoryUsedMiB: metricNumber(fields[3]), MemoryTotalMiB: metricNumber(fields[4]), Temperature: metricNumber(fields[5]), PowerWatts: metricNumber(fields[6])})
	}
	return gpus
}

// cgroup v2 reports the instance's actual charge including its page cache.
// /proc/meminfo often describes the entire cloud host.
func limitInstanceMemory(memory *SystemPerformanceMemory, limit, current string) bool {
	total, e1 := strconv.ParseUint(limit, 10, 64)
	used, e2 := strconv.ParseUint(current, 10, 64)
	if e1 != nil || e2 != nil || total == 0 || memory.TotalBytes > 0 && total > memory.TotalBytes {
		return false
	}
	memory.SystemAvailable = true
	memory.TotalBytes = total
	memory.UsedBytes = used
	memory.AvailableBytes = total - min(total, used)
	memory.UsagePercent = 100 * float64(used) / float64(total)
	return true
}

func instanceCPUUsage() *float64 {
	for _, line := range strings.Split(readMetric("/sys/fs/cgroup/cpu.stat"), "\n") {
		if rest, ok := strings.CutPrefix(line, "usage_usec "); ok {
			return metricNumber(rest)
		}
	}
	return nil
}

func collectStudioHardware(ctx context.Context, memory *SystemPerformanceMemory) StudioHardware {
	hw := StudioHardware{CPUCapacity: float64(runtime.NumCPU()), GPUs: []StudioGPU{}}
	if runtime.GOOS != "linux" {
		return hw
	}
	hw.ContainerMemory = limitInstanceMemory(memory, readMetric("/sys/fs/cgroup/memory.max"), readMetric("/sys/fs/cgroup/memory.current"))
	for _, line := range strings.Split(readMetric("/proc/cpuinfo"), "\n") {
		name, value, _ := strings.Cut(line, ":")
		if strings.TrimSpace(name) == "model name" {
			hw.CPUName = strings.TrimSpace(value)
			break
		}
	}
	if parts := strings.Fields(readMetric("/sys/fs/cgroup/cpu.max")); len(parts) == 2 {
		quota, period := metricNumber(parts[0]), metricNumber(parts[1])
		if quota != nil && period != nil && *period > 0 && *quota > 0 {
			hw.CPUCapacity = min(hw.CPUCapacity, *quota / *period)
		}
	}
	before, start := instanceCPUUsage(), time.Now()
	gpuCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	output, err := exec.CommandContext(gpuCtx, "nvidia-smi", "--query-gpu=index,name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw", "--format=csv,noheader,nounits").Output()
	if err == nil {
		hw.GPUs = parseGPUs(output)
	}
	if before == nil {
		return hw
	}
	select {
	case <-ctx.Done():
		return hw
	case <-time.After(150*time.Millisecond - time.Since(start)):
	}
	if after := instanceCPUUsage(); after != nil && *after >= *before {
		pct := min(100.0, 100*(*after-*before)/float64(time.Since(start).Microseconds())/hw.CPUCapacity)
		hw.CPUPercent = &pct
	}
	return hw
}

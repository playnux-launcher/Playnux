package host

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ProcessMetrics contains measurements for Playnux and its WebKit renderer
// processes. Game and store-client processes are deliberately excluded.
type ProcessMetrics struct {
	CPUPercent  float64 `json:"cpuPercent"`
	MemoryBytes uint64  `json:"memoryBytes"`
	Available   bool    `json:"available"`
}

type procSample struct {
	pid, parent int
	name        string
	cpuTicks    uint64
}

// GetProcessMetrics returns CPU and resident memory for the app process family.
// CPU is expressed as a percentage of one logical core and may exceed 100%.
func (h *Host) GetProcessMetrics() ProcessMetrics {
	totalCPU, totalMemory, ok := readPlaynuxProcesses(os.Getpid())
	if !ok {
		return ProcessMetrics{}
	}
	now := time.Now()
	h.metricsMu.Lock()
	defer h.metricsMu.Unlock()
	result := ProcessMetrics{MemoryBytes: totalMemory, Available: true}
	if !h.metricsAt.IsZero() && totalCPU >= h.metricsCPU {
		elapsed := now.Sub(h.metricsAt).Seconds()
		if elapsed > 0 {
			// Linux procfs CPU counters are measured in USER_HZ (100 on the
			// supported Linux targets used by Playnux).
			result.CPUPercent = float64(totalCPU-h.metricsCPU) / 100 / elapsed * 100
		}
	}
	h.metricsCPU = totalCPU
	h.metricsAt = now
	return result
}

func readPlaynuxProcesses(rootPID int) (uint64, uint64, bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, 0, false
	}
	all := make(map[int]procSample, len(entries))
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue
		}
		closing := strings.LastIndexByte(string(data), ')')
		if closing < 0 {
			continue
		}
		nameStart := strings.IndexByte(string(data), '(')
		fields := strings.Fields(string(data[closing+1:]))
		if nameStart < 0 || len(fields) < 22 {
			continue
		}
		parent, parentErr := strconv.Atoi(fields[1])
		userTicks, userErr := strconv.ParseUint(fields[11], 10, 64)
		systemTicks, systemErr := strconv.ParseUint(fields[12], 10, 64)
		if parentErr != nil || userErr != nil || systemErr != nil {
			continue
		}
		name := string(data[nameStart+1 : closing])
		all[pid] = procSample{pid: pid, parent: parent, name: name, cpuTicks: userTicks + systemTicks}
	}

	_, exists := all[rootPID]
	if !exists {
		return 0, 0, false
	}
	selected := map[int]bool{rootPID: true}
	changed := true
	for changed {
		changed = false
		for pid, sample := range all {
			if selected[pid] || !selected[sample.parent] || !strings.HasPrefix(sample.name, "WebKit") {
				continue
			}
			selected[pid] = true
			changed = true
		}
	}

	var cpu, memory uint64
	for pid := range selected {
		sample := all[pid]
		cpu += sample.cpuTicks
		memory += readResidentBytes(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	}
	return cpu, memory, true
}

func readResidentBytes(path string) uint64 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kib, _ := strconv.ParseUint(fields[1], 10, 64)
		return kib * 1024
	}
	return 0
}

//go:build linux

package settings

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// readMemInfo 读取 /proc/meminfo，返回总内存与可用内存（MB）
func readMemInfo() (int, int, bool) {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, false
	}
	defer file.Close()

	var totalKB, availableKB int
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			totalKB = value
		case "MemAvailable:":
			availableKB = value
		}
	}
	if totalKB == 0 {
		return 0, 0, false
	}
	return totalKB / 1024, availableKB / 1024, true
}

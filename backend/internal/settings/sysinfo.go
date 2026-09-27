package settings

import (
	"fmt"
	"runtime"
	"strings"
)

// SystemInfo 服务器检测信息，用于给出并发建议
type SystemInfo struct {
	CPUCores          int `json:"cpu_cores"`
	MemoryTotalMB     int `json:"memory_total_mb"`
	MemoryAvailableMB int `json:"memory_available_mb"`
}

// DetectSystem 读取 CPU 核心数与内存信息（内存不可读时返回 0）
func DetectSystem() SystemInfo {
	info := SystemInfo{CPUCores: runtime.NumCPU()}
	if total, available, ok := readMemInfo(); ok {
		info.MemoryTotalMB = total
		info.MemoryAvailableMB = available
	}
	return info
}

// RecommendConcurrency 根据服务器配置与订阅源数量给出建议并发数，同时返回依据说明。
// 规则：CPU 核心数 × 4，限制在 [4, MaxConcurrency]；再受可用内存（每并发约 128MB）
// 与订阅源数量约束，最后夹在 [MinConcurrency, MaxConcurrency] 内。
func RecommendConcurrency(system SystemInfo, feedCount int) (int, string) {
	cores := system.CPUCores
	if cores < 1 {
		cores = 1
	}

	recommended := cores * 4
	reasons := []string{fmt.Sprintf("%d 核 × 4", cores)}

	if recommended > MaxConcurrency {
		recommended = MaxConcurrency
		reasons = append(reasons, fmt.Sprintf("不超过上限 %d", MaxConcurrency))
	}

	if system.MemoryAvailableMB > 0 {
		reasons = append(reasons, fmt.Sprintf("可用内存 %dMB", system.MemoryAvailableMB))
		memoryCap := system.MemoryAvailableMB / 128
		if memoryCap < MinConcurrency {
			memoryCap = MinConcurrency
		}
		if memoryCap < recommended {
			recommended = memoryCap
			reasons = append(reasons, "受可用内存限制")
		}
	}

	if feedCount > 0 && feedCount < recommended {
		recommended = feedCount
		reasons = append(reasons, fmt.Sprintf("订阅源只有 %d 个", feedCount))
	}

	if recommended < MinConcurrency {
		recommended = MinConcurrency
	}
	if recommended > MaxConcurrency {
		recommended = MaxConcurrency
	}

	return recommended, strings.Join(reasons, "，")
}

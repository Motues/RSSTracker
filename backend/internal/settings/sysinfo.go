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

// ReasonItem 并发建议依据的结构化片段，前端按当前语言拼接成完整说明。
type ReasonItem struct {
	Key    string         `json:"key"`
	Params map[string]any `json:"params,omitempty"`
}

// RecommendConcurrency 根据服务器配置与订阅源数量给出建议并发数，同时返回中文依据说明（兼容旧接口）。
func RecommendConcurrency(system SystemInfo, feedCount int) (int, string) {
	recommended, reasons := RecommendConcurrencyDetails(system, feedCount)
	parts := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		switch reason.Key {
		case "settings.reason.cpu":
			parts = append(parts, fmt.Sprintf("%d 核 × 4", intParam(reason.Params, "cores")))
		case "settings.reason.maxLimit":
			parts = append(parts, fmt.Sprintf("不超过上限 %d", intParam(reason.Params, "max")))
		case "settings.reason.availableMemory":
			parts = append(parts, fmt.Sprintf("可用内存 %dMB", intParam(reason.Params, "mb")))
		case "settings.reason.memoryLimited":
			parts = append(parts, "受可用内存限制")
		case "settings.reason.feedCount":
			parts = append(parts, fmt.Sprintf("订阅源只有 %d 个", intParam(reason.Params, "count")))
		}
	}
	return recommended, strings.Join(parts, "，")
}

// RecommendConcurrencyDetails 与 RecommendConcurrency 使用同一套规则，但返回结构化的依据片段。
// 规则：CPU 核心数 × 4，限制在 [4, MaxConcurrency]；再受可用内存（每并发约 128MB）
// 与订阅源数量约束，最后夹在 [MinConcurrency, MaxConcurrency] 内。
func RecommendConcurrencyDetails(system SystemInfo, feedCount int) (int, []ReasonItem) {
	cores := system.CPUCores
	if cores < 1 {
		cores = 1
	}

	recommended := cores * 4
	reasons := []ReasonItem{{
		Key:    "settings.reason.cpu",
		Params: map[string]any{"cores": cores, "count": cores},
	}}

	if recommended > MaxConcurrency {
		recommended = MaxConcurrency
		reasons = append(reasons, ReasonItem{
			Key:    "settings.reason.maxLimit",
			Params: map[string]any{"max": MaxConcurrency},
		})
	}

	if system.MemoryAvailableMB > 0 {
		reasons = append(reasons, ReasonItem{
			Key:    "settings.reason.availableMemory",
			Params: map[string]any{"mb": system.MemoryAvailableMB},
		})
		memoryCap := system.MemoryAvailableMB / 128
		if memoryCap < MinConcurrency {
			memoryCap = MinConcurrency
		}
		if memoryCap < recommended {
			recommended = memoryCap
			reasons = append(reasons, ReasonItem{Key: "settings.reason.memoryLimited"})
		}
	}

	if feedCount > 0 && feedCount < recommended {
		recommended = feedCount
		reasons = append(reasons, ReasonItem{
			Key:    "settings.reason.feedCount",
			Params: map[string]any{"count": feedCount},
		})
	}

	if recommended < MinConcurrency {
		recommended = MinConcurrency
	}
	if recommended > MaxConcurrency {
		recommended = MaxConcurrency
	}

	return recommended, reasons
}

func intParam(params map[string]any, key string) int {
	if value, ok := params[key].(int); ok {
		return value
	}
	return 0
}

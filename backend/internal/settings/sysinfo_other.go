//go:build !linux && !windows

package settings

// readMemInfo 其它平台暂不读取内存信息（前端会显示「不可读取」，建议值只按 CPU 核心数计算）
func readMemInfo() (int, int, bool) {
	return 0, 0, false
}

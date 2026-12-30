package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"rss-tracker-backend/internal/apperr"
)

// allowPrivateNetworks 控制是否允许访问私有/本地网络地址。
// 默认 true（单人自用的局域网部署常见）；设为 false 时在 DNS 解析与连接阶段拒绝私有地址，
// 并拒绝重定向到私有地址，降低 SSRF 风险。
var allowPrivateNetworks atomic.Bool

func init() {
	allowPrivateNetworks.Store(true)
}

// ConfigureNetworkPolicy 设置是否允许私有网络地址。
func ConfigureNetworkPolicy(allow bool) {
	allowPrivateNetworks.Store(allow)
}

// AllowPrivateNetworks 返回当前网络策略。
func AllowPrivateNetworks() bool {
	return allowPrivateNetworks.Load()
}

// ErrPrivateNetworkBlocked 目标地址落在私有/本地网络而被拒绝。
var ErrPrivateNetworkBlocked = apperr.New("api.errors.privateNetworkBlocked", "出于安全考虑，已拒绝访问私有或本地网络地址", nil)

// isBlockedIP 判断 IP 是否属于不应从公网访问的私有/本地范围。
func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return true
	}
	// 100.64.0.0/10（CGNAT）与 192.0.0.0/24 等特殊用途地址
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return true
		}
		if v4[0] == 0 {
			return true
		}
	}
	return false
}

// validateOutboundURL 检查协议白名单；禁止私有网络时解析主机名并校验所有 IP。
func validateOutboundURL(ctx context.Context, rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" {
		return apperr.New("api.errors.invalidUrlFormat", "链接格式不正确", nil)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return apperr.New("api.errors.unsupportedScheme", "仅支持 http/https 链接", nil)
	}
	if allowPrivateNetworks.Load() {
		return nil
	}
	host := parsed.Hostname()
	if host == "" {
		return apperr.New("api.errors.invalidUrlFormat", "链接格式不正确", nil)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return ErrPrivateNetworkBlocked
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return err
	}
	if len(addrs) == 0 {
		return fmt.Errorf("无法解析主机 %s", host)
	}
	for _, addr := range addrs {
		if isBlockedIP(addr.IP) {
			return ErrPrivateNetworkBlocked
		}
	}
	return nil
}

// guardedDialContext 在禁止私有网络时于连接阶段再次校验解析出的 IP，
// 防止 DNS 重绑定绕过前置校验。
func guardedDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	if allowPrivateNetworks.Load() {
		return dialer.DialContext(ctx, network, addr)
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return nil, ErrPrivateNetworkBlocked
		}
		return dialer.DialContext(ctx, network, addr)
	}

	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("无法解析主机 %s", host)
	}
	for _, addr := range addrs {
		if isBlockedIP(addr.IP) {
			return nil, ErrPrivateNetworkBlocked
		}
	}

	var lastErr error
	for _, item := range addrs {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(item.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("无法连接目标地址")
	}
	return nil, lastErr
}

// guardRedirects 限制重定向次数，并拒绝跳转到非 http/https 或私有地址。
func guardRedirects(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("重定向次数过多")
	}
	if req.URL == nil {
		return errors.New("无效的重定向地址")
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return apperr.New("api.errors.unsupportedScheme", "仅支持 http/https 链接", nil)
	}
	if err := validateOutboundURL(req.Context(), req.URL.String()); err != nil {
		return err
	}
	if tracker := redirectTrackerFromContext(req.Context()); tracker != nil {
		tracker.add(req.URL.String())
	}
	return nil
}

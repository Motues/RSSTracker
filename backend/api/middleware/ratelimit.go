package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// loginAttempt 记录某个 IP 的登录失败情况
type loginAttempt struct {
	count       int
	lockedUntil time.Time
	lastSeen    time.Time
}

// LoginLimiter 登录失败限流器：同一 IP 连续失败达到上限后锁定一段时间
type LoginLimiter struct {
	mu           sync.Mutex
	attempts     map[string]*loginAttempt
	maxAttempts  int
	lockDuration time.Duration
}

// NewLoginLimiter 创建限流器，maxAttempts <= 0 表示不限制
func NewLoginLimiter(maxAttempts, lockMinutes int) *LoginLimiter {
	if lockMinutes <= 0 {
		lockMinutes = 15
	}
	l := &LoginLimiter{
		attempts:     make(map[string]*loginAttempt),
		maxAttempts:  maxAttempts,
		lockDuration: time.Duration(lockMinutes) * time.Minute,
	}
	go l.cleanupLoop()
	return l
}

// Enabled 是否启用了限流
func (l *LoginLimiter) Enabled() bool {
	return l != nil && l.maxAttempts > 0
}

// Locked 判断该 IP 是否处于锁定期，返回剩余锁定时间
func (l *LoginLimiter) Locked(ip string) (bool, time.Duration) {
	if !l.Enabled() {
		return false, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[ip]
	if !ok {
		return false, 0
	}
	if remaining := time.Until(attempt.lockedUntil); remaining > 0 {
		return true, remaining
	}
	return false, 0
}

// Fail 记录一次登录失败，达到上限时锁定
func (l *LoginLimiter) Fail(ip string) {
	if !l.Enabled() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[ip]
	if !ok {
		attempt = &loginAttempt{}
		l.attempts[ip] = attempt
	}
	attempt.count++
	attempt.lastSeen = time.Now()
	if attempt.count >= l.maxAttempts {
		attempt.lockedUntil = time.Now().Add(l.lockDuration)
		attempt.count = 0 // 锁定后重新计数，解锁后从 0 开始
	}
}

// Reset 登录成功后清除该 IP 的失败记录
func (l *LoginLimiter) Reset(ip string) {
	if !l.Enabled() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, ip)
}

// Remaining 返回解锁前还允许的失败次数
func (l *LoginLimiter) Remaining(ip string) int {
	if !l.Enabled() {
		return -1
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[ip]
	if !ok {
		return l.maxAttempts
	}
	// 处于锁定期时不再提示剩余次数
	if time.Now().Before(attempt.lockedUntil) {
		return 0
	}
	if remaining := l.maxAttempts - attempt.count; remaining > 0 {
		return remaining
	}
	return 0
}

// Middleware 在进入登录处理器前拦截处于锁定状态的 IP
func (l *LoginLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if locked, remaining := l.Locked(c.ClientIP()); locked {
			minutes := int(remaining.Minutes()) + 1
			c.JSON(http.StatusTooManyRequests, gin.H{
				"code":           429,
				"message":        "登录失败次数过多，请 " + strconv.Itoa(minutes) + " 分钟后再试",
				"message_key":    "api.login.tooManyAttempts",
				"message_params": gin.H{"minutes": minutes, "count": minutes},
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

// cleanupLoop 定期清理过期记录，避免内存无限增长
func (l *LoginLimiter) cleanupLoop() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		l.mu.Lock()
		now := time.Now()
		for ip, attempt := range l.attempts {
			if now.After(attempt.lockedUntil) && now.Sub(attempt.lastSeen) > l.lockDuration {
				delete(l.attempts, ip)
			}
		}
		l.mu.Unlock()
	}
}

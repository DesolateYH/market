package domain

import "time"

type LoginEventType string

const (
	LoginSuccess LoginEventType = "login_success"
	LoginFailure LoginEventType = "login_failure"
	Logout       LoginEventType = "logout"
)

// LoginEvent 是一次登录/登出/失败尝试的审计记录。
// 登录失败无法归属账号时 UserID 为空字符串。
type LoginEvent struct {
	ID        string
	UserID    string
	EventType LoginEventType
	IP        string
	UserAgent string
	CreatedAt time.Time
}

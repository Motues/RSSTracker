package apperr

import "errors"

// Error 携带稳定的本地化 key 与参数，Error() 保留原有中文文案用于日志和旧客户端兼容。
type Error struct {
	Key     string
	Params  map[string]any
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Key
}

func (e *Error) Unwrap() error {
	return e.Err
}

// New 创建一个带稳定 key 的错误。
func New(key, message string, params map[string]any) *Error {
	return &Error{Key: key, Params: params, Message: message}
}

// Wrap 创建一个保留底层错误的带 key 错误。
func Wrap(key, message string, params map[string]any, err error) *Error {
	return &Error{Key: key, Params: params, Message: message, Err: err}
}

// Details 提取错误里携带的 key 与参数；没有则返回 false。
func Details(err error) (string, map[string]any, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target.Key, target.Params, true
	}
	return "", nil, false
}

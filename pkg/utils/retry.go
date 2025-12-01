package utils

import (
	"context"
	"fmt"
	"time"
)

// RetryFunc 重试函数类型
type RetryFunc func() error

// Retry 重试执行函数
func Retry(ctx context.Context, attempts int, backoff []time.Duration, fn RetryFunc) error {
	var lastErr error

	for i := 0; i < attempts; i++ {
		// 检查上下文是否已取消
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// 执行函数
		if err := fn(); err == nil {
			return nil
		} else {
			lastErr = err
		}

		// 最后一次尝试后不需要等待
		if i == attempts-1 {
			break
		}

		// 等待退避时间
		delay := getBackoffDelay(i, backoff)
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return fmt.Errorf("retry failed after %d attempts: %w", attempts, lastErr)
}

// getBackoffDelay 获取退避延迟时间
func getBackoffDelay(attempt int, backoff []time.Duration) time.Duration {
	if attempt < len(backoff) {
		return backoff[attempt]
	}
	// 如果超出backoff数组长度，使用最后一个值
	if len(backoff) > 0 {
		return backoff[len(backoff)-1]
	}
	// 默认1秒
	return time.Second
}

// ExponentialBackoff 生成指数退避延迟序列
func ExponentialBackoff(base time.Duration, max time.Duration, count int) []time.Duration {
	delays := make([]time.Duration, count)
	current := base
	for i := 0; i < count; i++ {
		delays[i] = current
		current *= 2
		if current > max {
			current = max
		}
	}
	return delays
}


package workwx

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// WebhookOverflowStrategy Webhook 发送速率溢出策略
type WebhookOverflowStrategy int

const (
	// WebhookOverflowStrategyWait 等待队列释放（阻塞）
	WebhookOverflowStrategyWait WebhookOverflowStrategy = iota
	// WebhookOverflowStrategyDiscard 直接丢弃
	WebhookOverflowStrategyDiscard
	// WebhookOverflowStrategyError 返回错误
	WebhookOverflowStrategyError
)

// WebhookRateLimitConfig Webhook 发送速率限制配置
type WebhookRateLimitConfig struct {
	// MaxPerSecond 每秒最多发送 N 条消息
	MaxPerSecond int
	// BurstCapacity 突发桶容量
	BurstCapacity int
	// OverflowStrategy 溢出策略
	OverflowStrategy WebhookOverflowStrategy
	// MaxQueueSize 最大队列长度（仅用于 Wait 策略，默认无限制）
	MaxQueueSize int
}

// ErrWebhookRateLimited Webhook 发送被限流错误
var ErrWebhookRateLimited = errors.New("webhook send rate limited")

// ErrWebhookQueueFull Webhook 发送队列已满错误
var ErrWebhookQueueFull = errors.New("webhook send queue is full")

// rateLimitedFunc 被限流的函数类型
type rateLimitedFunc func() error

// queuedTask 封装了入队任务与其结果通道
type queuedTask struct {
	fn      rateLimitedFunc
	result  chan error
}
type webhookRateLimiter struct {
	config *WebhookRateLimitConfig
	logger func(format string, args ...any)

	mutex       sync.Mutex
	stopOnce    sync.Once
	tokens      float64
	lastRefill  time.Time
	stopChan    chan struct{}
	queue      chan *queuedTask
	queueClosed bool
	stopped     bool
}

// newWebhookRateLimiter 创建 Webhook 速率限制器
func newWebhookRateLimiter(config *WebhookRateLimitConfig, logger func(format string, args ...any)) *webhookRateLimiter {
	if config == nil || config.MaxPerSecond <= 0 {
		return nil
	}

	if logger == nil {
		logger = func(format string, args ...any) {}
	}

	burstCapacity := config.BurstCapacity
	if burstCapacity <= 0 {
		burstCapacity = config.MaxPerSecond
	}

	limiter := &webhookRateLimiter{
		config:     config,
		logger:     logger,
		tokens:     float64(burstCapacity),
		lastRefill: time.Now(),
		stopChan:   make(chan struct{}),
	}

	if config.OverflowStrategy == WebhookOverflowStrategyWait {
		queueSize := config.MaxQueueSize
		if queueSize <= 0 {
			queueSize = 10000
		}
		limiter.queue = make(chan *queuedTask, queueSize)
		go limiter.queueWorker()
	}

	return limiter
}

// refill 补充令牌
func (l *webhookRateLimiter) refill() {
	now := time.Now()
	elapsed := now.Sub(l.lastRefill).Seconds()
	l.tokens += elapsed * float64(l.config.MaxPerSecond)

	capacity := float64(l.config.BurstCapacity)
	if capacity <= 0 {
		capacity = float64(l.config.MaxPerSecond)
	}
	if l.tokens > capacity {
		l.tokens = capacity
	}
	l.lastRefill = now
}

// tryAcquire 尝试获取令牌，非阻塞
func (l *webhookRateLimiter) tryAcquire() bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.refill()
	if l.tokens >= 1 {
		l.tokens -= 1
		return true
	}
	return false
}

// waitForToken 等待获取令牌，阻塞直到获取成功或上下文取消
func (l *webhookRateLimiter) waitForToken(ctx context.Context) error {
	for {
		l.mutex.Lock()
		l.refill()
		if l.tokens >= 1 {
			l.tokens -= 1
			l.mutex.Unlock()
			return nil
		}

		needed := (1.0 - l.tokens) / float64(l.config.MaxPerSecond)
		waitDuration := time.Duration(needed * float64(time.Second))
		if waitDuration < time.Millisecond {
			waitDuration = time.Millisecond
		}
		l.mutex.Unlock()

		select {
		case <-time.After(waitDuration):
		case <-ctx.Done():
			return ctx.Err()
		case <-l.stopChan:
			return errors.New("rate limiter stopped")
		}
	}
}

// queueWorker 队列处理 goroutine
func (l *webhookRateLimiter) queueWorker() {
	for {
		select {
		case <-l.stopChan:
			l.mutex.Lock()
			l.stopped = true
			if !l.queueClosed {
				l.queueClosed = true
				close(l.queue)
			}
			l.mutex.Unlock()
			// 排空剩余任务，通知它们已取消
			for task := range l.queue {
				if task != nil && task.result != nil {
					task.result <- errors.New("rate limiter stopped")
					close(task.result)
				}
			}
			return
		case task := <-l.queue:
			if task == nil {
				continue
			}
			var sendErr error
			if err := l.waitForToken(context.Background()); err != nil {
				sendErr = fmt.Errorf("queue worker failed to acquire token: %w", err)
			} else {
				sendErr = task.fn()
				if sendErr != nil {
					l.logger("queued webhook send failed: %v", sendErr)
				}
			}
			if task.result != nil {
				task.result <- sendErr
				close(task.result)
			}
		}
	}
}

// execute 执行被限流的函数
func (l *webhookRateLimiter) execute(fn rateLimitedFunc) error {
	if l == nil {
		return fn()
	}

	l.mutex.Lock()
	if l.stopped {
		l.mutex.Unlock()
		return errors.New("rate limiter stopped")
	}
	l.mutex.Unlock()

	if l.tryAcquire() {
		return fn()
	}

	switch l.config.OverflowStrategy {
	case WebhookOverflowStrategyDiscard:
		l.logger("webhook send discarded due to rate limit")
		return nil

	case WebhookOverflowStrategyError:
		return ErrWebhookRateLimited

	case WebhookOverflowStrategyWait:
		fallthrough

	default:
		l.mutex.Lock()
		if l.stopped || l.queueClosed {
			l.mutex.Unlock()
			return errors.New("rate limiter stopped")
		}
		if l.queue == nil {
			l.mutex.Unlock()
			return errors.New("rate limiter queue not initialized")
		}

		resultCh := make(chan error, 1)
		task := &queuedTask{fn: fn, result: resultCh}

		select {
		case l.queue <- task:
			l.mutex.Unlock()
		default:
			l.mutex.Unlock()
			l.logger("webhook send queue is full")
			return ErrWebhookQueueFull
		}

		// 等待异步发送结果返回给调用方
		select {
		case err := <-resultCh:
			return err
		case <-l.stopChan:
			return errors.New("rate limiter stopped while waiting for queued send result")
		}
	}
}

// stop 停止速率限制器，幂等安全，可反复调用
func (l *webhookRateLimiter) stop() {
	if l == nil {
		return
	}
	l.stopOnce.Do(func() {
		l.mutex.Lock()
		l.stopped = true
		if l.queue != nil && !l.queueClosed {
			l.queueClosed = true
			close(l.queue)
		}
		l.mutex.Unlock()
		close(l.stopChan)
	})
}

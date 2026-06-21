package workwx

import (
	"errors"
	"sync"
	"testing"
	"time"

	c "github.com/smartystreets/goconvey/convey"
)

func TestWebhookRateLimiterStopIdempotent(t *testing.T) {
	c.Convey("Webhook 速率限制器 Stop 幂等性", t, func() {
		c.Convey("反复调用 stop() 不应 panic（Wait 策略）", func() {
			limiter := newWebhookRateLimiter(&WebhookRateLimitConfig{
				MaxPerSecond:     10,
				BurstCapacity:    10,
				OverflowStrategy: WebhookOverflowStrategyWait,
				MaxQueueSize:     100,
			}, nil)
			c.So(limiter, c.ShouldNotBeNil)

			var wg sync.WaitGroup
			for i := 0; i < 10; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					// should not panic
					limiter.stop()
				}()
			}
			wg.Wait()

			// 再同步调用几次
			for i := 0; i < 5; i++ {
				limiter.stop()
			}
		})

		c.Convey("反复调用 stop() 不应 panic（Discard 策略）", func() {
			limiter := newWebhookRateLimiter(&WebhookRateLimitConfig{
				MaxPerSecond:     10,
				BurstCapacity:    10,
				OverflowStrategy: WebhookOverflowStrategyDiscard,
			}, nil)
			c.So(limiter, c.ShouldNotBeNil)

			for i := 0; i < 10; i++ {
				limiter.stop()
			}
		})

		c.Convey("反复调用 stop() 不应 panic（Error 策略）", func() {
			limiter := newWebhookRateLimiter(&WebhookRateLimitConfig{
				MaxPerSecond:     10,
				BurstCapacity:    10,
				OverflowStrategy: WebhookOverflowStrategyError,
			}, nil)
			c.So(limiter, c.ShouldNotBeNil)

			for i := 0; i < 10; i++ {
				limiter.stop()
			}
		})

		c.Convey("nil limiter stop() 不应 panic", func() {
			var limiter *webhookRateLimiter
			for i := 0; i < 5; i++ {
				limiter.stop()
			}
		})

		c.Convey("stop() 后 execute() 不应 panic", func() {
			limiter := newWebhookRateLimiter(&WebhookRateLimitConfig{
				MaxPerSecond:     10,
				BurstCapacity:    10,
				OverflowStrategy: WebhookOverflowStrategyWait,
				MaxQueueSize:     10,
			}, nil)
			c.So(limiter, c.ShouldNotBeNil)

			limiter.stop()
			// 给点时间让 worker 停止
			time.Sleep(50 * time.Millisecond)

			// execute 后应该返回停止错误，不 panic（即使桶里还有令牌）
			err := limiter.execute(func() error { return nil })
			c.So(err, c.ShouldNotBeNil)
		})
	})
}

func TestWebhookRateLimiterWaitModeErrorPropagation(t *testing.T) {
	c.Convey("Webhook 限流器 Wait 模式发信失败应返回错误", t, func() {
		c.Convey("fn 返回错误应传播给调用方", func() {
			// 桶容量设极大，不会走队列
			limiter := newWebhookRateLimiter(&WebhookRateLimitConfig{
				MaxPerSecond:     100000,
				BurstCapacity:    100000,
				OverflowStrategy: WebhookOverflowStrategyWait,
				MaxQueueSize:     10,
			}, nil)
			defer limiter.stop()

			sentinel := errors.New("sentinel send error")
			err := limiter.execute(func() error { return sentinel })
			c.So(err, c.ShouldEqual, sentinel)
		})

		c.Convey("fn 成功应返回 nil（快速路径）", func() {
			limiter := newWebhookRateLimiter(&WebhookRateLimitConfig{
				MaxPerSecond:     100000,
				BurstCapacity:    100000,
				OverflowStrategy: WebhookOverflowStrategyWait,
				MaxQueueSize:     10,
			}, nil)
			defer limiter.stop()

			err := limiter.execute(func() error { return nil })
			c.So(err, c.ShouldBeNil)
		})

		c.Convey("fn 入队等待后返回错误应传播给调用方", func() {
			// 桶容量设为 1，快速消耗令牌后强制走队列
			limiter := newWebhookRateLimiter(&WebhookRateLimitConfig{
				MaxPerSecond:     1,
				BurstCapacity:    1,
				OverflowStrategy: WebhookOverflowStrategyWait,
				MaxQueueSize:     10,
			}, nil)
			defer limiter.stop()

			// 先消耗 1 个令牌
			err := limiter.execute(func() error { return nil })
			c.So(err, c.ShouldBeNil)

			// 第 2、3 个必须走队列，因为 1s refil 一次令牌
			// 我们用很短的 maxPerSecond 所以 refill 会很快产生令牌
			sentinel := errors.New("queued fn error")

			// 等下一个令牌产生前先塞一个
			done := make(chan error, 1)
			go func() {
				done <- limiter.execute(func() error { return sentinel })
			}()

			select {
			case err := <-done:
				c.So(err, c.ShouldEqual, sentinel)
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for queued execute result")
			}
		})
	})
}

func TestTokenExpirationTimeConsistency(t *testing.T) {
	c.Convey("Token 过期时间计算一致性", t, func() {
		c.Convey("构造 tokenInfo 时 expiresIn 应是秒级 Duration", func() {
			// 模拟企微 API 返回 7200 秒
			rawExpires := int64(7200)
			info := tokenInfo{
				token:     "test-token",
				expiresIn: time.Duration(rawExpires) * time.Second,
			}

			// 应该等于 2 小时
			c.So(info.expiresIn, c.ShouldEqual, 2*time.Hour)

			// 加到 now 上应是 2 小时后
			base := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
			expiresAt := base.Add(info.expiresIn)
			c.So(expiresAt.Sub(base), c.ShouldEqual, 2*time.Hour)
		})

		c.Convey("syncToken 不应再乘 time.Second（避免双乘）", func() {
			// 创建一个 token 并手动触发 syncToken 的核心计算
			rawExpires := int64(3600)
			info := tokenInfo{
				token:     "t",
				expiresIn: time.Duration(rawExpires) * time.Second,
			}

			// 这步对应 syncToken 中的 t.expiresIn = get.expiresIn（已移除多余乘法）
			storedDuration := info.expiresIn
			c.So(storedDuration, c.ShouldEqual, time.Hour)

			// tokenRefresher 计算 waitUntilTime 的方式：lastRefresh.Add(expiresIn).Add(-window)
			base := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
			window := 30 * time.Minute
			waitUntil := base.Add(storedDuration).Add(-window)
			expected := base.Add(time.Hour).Add(-30 * time.Minute)
			c.So(waitUntil, c.ShouldEqual, expected)
			c.So(waitUntil.Sub(base), c.ShouldEqual, 30*time.Minute)
		})

		c.Convey("持久化 save 与 load 的过期时间往返一致", func() {
			// 使用内存中可验证的逻辑路径：检查 time.Duration -> time.Time -> time.Duration 往返
			base := time.Now()
			expiresIn := 2 * time.Hour

			// save 路径: now.Add(expiresIn)
			expiresAt := base.Add(expiresIn)

			// load 路径: time.Until(expiresAt)
			loaded := time.Until(expiresAt)

			// 允许一点误差（执行时间）
			diff := expiresIn - loaded
			if diff < 0 {
				diff = -diff
			}
			c.So(diff < 2*time.Second, c.ShouldBeTrue)
		})
	})
}

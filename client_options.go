package workwx

import (
	"net/http"
)

// DefaultQYAPIHost 默认企业微信 API Host
const DefaultQYAPIHost = "https://qyapi.weixin.qq.com"

type options struct {
	QYAPIHost                      string
	HTTP                           *http.Client
	AccessTokenProvider            ITokenProvider
	JSAPITicketProvider            ITokenProvider
	JSAPITicketAgentConfigProvider ITokenProvider
	Logger                         func(format string, args ...any)
	AccessTokenPersistence         *TokenPersistenceConfig
	JSAPITicketPersistence         *TokenPersistenceConfig
	JSAPITicketAgentConfigPersistence *TokenPersistenceConfig
	WebhookRateLimit               *WebhookRateLimitConfig
}

// CtorOption 客户端对象构造参数
type CtorOption interface {
	applyTo(*options)
}

// impl Default for options
func defaultOptions() options {
	return options{
		QYAPIHost:                      DefaultQYAPIHost,
		HTTP:                           &http.Client{},
		AccessTokenProvider:            nil,
		JSAPITicketProvider:            nil,
		JSAPITicketAgentConfigProvider: nil,
		Logger:                         nil,
		AccessTokenPersistence:         nil,
		JSAPITicketPersistence:         nil,
		JSAPITicketAgentConfigPersistence: nil,
		WebhookRateLimit:               nil,
	}
}

//
//
//

type withQYAPIHost struct {
	x string
}

// WithQYAPIHost 覆盖默认企业微信 API 域名
func WithQYAPIHost(host string) CtorOption {
	return &withQYAPIHost{x: host}
}

var _ CtorOption = (*withQYAPIHost)(nil)

func (x *withQYAPIHost) applyTo(y *options) {
	y.QYAPIHost = x.x
}

//
//
//

type withHTTPClient struct {
	x *http.Client
}

// WithHTTPClient 使用给定的 http.Client 作为 HTTP 客户端
func WithHTTPClient(client *http.Client) CtorOption {
	return &withHTTPClient{x: client}
}

var _ CtorOption = (*withHTTPClient)(nil)

func (x *withHTTPClient) applyTo(y *options) {
	y.HTTP = x.x
}

//
//
//

type withAccessTokenProvider struct {
	x ITokenProvider
}

func WithAccessTokenProvider(provider ITokenProvider) CtorOption {
	return &withAccessTokenProvider{x: provider}
}

var _ CtorOption = (*withAccessTokenProvider)(nil)

func (x *withAccessTokenProvider) applyTo(y *options) {
	y.AccessTokenProvider = x.x
}

//
//
//

type withJSAPITicketProvider struct {
	x ITokenProvider
}

func WithJSAPITicketProvider(provider ITokenProvider) CtorOption {
	return &withJSAPITicketProvider{x: provider}
}

var _ CtorOption = (*withJSAPITicketProvider)(nil)

func (x *withJSAPITicketProvider) applyTo(y *options) {
	y.JSAPITicketProvider = x.x
}

//
//
//

type withJSAPITicketAgentConfigProvider struct {
	x ITokenProvider
}

func WithJSAPITicketAgentConfigProvider(provider ITokenProvider) CtorOption {
	return &withJSAPITicketAgentConfigProvider{x: provider}
}

var _ CtorOption = (*withJSAPITicketAgentConfigProvider)(nil)

func (x *withJSAPITicketAgentConfigProvider) applyTo(y *options) {
	y.JSAPITicketAgentConfigProvider = x.x
}

//

type withLogger struct {
	x func(format string, args ...any)
}

// WithLogger 设置日志回调函数
func WithLogger(logger func(format string, args ...any)) CtorOption {
	return &withLogger{x: logger}
}

var _ CtorOption = (*withLogger)(nil)

func (x *withLogger) applyTo(y *options) {
	y.Logger = x.x
}

//

type withAccessTokenPersistence struct {
	x *TokenPersistenceConfig
}

// WithAccessTokenPersistence 设置 access token 持久化配置
func WithAccessTokenPersistence(config *TokenPersistenceConfig) CtorOption {
	return &withAccessTokenPersistence{x: config}
}

var _ CtorOption = (*withAccessTokenPersistence)(nil)

func (x *withAccessTokenPersistence) applyTo(y *options) {
	if x.x != nil {
		cfg := *x.x
		cfg.TokenType = "access_token"
		y.AccessTokenPersistence = &cfg
	}
}

//

type withJSAPITicketPersistence struct {
	x *TokenPersistenceConfig
}

// WithJSAPITicketPersistence 设置 JSAPI ticket 持久化配置
func WithJSAPITicketPersistence(config *TokenPersistenceConfig) CtorOption {
	return &withJSAPITicketPersistence{x: config}
}

var _ CtorOption = (*withJSAPITicketPersistence)(nil)

func (x *withJSAPITicketPersistence) applyTo(y *options) {
	if x.x != nil {
		cfg := *x.x
		cfg.TokenType = "jsapi_ticket"
		y.JSAPITicketPersistence = &cfg
	}
}

//

type withJSAPITicketAgentConfigPersistence struct {
	x *TokenPersistenceConfig
}

// WithJSAPITicketAgentConfigPersistence 设置 JSAPI ticket agent config 持久化配置
func WithJSAPITicketAgentConfigPersistence(config *TokenPersistenceConfig) CtorOption {
	return &withJSAPITicketAgentConfigPersistence{x: config}
}

var _ CtorOption = (*withJSAPITicketAgentConfigPersistence)(nil)

func (x *withJSAPITicketAgentConfigPersistence) applyTo(y *options) {
	if x.x != nil {
		cfg := *x.x
		cfg.TokenType = "jsapi_ticket_agent_config"
		y.JSAPITicketAgentConfigPersistence = &cfg
	}
}

//

type withWebhookRateLimit struct {
	x *WebhookRateLimitConfig
}

// WithWebhookRateLimit 设置 Webhook 发送速率限制配置
func WithWebhookRateLimit(config *WebhookRateLimitConfig) CtorOption {
	return &withWebhookRateLimit{x: config}
}

var _ CtorOption = (*withWebhookRateLimit)(nil)

func (x *withWebhookRateLimit) applyTo(y *options) {
	y.WebhookRateLimit = x.x
}

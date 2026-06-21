package workwx

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// tokenCacheSchemaVersion 当前 token 缓存文件 schema 版本
	tokenCacheSchemaVersion = 1
	// defaultRenewalLeadTime 默认过期前 N 秒主动续期
	defaultRenewalLeadTime = 300
)

// TokenPersistenceEncryptionMode token 持久化加密模式
type TokenPersistenceEncryptionMode int

const (
	// TokenPersistenceEncryptionNone 明文存储
	TokenPersistenceEncryptionNone TokenPersistenceEncryptionMode = iota
	// TokenPersistenceEncryptionAES AES 加密存储
	TokenPersistenceEncryptionAES
)

// TokenPersistenceConfig token 持久化配置
type TokenPersistenceConfig struct {
	// CacheFilePath 缓存文件路径
	CacheFilePath string
	// EncryptionMode 加密模式
	EncryptionMode TokenPersistenceEncryptionMode
	// AESKey AES 加密密钥（32 bytes for AES-256），仅在 EncryptionMode 为 AES 时需要
	AESKey []byte
	// RenewalLeadTime 过期前多少秒主动后台续期，默认 300 秒
	RenewalLeadTime time.Duration
	// TokenType token 类型标识，用于区分不同类型的 token（access_token, jsapi_ticket 等）
	TokenType string
}

// persistedTokenCache 持久化的 token 缓存结构
type persistedTokenCache struct {
	SchemaVersion int       `json:"schema_version"`
	TokenType     string    `json:"token_type"`
	Token         string    `json:"token"`
	ExpiresAt     time.Time `json:"expires_at"`
	LastRefresh   time.Time `json:"last_refresh"`
}

// tokenPersistence token 持久化管理器
type tokenPersistence struct {
	config *TokenPersistenceConfig
	logger func(format string, args ...any)
	mutex  sync.Mutex
}

// newTokenPersistence 创建 token 持久化管理器
func newTokenPersistence(config *TokenPersistenceConfig, logger func(format string, args ...any)) *tokenPersistence {
	if logger == nil {
		logger = func(format string, args ...any) {}
	}
	if config.RenewalLeadTime <= 0 {
		config.RenewalLeadTime = defaultRenewalLeadTime * time.Second
	}
	return &tokenPersistence{
		config: config,
		logger: logger,
	}
}

// load 从磁盘加载 token
func (p *tokenPersistence) load() (*persistedTokenCache, error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	data, err := os.ReadFile(p.config.CacheFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		p.logger("failed to read token cache file: %v", err)
		return nil, err
	}

	if p.config.EncryptionMode == TokenPersistenceEncryptionAES {
		decrypted, err := p.decrypt(data)
		if err != nil {
			p.logger("failed to decrypt token cache: %v", err)
			return nil, err
		}
		data = decrypted
	}

	var cache persistedTokenCache
	if err := json.Unmarshal(data, &cache); err != nil {
		p.logger("failed to unmarshal token cache: %v", err)
		return nil, err
	}

	if cache.SchemaVersion != tokenCacheSchemaVersion {
		p.logger("token cache schema version mismatch: expected %d, got %d", tokenCacheSchemaVersion, cache.SchemaVersion)
		return nil, fmt.Errorf("schema version mismatch")
	}

	if p.config.TokenType != "" && cache.TokenType != p.config.TokenType {
		p.logger("token cache type mismatch: expected %s, got %s", p.config.TokenType, cache.TokenType)
		return nil, fmt.Errorf("token type mismatch")
	}

	if time.Now().After(cache.ExpiresAt) {
		p.logger("token cache expired")
		return nil, nil
	}

	return &cache, nil
}

// save 保存 token 到磁盘
func (p *tokenPersistence) save(token string, expiresIn time.Duration) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	now := time.Now()
	cache := persistedTokenCache{
		SchemaVersion: tokenCacheSchemaVersion,
		TokenType:     p.config.TokenType,
		Token:         token,
		ExpiresAt:     now.Add(expiresIn),
		LastRefresh:   now,
	}

	data, err := json.Marshal(cache)
	if err != nil {
		p.logger("failed to marshal token cache: %v", err)
		return err
	}

	if p.config.EncryptionMode == TokenPersistenceEncryptionAES {
		encrypted, err := p.encrypt(data)
		if err != nil {
			p.logger("failed to encrypt token cache: %v", err)
			return err
		}
		data = encrypted
	}

	dir := filepath.Dir(p.config.CacheFilePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		p.logger("failed to create cache directory: %v", err)
		return err
	}

	tmpPath := p.config.CacheFilePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		p.logger("failed to write token cache temp file: %v", err)
		return err
	}

	if err := os.Rename(tmpPath, p.config.CacheFilePath); err != nil {
		p.logger("failed to rename token cache file: %v", err)
		_ = os.Remove(tmpPath)
		return err
	}

	return nil
}

// encrypt AES 加密
func (p *tokenPersistence) encrypt(plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(p.config.AESKey)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)

	encoded := make([]byte, base64.StdEncoding.EncodedLen(len(ciphertext)))
	base64.StdEncoding.Encode(encoded, ciphertext)
	return encoded, nil
}

// decrypt AES 解密
func (p *tokenPersistence) decrypt(ciphertext []byte) ([]byte, error) {
	decoded := make([]byte, base64.StdEncoding.DecodedLen(len(ciphertext)))
	n, err := base64.StdEncoding.Decode(decoded, ciphertext)
	if err != nil {
		return nil, err
	}
	decoded = decoded[:n]

	block, err := aes.NewCipher(p.config.AESKey)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(decoded) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}

	nonce, ciphertextData := decoded[:nonceSize], decoded[nonceSize:]
	return gcm.Open(nil, nonce, ciphertextData, nil)
}

// delete 删除缓存文件
func (p *tokenPersistence) delete() error {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	err := os.Remove(p.config.CacheFilePath)
	if err != nil && !os.IsNotExist(err) {
		p.logger("failed to delete token cache file: %v", err)
		return err
	}
	return nil
}

// loadWithRetry 带重试的加载逻辑，失败一次后重试，再失败则回退
func (p *tokenPersistence) loadWithRetry() (*persistedTokenCache, error) {
	cache, err := p.load()
	if err == nil {
		return cache, nil
	}

	p.logger("first load attempt failed, retrying: %v", err)
	_ = p.delete()

	cache, err = p.load()
	if err != nil {
		p.logger("second load attempt failed, falling back to memory mode: %v", err)
		return nil, nil
	}

	return cache, nil
}

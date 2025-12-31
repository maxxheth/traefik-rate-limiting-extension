// Package traefik_metasync_ratelimit implements advanced rate limiting for Traefik
package traefik_metasync_ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
)

// Config holds the plugin configuration
type Config struct {
	// Rate limiting parameters
	Average int64 `json:"average,omitempty" yaml:"average,omitempty"`
	Burst   int64 `json:"burst,omitempty" yaml:"burst,omitempty"`
	Period  int64 `json:"period,omitempty" yaml:"period,omitempty"`

	// Redis configuration
	RedisAddress           string `json:"redisAddress,omitempty" yaml:"redisAddress,omitempty"`
	RedisPassword          string `json:"redisPassword,omitempty" yaml:"redisPassword,omitempty"`
	RedisDB                int    `json:"redisDB,omitempty" yaml:"redisDB,omitempty"`
	RedisConnectionTimeout int    `json:"redisConnectionTimeout,omitempty" yaml:"redisConnectionTimeout,omitempty"`

	// IP Whitelisting
	WhitelistIPs []string `json:"whitelistIPs,omitempty" yaml:"whitelistIPs,omitempty"`

	// Source criterion for rate limiting
	SourceCriterion *SourceCriterion `json:"sourceCriterion,omitempty" yaml:"sourceCriterion,omitempty"`
}

// SourceCriterion defines how to identify clients
type SourceCriterion struct {
	IPStrategy        *IPStrategy `json:"ipStrategy,omitempty" yaml:"ipStrategy,omitempty"`
	RequestHeaderName string      `json:"requestHeaderName,omitempty" yaml:"requestHeaderName,omitempty"`
	RequestHost       bool        `json:"requestHost,omitempty" yaml:"requestHost,omitempty"`
	Secure            bool        `json:"secure,omitempty" yaml:"secure,omitempty"` // Hash header values
}

// IPStrategy defines IP extraction strategy
type IPStrategy struct {
	Depth       int      `json:"depth,omitempty" yaml:"depth,omitempty"`
	ExcludedIPs []string `json:"excludedIPs,omitempty" yaml:"excludedIPs,omitempty"`
}

// CreateConfig creates the default plugin configuration
func CreateConfig() *Config {
	return &Config{
		Average:                100,
		Burst:                  200,
		Period:                 60,
		RedisDB:                0,
		RedisConnectionTimeout: 5,
		SourceCriterion: &SourceCriterion{
			IPStrategy: &IPStrategy{
				Depth: 1,
			},
			Secure: true,
		},
	}
}

// RateLimiter holds the plugin state
type RateLimiter struct {
	next            http.Handler
	name            string
	config          *Config
	redis           *redis.Client
	whitelistCIDRs  []*net.IPNet
	excludedIPCIDRs []*net.IPNet
}

// New creates a new RateLimiter plugin
func New(ctx context.Context, next http.Handler, config *Config, name string) (http.Handler, error) {
	if config.RedisAddress == "" {
		return nil, fmt.Errorf("redisAddress is required")
	}

	if config.Average <= 0 {
		return nil, fmt.Errorf("average must be greater than 0")
	}

	if config.Period <= 0 {
		config.Period = 1
	}

	if config.Burst <= 0 {
		config.Burst = config.Average * 2
	}

	// Initialize Redis client
	rdb := redis.NewClient(&redis.Options{
		Addr:         config.RedisAddress,
		Password:     config.RedisPassword,
		DB:           config.RedisDB,
		DialTimeout:  time.Duration(config.RedisConnectionTimeout) * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     50,
		MinIdleConns: 10,
	})

	// Test Redis connection
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis connection failed: %w", err)
	}

	rl := &RateLimiter{
		next:   next,
		name:   name,
		config: config,
		redis:  rdb,
	}

	// Parse whitelist IPs/CIDRs
	if err := rl.parseWhitelistIPs(); err != nil {
		return nil, fmt.Errorf("failed to parse whitelist IPs: %w", err)
	}

	// Parse excluded IPs/CIDRs
	if config.SourceCriterion != nil && config.SourceCriterion.IPStrategy != nil {
		if err := rl.parseExcludedIPs(); err != nil {
			return nil, fmt.Errorf("failed to parse excluded IPs: %w", err)
		}
	}

	return rl, nil
}

func (rl *RateLimiter) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	// Get client identifier
	clientID, err := rl.getClientID(req)
	if err != nil {
		http.Error(rw, "Failed to identify client", http.StatusInternalServerError)
		return
	}

	// Check whitelist
	if rl.isWhitelisted(req) {
		rl.next.ServeHTTP(rw, req)
		return
	}

	// Check rate limit
	allowed, remaining, resetTime, err := rl.checkRateLimit(ctx, clientID)
	if err != nil {
		// Log error but don't block request on Redis failure
		fmt.Printf("Rate limiter error: %v\n", err)
		rl.next.ServeHTTP(rw, req)
		return
	}

	// Set rate limit headers
	rw.Header().Set("X-RateLimit-Limit", strconv.FormatInt(rl.config.Average, 10))
	rw.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))
	rw.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetTime, 10))

	if !allowed {
		retryAfter := resetTime - time.Now().Unix()
		if retryAfter < 0 {
			retryAfter = 1
		}
		rw.Header().Set("Retry-After", strconv.FormatInt(retryAfter, 10))
		http.Error(rw, "Rate limit exceeded", http.StatusTooManyRequests)
		return
	}

	rl.next.ServeHTTP(rw, req)
}

// getClientID extracts the client identifier based on configuration
func (rl *RateLimiter) getClientID(req *http.Request) (string, error) {
	sc := rl.config.SourceCriterion

	// Use request header if specified
	if sc.RequestHeaderName != "" {
		headerValue := req.Header.Get(sc.RequestHeaderName)
		if headerValue != "" {
			// Hash the header value if secure mode is enabled
			if sc.Secure {
				return rl.hashValue(headerValue), nil
			}
			return headerValue, nil
		}
	}

	// Use request host if specified
	if sc.RequestHost {
		return req.Host, nil
	}

	// Default to IP-based identification
	ip := rl.extractIP(req)
	if ip == "" {
		return "", fmt.Errorf("could not extract client IP")
	}

	return ip, nil
}

// extractIP extracts the client IP based on IPStrategy configuration
func (rl *RateLimiter) extractIP(req *http.Request) string {
	strategy := rl.config.SourceCriterion.IPStrategy
	if strategy == nil {
		strategy = &IPStrategy{Depth: 1}
	}

	// Check X-Forwarded-For header with depth
	if xff := req.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")

		// Apply depth from the right (most recent proxy)
		depth := strategy.Depth
		if depth <= 0 {
			depth = 1
		}

		if depth <= len(ips) {
			ip := strings.TrimSpace(ips[len(ips)-depth])
			if !rl.isExcludedIP(ip) {
				return ip
			}
		}
	}

	// Check X-Real-IP header
	if xri := req.Header.Get("X-Real-IP"); xri != "" {
		if !rl.isExcludedIP(xri) {
			return xri
		}
	}

	// Fall back to RemoteAddr
	ip, _, _ := net.SplitHostPort(req.RemoteAddr)
	return ip
}

// isWhitelisted checks if the request is from a whitelisted IP
func (rl *RateLimiter) isWhitelisted(req *http.Request) bool {
	if len(rl.whitelistCIDRs) == 0 {
		return false
	}

	ip := rl.extractIP(req)
	if ip == "" {
		return false
	}

	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}

	for _, cidr := range rl.whitelistCIDRs {
		if cidr.Contains(parsedIP) {
			return true
		}
	}

	return false
}

// isExcludedIP checks if an IP should be excluded from consideration
func (rl *RateLimiter) isExcludedIP(ip string) bool {
	if len(rl.excludedIPCIDRs) == 0 {
		return false
	}

	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}

	for _, cidr := range rl.excludedIPCIDRs {
		if cidr.Contains(parsedIP) {
			return true
		}
	}

	return false
}

// parseWhitelistIPs parses whitelist IPs/CIDRs
func (rl *RateLimiter) parseWhitelistIPs() error {
	for _, ipStr := range rl.config.WhitelistIPs {
		// Check if it's a CIDR
		if strings.Contains(ipStr, "/") {
			_, cidr, err := net.ParseCIDR(ipStr)
			if err != nil {
				return fmt.Errorf("invalid CIDR %s: %w", ipStr, err)
			}
			rl.whitelistCIDRs = append(rl.whitelistCIDRs, cidr)
		} else {
			// Single IP - convert to /32 or /128 CIDR
			ip := net.ParseIP(ipStr)
			if ip == nil {
				return fmt.Errorf("invalid IP %s", ipStr)
			}

			var cidr *net.IPNet
			if ip.To4() != nil {
				_, cidr, _ = net.ParseCIDR(ipStr + "/32")
			} else {
				_, cidr, _ = net.ParseCIDR(ipStr + "/128")
			}
			rl.whitelistCIDRs = append(rl.whitelistCIDRs, cidr)
		}
	}
	return nil
}

// parseExcludedIPs parses excluded IPs/CIDRs
func (rl *RateLimiter) parseExcludedIPs() error {
	excludedIPs := rl.config.SourceCriterion.IPStrategy.ExcludedIPs

	for _, ipStr := range excludedIPs {
		if strings.Contains(ipStr, "/") {
			_, cidr, err := net.ParseCIDR(ipStr)
			if err != nil {
				return fmt.Errorf("invalid CIDR %s: %w", ipStr, err)
			}
			rl.excludedIPCIDRs = append(rl.excludedIPCIDRs, cidr)
		} else {
			ip := net.ParseIP(ipStr)
			if ip == nil {
				return fmt.Errorf("invalid IP %s", ipStr)
			}

			var cidr *net.IPNet
			if ip.To4() != nil {
				_, cidr, _ = net.ParseCIDR(ipStr + "/32")
			} else {
				_, cidr, _ = net.ParseCIDR(ipStr + "/128")
			}
			rl.excludedIPCIDRs = append(rl.excludedIPCIDRs, cidr)
		}
	}
	return nil
}

// hashValue creates a SHA-256 hash of a value
func (rl *RateLimiter) hashValue(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}

// checkRateLimit checks if the request should be rate limited using Redis
func (rl *RateLimiter) checkRateLimit(ctx context.Context, clientID string) (allowed bool, remaining int64, resetTime int64, err error) {
	key := fmt.Sprintf("ratelimit:%s:%s", rl.name, clientID)
	now := time.Now().Unix()

	// Lua script for atomic token bucket rate limiting
	script := `
		local key = KEYS[1]
		local now = tonumber(ARGV[1])
		local period = tonumber(ARGV[2])
		local average = tonumber(ARGV[3])
		local burst = tonumber(ARGV[4])
		
		-- Get current state
		local data = redis.call('HMGET', key, 'tokens', 'last_update')
		local tokens = tonumber(data[1]) or burst
		local last_update = tonumber(data[2]) or now
		
		-- Calculate token refill
		local elapsed = now - last_update
		local refill_rate = average / period
		local refill = elapsed * refill_rate
		tokens = math.min(burst, tokens + refill)
		
		-- Calculate reset time (when bucket will be full)
		local reset_time = now + math.ceil((burst - tokens) / refill_rate)
		
		-- Check if request is allowed
		if tokens >= 1 then
			tokens = tokens - 1
			redis.call('HMSET', key, 'tokens', tokens, 'last_update', now)
			
			-- Set TTL to prevent memory leaks
			local ttl = math.ceil((burst / refill_rate) * 2)
			redis.call('EXPIRE', key, ttl)
			
			return {1, math.floor(tokens), reset_time}
		else
			return {0, 0, reset_time}
		end
	`

	result, err := rl.redis.Eval(ctx, script, []string{key},
		now, rl.config.Period, rl.config.Average, rl.config.Burst).Result()

	if err != nil {
		return false, 0, 0, fmt.Errorf("redis eval error: %w", err)
	}

	resultSlice, ok := result.([]interface{})
	if !ok || len(resultSlice) != 3 {
		return false, 0, 0, fmt.Errorf("unexpected redis response format")
	}

	allowedInt, _ := resultSlice[0].(int64)
	remaining, _ = resultSlice[1].(int64)
	resetTime, _ = resultSlice[2].(int64)

	return allowedInt == 1, remaining, resetTime, nil
}

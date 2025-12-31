package traefik_metasync_ratelimit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Mock Redis for testing
type mockRedis struct {
	evalFunc func(ctx context.Context, script string, keys []string, args ...interface{}) *redis.Cmd
}

func TestCreateConfig(t *testing.T) {
	config := CreateConfig()

	assert.Equal(t, int64(100), config.Average)
	assert.Equal(t, int64(200), config.Burst)
	assert.Equal(t, int64(60), config.Period)
	assert.NotNil(t, config.SourceCriterion)
	assert.True(t, config.SourceCriterion.Secure)
}

func TestNew(t *testing.T) {
	tests := []struct {
		name        string
		config      *Config
		expectError bool
	}{
		{
			name: "valid config",
			config: &Config{
				Average:       100,
				Burst:         200,
				Period:        60,
				RedisAddress:  "localhost:6379",
				RedisPassword: "",
			},
			expectError: false,
		},
		{
			name: "missing redis address",
			config: &Config{
				Average: 100,
				Burst:   200,
				Period:  60,
			},
			expectError: true,
		},
		{
			name: "invalid average",
			config: &Config{
				Average:      0,
				Burst:        200,
				Period:       60,
				RedisAddress: "localhost:6379",
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			next := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {})

			_, err := New(ctx, next, tt.config, "test")

			if tt.expectError {
				assert.Error(t, err)
			} else {
				// Note: This will fail without a real Redis instance
				// In production, use testcontainers or mock Redis
				if err != nil {
					t.Skip("Skipping test - requires Redis")
				}
			}
		})
	}
}

func TestExtractIP(t *testing.T) {
	config := &Config{
		SourceCriterion: &SourceCriterion{
			IPStrategy: &IPStrategy{
				Depth: 1,
			},
		},
	}

	rl := &RateLimiter{
		config: config,
	}

	tests := []struct {
		name          string
		remoteAddr    string
		xForwardedFor string
		xRealIP       string
		expectedIP    string
	}{
		{
			name:       "remote addr only",
			remoteAddr: "192.168.1.100:12345",
			expectedIP: "192.168.1.100",
		},
		{
			name:          "x-forwarded-for single",
			remoteAddr:    "10.0.0.1:12345",
			xForwardedFor: "203.0.113.1",
			expectedIP:    "203.0.113.1",
		},
		{
			name:          "x-forwarded-for multiple depth 1",
			remoteAddr:    "10.0.0.1:12345",
			xForwardedFor: "203.0.113.1, 198.51.100.1, 192.0.2.1",
			expectedIP:    "192.0.2.1",
		},
		{
			name:       "x-real-ip",
			remoteAddr: "10.0.0.1:12345",
			xRealIP:    "203.0.113.1",
			expectedIP: "203.0.113.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://example.com", nil)
			req.RemoteAddr = tt.remoteAddr

			if tt.xForwardedFor != "" {
				req.Header.Set("X-Forwarded-For", tt.xForwardedFor)
			}

			if tt.xRealIP != "" {
				req.Header.Set("X-Real-IP", tt.xRealIP)
			}

			ip := rl.extractIP(req)
			assert.Equal(t, tt.expectedIP, ip)
		})
	}
}

func TestExtractIPWithDepth(t *testing.T) {
	tests := []struct {
		name          string
		depth         int
		xForwardedFor string
		expectedIP    string
	}{
		{
			name:          "depth 1",
			depth:         1,
			xForwardedFor: "203.0.113.1, 198.51.100.1, 192.0.2.1",
			expectedIP:    "192.0.2.1",
		},
		{
			name:          "depth 2",
			depth:         2,
			xForwardedFor: "203.0.113.1, 198.51.100.1, 192.0.2.1",
			expectedIP:    "198.51.100.1",
		},
		{
			name:          "depth 3",
			depth:         3,
			xForwardedFor: "203.0.113.1, 198.51.100.1, 192.0.2.1",
			expectedIP:    "203.0.113.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &Config{
				SourceCriterion: &SourceCriterion{
					IPStrategy: &IPStrategy{
						Depth: tt.depth,
					},
				},
			}

			rl := &RateLimiter{
				config: config,
			}

			req := httptest.NewRequest("GET", "http://example.com", nil)
			req.RemoteAddr = "10.0.0.1:12345"
			req.Header.Set("X-Forwarded-For", tt.xForwardedFor)

			ip := rl.extractIP(req)
			assert.Equal(t, tt.expectedIP, ip)
		})
	}
}

func TestParseWhitelistIPs(t *testing.T) {
	tests := []struct {
		name         string
		whitelistIPs []string
		expectError  bool
		expectedLen  int
	}{
		{
			name:         "single IP",
			whitelistIPs: []string{"192.168.1.100"},
			expectError:  false,
			expectedLen:  1,
		},
		{
			name:         "CIDR notation",
			whitelistIPs: []string{"192.168.1.0/24"},
			expectError:  false,
			expectedLen:  1,
		},
		{
			name:         "mixed IP and CIDR",
			whitelistIPs: []string{"192.168.1.100", "10.0.0.0/8"},
			expectError:  false,
			expectedLen:  2,
		},
		{
			name:         "invalid IP",
			whitelistIPs: []string{"invalid"},
			expectError:  true,
		},
		{
			name:         "invalid CIDR",
			whitelistIPs: []string{"192.168.1.0/99"},
			expectError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &Config{
				WhitelistIPs: tt.whitelistIPs,
			}

			rl := &RateLimiter{
				config: config,
			}

			err := rl.parseWhitelistIPs()

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Len(t, rl.whitelistCIDRs, tt.expectedLen)
			}
		})
	}
}

func TestIsWhitelisted(t *testing.T) {
	config := &Config{
		WhitelistIPs: []string{"192.168.1.100", "10.0.0.0/8"},
		SourceCriterion: &SourceCriterion{
			IPStrategy: &IPStrategy{
				Depth: 1,
			},
		},
	}

	rl := &RateLimiter{
		config: config,
	}

	err := rl.parseWhitelistIPs()
	require.NoError(t, err)

	tests := []struct {
		name        string
		ip          string
		whitelisted bool
	}{
		{
			name:        "exact match",
			ip:          "192.168.1.100",
			whitelisted: true,
		},
		{
			name:        "CIDR match",
			ip:          "10.0.5.100",
			whitelisted: true,
		},
		{
			name:        "no match",
			ip:          "203.0.113.1",
			whitelisted: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://example.com", nil)
			req.RemoteAddr = tt.ip + ":12345"

			result := rl.isWhitelisted(req)
			assert.Equal(t, tt.whitelisted, result)
		})
	}
}

func TestHashValue(t *testing.T) {
	rl := &RateLimiter{}

	hash1 := rl.hashValue("test-api-key-123")
	hash2 := rl.hashValue("test-api-key-123")
	hash3 := rl.hashValue("different-key")

	// Same input should produce same hash
	assert.Equal(t, hash1, hash2)

	// Different input should produce different hash
	assert.NotEqual(t, hash1, hash3)

	// Hash should be 64 characters (SHA-256 hex)
	assert.Len(t, hash1, 64)
}

func TestGetClientIDWithHeader(t *testing.T) {
	config := &Config{
		SourceCriterion: &SourceCriterion{
			RequestHeaderName: "X-API-Key",
			Secure:            true,
		},
	}

	rl := &RateLimiter{
		config: config,
	}

	req := httptest.NewRequest("GET", "http://example.com", nil)
	req.Header.Set("X-API-Key", "test-key-123")

	clientID, err := rl.getClientID(req)
	require.NoError(t, err)

	// Should be hashed
	assert.Len(t, clientID, 64)
	assert.NotEqual(t, "test-key-123", clientID)
}

func TestGetClientIDWithHeaderNoHash(t *testing.T) {
	config := &Config{
		SourceCriterion: &SourceCriterion{
			RequestHeaderName: "X-API-Key",
			Secure:            false,
		},
	}

	rl := &RateLimiter{
		config: config,
	}

	req := httptest.NewRequest("GET", "http://example.com", nil)
	req.Header.Set("X-API-Key", "test-key-123")

	clientID, err := rl.getClientID(req)
	require.NoError(t, err)

	// Should NOT be hashed
	assert.Equal(t, "test-key-123", clientID)
}

func TestGetClientIDWithHost(t *testing.T) {
	config := &Config{
		SourceCriterion: &SourceCriterion{
			RequestHost: true,
		},
	}

	rl := &RateLimiter{
		config: config,
	}

	req := httptest.NewRequest("GET", "http://example.com", nil)
	req.Host = "example.com"

	clientID, err := rl.getClientID(req)
	require.NoError(t, err)
	assert.Equal(t, "example.com", clientID)
}

// Benchmark tests
func BenchmarkExtractIP(b *testing.B) {
	config := &Config{
		SourceCriterion: &SourceCriterion{
			IPStrategy: &IPStrategy{
				Depth: 1,
			},
		},
	}

	rl := &RateLimiter{
		config: config,
	}

	req := httptest.NewRequest("GET", "http://example.com", nil)
	req.RemoteAddr = "192.168.1.100:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.1")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = rl.extractIP(req)
	}
}

func BenchmarkHashValue(b *testing.B) {
	rl := &RateLimiter{}
	value := "test-api-key-12345678"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = rl.hashValue(value)
	}
}

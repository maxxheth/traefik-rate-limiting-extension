# MetaSync-Specific Rate Limiting Configuration Guide

This guide explains how to configure the Traefik rate limiting plugin specifically for MetaSync/Search Atlas SEO plugin endpoints.

## Overview

The MetaSync WordPress plugin has several distinct API endpoints and operations, each with different resource requirements. This configuration provides **granular rate limiting** for each type of operation.

## MetaSync Endpoint Categories

### 1. REST API Endpoints (`/wp-json/metasync/v1/*`)

**Characteristics:**
- General API operations
- Medium resource usage
- Most common endpoint type

**Recommended Limits:**
- Average: 30 req/min
- Burst: 60 requests

**Configuration:**
```yaml
metasync-api-strict:
  plugin:
    metasyncRatelimit:
      average: 30
      burst: 60
      period: 60
      redisAddress: "redis:6379"
```

**Applies to:**
- `/wp-json/metasync/v1/posts`
- `/wp-json/metasync/v1/pages`
- `/wp-json/metasync/v1/settings`
- `/wp-json/metasync/v1/sync`

---

### 2. Search Atlas API (`/wp-json/searchatlas/*`)

**Characteristics:**
- External API calls to Search Atlas services
- Can be resource-intensive
- May involve AI processing

**Recommended Limits:**
- Average: 50 req/min
- Burst: 100 requests

**Configuration:**
```yaml
searchatlas-api:
  plugin:
    metasyncRatelimit:
      average: 50
      burst: 100
      period: 60
```

**Applies to:**
- `/wp-json/searchatlas/ai/generate`
- `/wp-json/searchatlas/seo/analyze`

---

### 3. OTTO AI Features (`/wp-json/metasync/v1/otto/*`)

**Characteristics:**
- AI-powered content generation
- High resource usage
- Longer processing times

**Recommended Limits:**
- Average: 100 req/min (more lenient due to async processing)
- Burst: 200 requests

**Configuration:**
```yaml
otto-api:
  plugin:
    metasyncRatelimit:
      average: 100
      burst: 200
      period: 60
```

**Applies to:**
- `/wp-json/metasync/v1/otto/generate`
- `/wp-json/metasync/v1/otto/optimize`
- `/wp-json/metasync/v1/otto/analyze`

---

### 4. Bulk Operations (`/wp-json/metasync/v1/bulk/*`)

**Characteristics:**
- Updates multiple posts/pages at once
- **VERY resource-intensive**
- Can lock database tables

**Recommended Limits:**
- Average: 10 req/min (very strict)
- Burst: 20 requests

**Configuration:**
```yaml
metasync-bulk:
  plugin:
    metasyncRatelimit:
      average: 10
      burst: 20
      period: 60
```

**Applies to:**
- `/wp-json/metasync/v1/bulk/update-meta`
- `/wp-json/metasync/v1/bulk/sync`
- `admin-ajax.php?action=metasync_bulk_update`

---

### 5. External Import (`/wp-json/metasync/v1/import/*`)

**Characteristics:**
- Imports data from other SEO plugins (Yoast, Rank Math, etc.)
- Database-heavy operations
- Should be infrequent

**Recommended Limits:**
- Average: 5 req/min (extremely strict)
- Burst: 10 requests

**Configuration:**
```yaml
metasync-import:
  plugin:
    metasyncRatelimit:
      average: 5
      burst: 10
      period: 60
```

**Applies to:**
- `/wp-json/metasync/v1/import/yoast`
- `/wp-json/metasync/v1/import/rankmath`
- `admin-ajax.php?action=metasync_import`

---

### 6. Sync History (`/wp-json/metasync/v1/history/*`)

**Characteristics:**
- Read-only operations
- Database queries
- Moderate resource usage

**Recommended Limits:**
- Average: 50 req/min
- Burst: 100 requests

**Configuration:**
```yaml
metasync-history:
  plugin:
    metasyncRatelimit:
      average: 50
      burst: 100
      period: 60
```

**Applies to:**
- `/wp-json/metasync/v1/history/list`
- `/wp-json/metasync/v1/sync-history/view`

---

### 7. Schema Markup (`/wp-json/metasync/v1/schema/*`)

**Characteristics:**
- JSON-LD generation
- Moderate resource usage
- Frequent updates

**Recommended Limits:**
- Average: 30 req/min
- Burst: 60 requests

**Configuration:**
```yaml
metasync-schema:
  plugin:
    metasyncRatelimit:
      average: 30
      burst: 60
      period: 60
```

**Applies to:**
- `/wp-json/metasync/v1/schema/generate`
- `/wp-json/metasync/v1/schema/validate`
- `admin-ajax.php?action=metasync_schema`

---

## Complete Configuration

### File: `traefik/dynamic/metasync-specific.yml`

This file contains all the middleware and router configurations for MetaSync-specific rate limiting. It's already set up in your installation.

### Router Priority

Routers are evaluated by priority (highest first):

| Priority | Router | Endpoint Pattern |
|----------|--------|------------------|
| 103 | metasync-import-ops | Import operations |
| 102 | metasync-bulk-ops | Bulk operations |
| 101 | otto-endpoints | OTTO AI |
| 100 | metasync-api-v1 | General API |
| 99 | searchatlas-api | Search Atlas |
| 98 | metasync-history | Sync history |
| 97 | metasync-schema | Schema markup |
| 96 | metasync-ajax | AJAX catch-all |

**Why priority matters:**
- Higher priority routes match first
- Prevents general rules from catching specific endpoints
- Example: `/wp-json/metasync/v1/otto/generate` matches `otto-endpoints` (101) before `metasync-api-v1` (100)

---

## Detecting MetaSync Requests

### Method 1: URL Path Matching (Recommended)

```yaml
rule: "PathPrefix(`/wp-json/metasync/v1/`)"
```

**Matches:**
- `/wp-json/metasync/v1/posts`
- `/wp-json/metasync/v1/otto/generate`
- `/wp-json/metasync/v1/bulk/update`

### Method 2: AJAX Action Matching

```yaml
rule: "Path(`/wp-admin/admin-ajax.php`) && Query(`action=metasync_bulk_update`)"
```

**Matches:**
- `/wp-admin/admin-ajax.php?action=metasync_bulk_update`
- `/wp-admin/admin-ajax.php?action=metasync_import`

### Method 3: Wildcard AJAX Actions

```yaml
rule: "Path(`/wp-admin/admin-ajax.php`) && (Query(`action=metasync_*`) || Query(`action=searchatlas_*`))"
```

**Matches:**
- Any AJAX action starting with `metasync_` or `searchatlas_`

### Method 4: Header-Based Detection (Advanced)

If MetaSync sends custom headers:

```yaml
metasync-header-based:
  plugin:
    metasyncRatelimit:
      average: 50
      burst: 100
      period: 60
      redisAddress: "redis:6379"
      sourceCriterion:
        requestHeaderName: "X-MetaSync-Client-ID"
        secure: true  # Hash the client ID
```

**Router:**
```yaml
rule: "HeadersRegexp(`User-Agent`, `.*MetaSync.*`) || Header(`X-MetaSync-Version`, `*`)"
```

---

## Whitelisting Internal Calls

MetaSync may make internal API calls (server-to-server). Whitelist your server's IP:

```yaml
metasync-api-strict:
  plugin:
    metasyncRatelimit:
      average: 30
      burst: 60
      period: 60
      redisAddress: "redis:6379"
      
      # Whitelist server's own IP
      whitelistIPs:
        - "127.0.0.1/32"       # Localhost
        - "::1/128"            # IPv6 localhost
        - "10.0.0.0/8"         # Docker internal network
        - "172.16.0.0/12"      # Docker bridge network
        - "192.168.1.100"      # Your server's public IP
```

---

## Testing MetaSync Rate Limiting

### Test General API

```bash
# Should allow 30 requests, then rate limit
for i in {1..35}; do
  curl -s -o /dev/null -w "%{http_code}\n" \
    http://localhost/wp-json/metasync/v1/posts
  sleep 1
done
```

### Test Bulk Operations

```bash
# Should allow only 10 requests per minute
for i in {1..15}; do
  curl -s -o /dev/null -w "%{http_code}\n" \
    -X POST \
    http://localhost/wp-json/metasync/v1/bulk/update-meta
  sleep 5
done
```

### Test OTTO AI

```bash
# Should allow 100 requests per minute
for i in {1..110}; do
  curl -s -o /dev/null -w "%{http_code}\n" \
    http://localhost/wp-json/metasync/v1/otto/generate
  sleep 0.5
done
```

### Test AJAX Actions

```bash
# Test MetaSync AJAX
curl -s -o /dev/null -w "%{http_code}\n" \
  "http://localhost/wp-admin/admin-ajax.php?action=metasync_bulk_update"
```

---

## Monitoring MetaSync Traffic

### View Rate Limit Keys in Redis

```bash
# Connect to Redis
docker-compose exec redis redis-cli -a changeme

# List all MetaSync rate limit keys
KEYS ratelimit:metasync-*

# Check specific endpoint
HGETALL ratelimit:metasync-api-strict:192.168.1.100

# View TTL
TTL ratelimit:metasync-bulk:192.168.1.100
```

### Traefik Logs

```bash
# Watch for MetaSync rate limits
docker-compose logs -f traefik | grep -E "(metasync|searchatlas)" | grep "429"

# Count rate limited requests by endpoint
docker-compose logs traefik | grep "metasync" | grep "429" | \
  awk '{print $NF}' | sort | uniq -c
```

### Prometheus Metrics

If using Traefik metrics:

```promql
# Rate limit rejections by MetaSync endpoint
sum by (service) (
  rate(traefik_service_requests_total{code="429",service=~".*metasync.*"}[5m])
)

# Top rate-limited IPs for MetaSync
topk(10,
  sum by (client_ip) (
    rate(traefik_service_requests_total{code="429",service=~".*metasync.*"}[5m])
  )
)
```

---

## Tuning Recommendations

### Low Traffic Site (< 1K visitors/day)

```yaml
metasync-api-strict:
  average: 50   # More lenient
  burst: 100
  period: 60
```

### Medium Traffic Site (1K-10K visitors/day)

```yaml
metasync-api-strict:
  average: 30   # Default
  burst: 60
  period: 60
```

### High Traffic Site (> 10K visitors/day)

```yaml
metasync-api-strict:
  average: 20   # Stricter
  burst: 40
  period: 60
  
  # Use separate Redis DB per endpoint
  redisDB: 0
```

### Multi-Server Setup

```yaml
metasync-api-strict:
  average: 30
  burst: 60
  period: 60
  
  # Use Redis Sentinel or Cluster
  redisAddress: "redis-sentinel:26379"
  redisPassword: "${REDIS_PASSWORD}"
```

---

## Common Issues

### Issue 1: Admin Can't Use Bulk Operations

**Symptom:** Admin gets 429 errors when using bulk update

**Solution:** Whitelist admin IP

```yaml
metasync-bulk:
  whitelistIPs:
    - "203.0.113.100"  # Admin's IP
```

### Issue 2: Internal Calls Rate Limited

**Symptom:** Server-to-server calls are blocked

**Solution:** Whitelist internal network

```yaml
whitelistIPs:
  - "10.0.0.0/8"
  - "172.16.0.0/12"
```

### Issue 3: OTTO AI Too Slow

**Symptom:** OTTO requests timing out

**Solution:** Increase limits or use queue

```yaml
otto-api:
  average: 200  # Double the limit
  burst: 400
```

Or implement async processing in MetaSync plugin.

---

## Advanced: Per-User Rate Limiting

If MetaSync sends user information in headers:

```yaml
metasync-per-user:
  plugin:
    metasyncRatelimit:
      average: 100
      burst: 200
      period: 60
      redisAddress: "redis:6379"
      
      # Rate limit by WordPress user ID
      sourceCriterion:
        requestHeaderName: "X-WP-User-ID"
        secure: false  # User IDs are not sensitive
```

**Router:**
```yaml
rule: "PathPrefix(`/wp-json/metasync/`) && HeadersRegexp(`X-WP-User-ID`, `[0-9]+`)"
```

---

## Integration with Existing PHP Rate Limiter

If you're migrating from `metasync-rate-limiter.php`:

1. **Keep PHP limiter active** during testing
2. **Monitor both** for 1 week
3. **Compare results**:
   ```bash
   # Traefik rate limits
   docker-compose logs traefik | grep "429" | wc -l
   
   # PHP rate limits (check WordPress error log)
   grep "rate limit" /var/www/html/wp-content/debug.log | wc -l
   ```
4. **Remove PHP limiter** once confident

---

## Next Steps

1. **Deploy configuration**: `docker-compose up -d`
2. **Test each endpoint**: Use test scripts above
3. **Monitor for 1 week**: Check Redis keys and Traefik logs
4. **Tune limits**: Adjust based on real traffic
5. **Document changes**: Update your runbook

## Support

For MetaSync-specific issues:
- MetaSync Docs: https://searchatlas.com/docs/
- Plugin Support: support@searchatlas.com

For rate limiting issues:
- Check `docker-compose logs traefik`
- Review Redis keys: `redis-cli KEYS "ratelimit:*"`
- Open GitHub issue with logs

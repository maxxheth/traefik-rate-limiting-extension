# MetaSync Rate Limiting Quick Reference

## Rate Limits by Endpoint

| Endpoint | Limit | Burst | Use Case |
|----------|-------|-------|----------|
| `/wp-json/metasync/v1/*` | 30/min | 60 | General API |
| `/wp-json/searchatlas/*` | 50/min | 100 | Search Atlas API |
| `/wp-json/metasync/v1/otto/*` | 100/min | 200 | OTTO AI |
| `/wp-json/metasync/v1/bulk/*` | 10/min | 20 | Bulk operations |
| `/wp-json/metasync/v1/import/*` | 5/min | 10 | Data import |
| `/wp-json/metasync/v1/history/*` | 50/min | 100 | Sync history |
| `/wp-json/metasync/v1/schema/*` | 30/min | 60 | Schema markup |
| `admin-ajax.php?action=metasync_*` | 30/min | 60 | AJAX actions |

## Quick Commands

```bash
# Start services
docker-compose up -d

# Test MetaSync endpoints
./test-metasync.sh

# View statistics
make metasync-stats

# Watch rate limit events
docker-compose logs -f traefik | grep -E "(metasync|searchatlas)" | grep "429"

# Check Redis keys
docker-compose exec redis redis-cli -a changeme KEYS "ratelimit:metasync-*"

# View specific key
docker-compose exec redis redis-cli -a changeme HGETALL "ratelimit:metasync-api-strict:192.168.1.100"
```

## Configuration Files

- **Main config**: `traefik/dynamic/metasync-specific.yml`
- **Plugin code**: `ratelimit.go`
- **Tests**: `test-metasync.sh`
- **Guide**: `METASYNC-GUIDE.md`

## Whitelist Your IP

Edit `traefik/dynamic/metasync-specific.yml`:

```yaml
metasync-api-strict:
  plugin:
    metasyncRatelimit:
      whitelistIPs:
        - "YOUR.IP.ADDRESS.HERE"
```

Then restart: `docker-compose restart traefik`

## Adjust Limits

Edit the `average` and `burst` values in `metasync-specific.yml`:

```yaml
metasync-bulk:
  plugin:
    metasyncRatelimit:
      average: 20   # Change from 10 to 20
      burst: 40     # Change from 20 to 40
```

Changes apply automatically (file watching enabled).

## Troubleshooting

**Rate limiting not working?**
```bash
# Check Traefik logs
docker-compose logs traefik | grep -i plugin

# Verify Redis connection
docker-compose exec traefik ping redis

# Check middleware is applied
curl -I http://localhost/wp-json/metasync/v1/posts | grep -i ratelimit
```

**Getting 429 errors as admin?**
```bash
# Add your IP to whitelist
# Get your IP:
curl ifconfig.me

# Then add to metasync-specific.yml whitelistIPs
```

## Response Headers

```
X-RateLimit-Limit: 30
X-RateLimit-Remaining: 25
X-RateLimit-Reset: 1704067200
Retry-After: 30
```

## Support

- Full Guide: `METASYNC-GUIDE.md`
- Plugin README: `README.md`
- MetaSync Docs: https://searchatlas.com/docs/

#!/bin/bash

# Test script for MetaSync-specific rate limiting
# Tests each MetaSync endpoint with its configured limits

set -e

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
BASE_URL="${1:-http://localhost}"
VERBOSE="${VERBOSE:-false}"

echo -e "${BLUE}╔════════════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║  MetaSync Rate Limiting Test Suite                    ║${NC}"
echo -e "${BLUE}╚════════════════════════════════════════════════════════╝${NC}"
echo ""
echo "Testing against: $BASE_URL"
echo ""

# Function to test endpoint
test_metasync_endpoint() {
    local name="$1"
    local path="$2"
    local limit="$3"
    local test_count="$4"
    local method="${5:-GET}"
    
    echo -e "${YELLOW}Testing: $name${NC}"
    echo "  Path: $path"
    echo "  Limit: $limit"
    echo "  Method: $method"
    echo "  Sending $test_count requests..."
    
    local success_count=0
    local ratelimit_count=0
    local first_ratelimit=0
    
    for i in $(seq 1 $test_count); do
        if [ "$method" = "POST" ]; then
            status=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL$path" 2>/dev/null || echo "000")
        else
            status=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL$path" 2>/dev/null || echo "000")
        fi
        
        if [ "$status" = "200" ] || [ "$status" = "404" ] || [ "$status" = "401" ]; then
            ((success_count++))
            if [ "$VERBOSE" = "true" ]; then
                echo -e "  Request $i: ${GREEN}$status ✓${NC}"
            fi
        elif [ "$status" = "429" ]; then
            ((ratelimit_count++))
            if [ $first_ratelimit -eq 0 ]; then
                first_ratelimit=$i
            fi
            if [ "$VERBOSE" = "true" ]; then
                echo -e "  Request $i: ${RED}$status ⛔ RATE LIMITED${NC}"
            fi
        else
            if [ "$VERBOSE" = "true" ]; then
                echo -e "  Request $i: ${YELLOW}$status ⚠${NC}"
            fi
        fi
        
        sleep 0.5
    done
    
    echo -e "  Results: ${GREEN}$success_count passed${NC}, ${RED}$ratelimit_count rate limited${NC}"
    
    if [ $ratelimit_count -gt 0 ]; then
        echo -e "  ${GREEN}✓ Rate limiting is working! First limit at request #$first_ratelimit${NC}"
    else
        echo -e "  ${YELLOW}⚠ No rate limiting detected (limit may be too high or endpoint not configured)${NC}"
    fi
    
    echo ""
}

# ============================================
# Test MetaSync REST API Endpoints
# ============================================

echo -e "${BLUE}═══ MetaSync REST API Tests ═══${NC}"
echo ""

# General API (30 req/min = ~0.5 req/s)
test_metasync_endpoint \
    "MetaSync General API" \
    "/wp-json/metasync/v1/posts" \
    "30 req/min" \
    35 \
    "GET"

# OTTO AI (100 req/min)
test_metasync_endpoint \
    "OTTO AI Endpoints" \
    "/wp-json/metasync/v1/otto/generate" \
    "100 req/min" \
    110 \
    "POST"

# Bulk Operations (10 req/min - very strict)
test_metasync_endpoint \
    "Bulk Update Operations" \
    "/wp-json/metasync/v1/bulk/update-meta" \
    "10 req/min" \
    15 \
    "POST"

# Import Operations (5 req/min - extremely strict)
test_metasync_endpoint \
    "External Import" \
    "/wp-json/metasync/v1/import/yoast" \
    "5 req/min" \
    10 \
    "POST"

# Sync History (50 req/min)
test_metasync_endpoint \
    "Sync History" \
    "/wp-json/metasync/v1/history/list" \
    "50 req/min" \
    60 \
    "GET"

# Schema Markup (30 req/min)
test_metasync_endpoint \
    "Schema Markup" \
    "/wp-json/metasync/v1/schema/generate" \
    "30 req/min" \
    35 \
    "POST"

# ============================================
# Test Search Atlas API
# ============================================

echo -e "${BLUE}═══ Search Atlas API Tests ═══${NC}"
echo ""

test_metasync_endpoint \
    "Search Atlas API" \
    "/wp-json/searchatlas/seo/analyze" \
    "50 req/min" \
    60 \
    "POST"

# ============================================
# Test AJAX Endpoints
# ============================================

echo -e "${BLUE}═══ AJAX Endpoint Tests ═══${NC}"
echo ""

test_metasync_endpoint \
    "MetaSync Bulk AJAX" \
    "/wp-admin/admin-ajax.php?action=metasync_bulk_update" \
    "10 req/min" \
    15 \
    "POST"

test_metasync_endpoint \
    "MetaSync Import AJAX" \
    "/wp-admin/admin-ajax.php?action=metasync_import" \
    "5 req/min" \
    10 \
    "POST"

test_metasync_endpoint \
    "MetaSync Schema AJAX" \
    "/wp-admin/admin-ajax.php?action=metasync_schema" \
    "30 req/min" \
    35 \
    "POST"

# ============================================
# Summary
# ============================================

echo -e "${GREEN}╔════════════════════════════════════════════════════════╗${NC}"
echo -e "${GREEN}║  Test Suite Complete                                   ║${NC}"
echo -e "${GREEN}╚════════════════════════════════════════════════════════╝${NC}"
echo ""
echo "To view detailed logs:"
echo "  docker-compose logs -f traefik | grep -E '(metasync|searchatlas)'"
echo ""
echo "To check Redis keys:"
echo "  docker-compose exec redis redis-cli -a changeme KEYS 'ratelimit:metasync-*'"
echo ""
echo "To view rate limit stats:"
echo "  docker-compose exec redis redis-cli -a changeme"
echo "  > HGETALL ratelimit:metasync-api-strict:192.168.1.100"
echo ""

.PHONY: help test bench build vendor clean docker-up docker-down docker-logs redis-cli

help:
	@echo "Traefik MetaSync Rate Limiting Plugin - Available Commands:"
	@echo ""
	@echo "  make test          - Run unit tests"
	@echo "  make bench         - Run benchmarks"
	@echo "  make build         - Build the plugin"
	@echo "  make vendor        - Vendor dependencies"
	@echo "  make clean         - Clean build artifacts"
	@echo "  make docker-up     - Start test environment"
	@echo "  make docker-down   - Stop test environment"
	@echo "  make docker-logs   - View Traefik logs"
	@echo "  make redis-cli     - Connect to Redis CLI"
	@echo "  make test-ratelimit - Test rate limiting"
	@echo ""

# Run tests
test:
	@echo "Running tests..."
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

# Run benchmarks
bench:
	@echo "Running benchmarks..."
	go test -bench=. -benchmem -benchtime=5s

# Build
build:
	@echo "Building plugin..."
	go build -v ./...

# Vendor dependencies
vendor:
	@echo "Vendoring dependencies..."
	go mod download
	go mod vendor
	@echo "✅ Dependencies vendored"

# Clean
clean:
	@echo "Cleaning..."
	rm -f coverage.out coverage.html
	rm -rf vendor/
	go clean

# Docker commands
docker-up:
	@echo "Starting test environment..."
	docker-compose up -d
	@echo "✅ Services started"
	@echo "Traefik Dashboard: http://localhost:8080"
	@echo "WordPress: http://localhost"

docker-down:
	@echo "Stopping services..."
	docker-compose down
	@echo "✅ Services stopped"

docker-logs:
	docker-compose logs -f traefik

redis-cli:
	@docker-compose exec redis redis-cli -a changeme

# Test rate limiting
test-ratelimit:
	@echo "Testing rate limiting (30 req/min limit)..."
	@echo "Sending 35 requests..."
	@for i in $$(seq 1 35); do \
		status=$$(curl -s -o /dev/null -w "%{http_code}" http://localhost/ 2>/dev/null); \
		if [ "$$status" = "429" ]; then \
			echo "Request $$i: $$status ⛔ RATE LIMITED"; \
		else \
			echo "Request $$i: $$status ✅"; \
		fi; \
		sleep 1; \
	done

# Test MetaSync-specific endpoints
test-metasync:
	@echo "Running MetaSync-specific rate limit tests..."
	@./test-metasync.sh

# View MetaSync rate limit statistics
metasync-stats:
	@echo "MetaSync Rate Limit Statistics:"
	@echo ""
	@echo "Active rate limit keys:"
	@docker-compose exec -T redis redis-cli -a changeme KEYS "ratelimit:metasync-*" 2>/dev/null | wc -l
	@echo ""
	@echo "Recent rate limited requests:"
	@docker-compose logs --tail=100 traefik 2>/dev/null | grep -E "(metasync|searchatlas)" | grep "429" | tail -10
	@echo ""
	@echo "Top rate-limited MetaSync endpoints:"
	@docker-compose logs traefik 2>/dev/null | grep -E "(metasync|searchatlas)" | grep "429" | \
		awk '{for(i=1;i<=NF;i++) if($$i ~ /metasync|searchatlas/) print $$i}' | sort | uniq -c | sort -rn | head -5

# Lint
lint:
	@echo "Running linters..."
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint not installed. Run: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"; exit 1; }
	golangci-lint run

# Format code
fmt:
	@echo "Formatting code..."
	go fmt ./...
	@echo "✅ Code formatted"

# Check for security issues
sec:
	@echo "Running security scan..."
	@command -v gosec >/dev/null 2>&1 || { echo "gosec not installed. Run: go install github.com/securego/gosec/v2/cmd/gosec@latest"; exit 1; }
	gosec ./...

# Generate mocks (if using mockery)
mocks:
	@echo "Generating mocks..."
	@command -v mockery >/dev/null 2>&1 || { echo "mockery not installed. Run: go install github.com/vektra/mockery/v2@latest"; exit 1; }
	mockery --all --output ./mocks

# Full CI pipeline
ci: fmt lint test
	@echo "✅ CI pipeline complete"

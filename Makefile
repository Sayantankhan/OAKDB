.PHONY: all build test test-unit test-int test-race bench coverage lint fmt clean help

# Variables
BINARY_NAME=oakdb
GO=go
GOFLAGS=-v
COVERAGE_FILE=coverage.out
COVERAGE_HTML=coverage.html

# Default target
all: fmt lint test build

# Build the binary
build:
	@echo "🔨 Building $(BINARY_NAME)..."
	$(GO) build $(GOFLAGS) -o $(BINARY_NAME) ./cmd/oakdb

# Run all tests
test:
	@echo "🧪 Running all tests..."
	$(GO) test $(GOFLAGS) ./...

# Run only unit tests
test-unit:
	@echo "🧪 Running unit tests..."
	$(GO) test $(GOFLAGS) -short ./...

# Run integration tests
test-int:
	@echo "🧪 Running integration tests..."
	$(GO) test $(GOFLAGS) -run Integration ./...

# Run tests with race detector
test-race:
	@echo "🧪 Running tests with race detector..."
	$(GO) test -race ./...

# Run tests with verbose output
test-verbose:
	@echo "🧪 Running tests (verbose)..."
	$(GO) test -v ./...

# Run benchmarks
bench:
	@echo "⚡ Running benchmarks..."
	$(GO) test -bench=. -benchmem -benchtime=10000x ./...

# Generate coverage report
coverage:
	@echo "📊 Generating coverage report..."
	$(GO) test -coverprofile=$(COVERAGE_FILE) ./...
	$(GO) tool cover -html=$(COVERAGE_FILE) -o $(COVERAGE_HTML)
	@echo "Coverage report: $(COVERAGE_HTML)"

# Run linter (requires golangci-lint)
lint:
	@echo "🔍 Running linter..."
	@which golangci-lint > /dev/null || (echo "golangci-lint not found. Install from https://golangci-lint.run/usage/install/" && exit 1)
	golangci-lint run ./...

# Format code
fmt:
	@echo "✨ Formatting code..."
	$(GO) fmt ./...

# Clean build artifacts
clean:
	@echo "🧹 Cleaning..."
	rm -f $(BINARY_NAME)
	rm -f $(COVERAGE_FILE) $(COVERAGE_HTML)
	$(GO) clean

# CPU profiling
prof-cpu:
	@echo "📈 Running CPU profiling..."
	$(GO) test -cpuprofile=cpu.prof -bench=. ./benchmarks/...
	$(GO) tool pprof cpu.prof

# Memory profiling
prof-mem:
	@echo "📈 Running memory profiling..."
	$(GO) test -memprofile=mem.prof -bench=. ./benchmarks/...
	$(GO) tool pprof mem.prof

# Help
help:
	@echo "OakDB Makefile Commands:"
	@echo "  make build       - Build the binary"
	@echo "  make test        - Run all tests"
	@echo "  make test-unit   - Run unit tests only"
	@echo "  make test-int    - Run integration tests"
	@echo "  make test-race   - Run tests with race detector"
	@echo "  make bench       - Run benchmarks"
	@echo "  make coverage    - Generate coverage report"
	@echo "  make lint        - Run linter"
	@echo "  make fmt         - Format code"
	@echo "  make clean       - Clean build artifacts"
	@echo "  make prof-cpu    - CPU profiling"
	@echo "  make prof-mem    - Memory profiling"
	@echo "  make help        - Show this help"

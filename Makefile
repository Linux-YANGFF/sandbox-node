# Makefile for sandbox-node

# 变量定义
BINARY_NAME=sandbox-agent
VERSION ?= $(shell git describe --tags --always --dirty)
BUILD_TIME=$(shell date +%FT%T%z)
GIT_COMMIT=$(shell git rev-parse HEAD)
LDFLAGS=-ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitCommit=$(GIT_COMMIT)"

.PHONY: all build clean test lint run docker-build

all: build

# 编译
build:
	@echo "Building $(BINARY_NAME)..."
	@go build $(LDFLAGS) -o bin/$(BINARY_NAME) ./cmd/agent
	@echo "Build complete: bin/$(BINARY_NAME)"

# 清理
clean:
	@echo "Cleaning..."
	@rm -rf bin/
	@go clean

# 测试
test:
	@echo "Running tests..."
	@go test -v ./...

# 代码检查
lint:
	@echo "Running lint..."
	@golangci-lint run

# 运行
run: build
	@echo "Running $(BINARY_NAME)..."
	@./bin/$(BINARY_NAME) --config configs/config.yaml

# Docker构建
docker-build:
	@echo "Building Docker image..."
	@docker build -t sandbox-node:$(VERSION) -f deployments/docker/Dockerfile.agent .

# 生成Proto代码
proto:
	@echo "Generating proto code..."
	@protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		api/proto/*.proto

# 帮助
help:
	@echo "Makefile commands:"
	@echo "  make build        - Build the binary"
	@echo "  make clean        - Clean build artifacts"
	@echo "  make test         - Run tests"
	@echo "  make lint         - Run linter"
	@echo "  make run          - Build and run the binary"
	@echo "  make docker-build - Build Docker image"
	@echo "  make proto        - Generate gRPC code"

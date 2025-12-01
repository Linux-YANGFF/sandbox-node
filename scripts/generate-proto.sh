#!/bin/bash

# 生成protobuf代码脚本

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
PROTO_DIR="$PROJECT_ROOT/api/proto"
GEN_DIR="$PROTO_DIR/gen"

echo "生成 protobuf 代码..."
echo "项目根目录: $PROJECT_ROOT"
echo "Proto目录: $PROTO_DIR"
echo "生成目录: $GEN_DIR"

# 创建生成目录
mkdir -p "$GEN_DIR"

# 检查protoc是否安装
if ! command -v protoc &> /dev/null; then
    echo "错误: protoc 未安装"
    echo "请安装 protoc: https://grpc.io/docs/protoc-installation/"
    exit 1
fi

# 检查protoc-gen-go是否安装
if ! command -v protoc-gen-go &> /dev/null; then
    echo "错误: protoc-gen-go 未安装"
    echo "安装命令: go install google.golang.org/protobuf/cmd/protoc-gen-go@latest"
    exit 1
fi

# 检查protoc-gen-go-grpc是否安装
if ! command -v protoc-gen-go-grpc &> /dev/null; then
    echo "错误: protoc-gen-go-grpc 未安装"
    echo "安装命令: go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest"
    exit 1
fi

# 生成protobuf代码
cd "$PROTO_DIR"

for proto_file in *.proto; do
    echo "处理: $proto_file"
    protoc \
        --go_out="$GEN_DIR" \
        --go_opt=paths=source_relative \
        --go-grpc_out="$GEN_DIR" \
        --go-grpc_opt=paths=source_relative \
        "$proto_file"
done

echo "✓ protobuf 代码生成完成"
ls -lh "$GEN_DIR"


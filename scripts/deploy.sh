#!/bin/bash

# 沙箱节点部署脚本

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

# 默认参数
ENV="dev"
NODE_ID=""
DEPLOY_TOKEN=""

# 解析命令行参数
usage() {
    cat << EOF
Usage: $0 [OPTIONS]

Options:
    -e, --env ENV              环境 (dev|prod)，默认: dev
    -i, --node-id ID          节点ID（必需）
    -t, --token TOKEN         部署Token（必需）
    -h, --help                显示帮助信息

示例:
    $0 -i rssbajff -t zNV3SfEAZrIsInJ5JGfWb3sdLWc4QHvm -e prod

EOF
    exit 1
}

while [[ $# -gt 0 ]]; do
    case $1 in
        -e|--env)
            ENV="$2"
            shift 2
            ;;
        -i|--node-id)
            NODE_ID="$2"
            shift 2
            ;;
        -t|--token)
            DEPLOY_TOKEN="$2"
            shift 2
            ;;
        -h|--help)
            usage
            ;;
        *)
            echo "未知参数: $1"
            usage
            ;;
    esac
done

# 验证参数
if [ -z "$NODE_ID" ]; then
    echo "错误: 缺少节点ID (-i, --node-id)"
    usage
fi

if [ -z "$DEPLOY_TOKEN" ]; then
    echo "错误: 缺少部署Token (-t, --token)"
    usage
fi

echo "=========================================="
echo "沙箱节点部署"
echo "=========================================="
echo "环境:       $ENV"
echo "节点ID:     $NODE_ID"
echo "=========================================="

# 检查kubectl是否安装
if ! command -v kubectl &> /dev/null; then
    echo "错误: kubectl 未安装"
    exit 1
fi

# 生成配置
echo "生成配置文件..."
CONFIG_FILE="/tmp/sandbox-config-${NODE_ID}.yaml"
cat > "$CONFIG_FILE" << EOF
node:
  node_id: "$NODE_ID"
  deploy_token: "$DEPLOY_TOKEN"
  labels:
    env: "$ENV"
EOF

# 创建namespace
echo "创建namespace..."
kubectl apply -f "$PROJECT_ROOT/deployments/kubernetes/rbac.yaml"

# 创建secret
echo "创建secret..."
kubectl create secret generic sandbox-node-config \
    --from-file=config.yaml="$CONFIG_FILE" \
    --namespace=sandbox-system \
    --dry-run=client -o yaml | kubectl apply -f -

# 部署
echo "部署sandbox-agent..."
kubectl apply -f "$PROJECT_ROOT/deployments/kubernetes/agent.yaml"

# 等待Pod就绪
echo "等待Pod就绪..."
kubectl wait --for=condition=ready pod \
    -l app=sandbox-agent \
    -n sandbox-system \
    --timeout=300s

# 清理临时文件
rm -f "$CONFIG_FILE"

echo "=========================================="
echo "部署完成!"
echo "=========================================="
echo "检查状态:"
echo "  kubectl get pods -n sandbox-system"
echo "查看日志:"
echo "  kubectl logs -f -n sandbox-system -l app=sandbox-agent"
echo "=========================================="


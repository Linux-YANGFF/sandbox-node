# Sandbox Node 架构设计

## 概述

Sandbox Node 是燕云隐私计算平台的沙箱节点服务，基于 Go 语言开发，遵循 **Standard Go Project Layout** 标准。

## 技术栈

### 核心框架
- **Go 1.21+** - 编程语言
- **zap** - 结构化日志
- **viper** - 配置管理
- **grpc-go** - gRPC通信
- **gin** - REST API框架

### Kubernetes & 云原生
- **client-go** - K8s客户端
- **minio-go** - MinIO客户端
- **gorilla/websocket** - WebSocket支持
- **prometheus/client_golang** - Prometheus指标

### 工具库
- **spf13/cobra** - CLI框架
- **stretchr/testify** - 测试框架
- **go-playground/validator** - 参数校验

## 模块架构

### 1. 基础设施模块 (pkg/)

#### Logger (pkg/logger)
- 基于zap的结构化日志
- 支持JSON和Console格式
- 日志轮转和归档
- 审计日志独立输出

#### Config (pkg/config)
- 基于viper实现
- 支持YAML/JSON/ENV
- 配置校验
- 热加载支持

#### Errors (pkg/errors)
- 统一错误类型
- 错误码映射（HTTP、gRPC）
- 错误链支持
- 上下文信息

#### Metrics (pkg/metrics)
- Prometheus指标收集
- 核心业务指标
- 自定义标签
- HTTP端点暴露

### 2. 客户端封装 (pkg/)

#### K8s Client (pkg/k8sclient)
- 封装client-go
- Pod CRUD操作
- Namespace管理
- 日志流获取
- Exec接口

#### MinIO Client (pkg/minioclient)
- 封装minio-go
- 流式上传/下载
- 断点续传
- STS Token认证

#### Crypto (pkg/crypto)
- RSA加密/解密
- AES-GCM加密/解密
- 证书生成
- 密钥管理

### 3. 核心业务模块 (internal/)

#### Agent (internal/agent)
- 节点注册
- gRPC客户端
- 心跳管理
- 长连接维护

#### Lifecycle Manager (internal/lifecycle)
- 沙箱生命周期管理
- Pod创建/删除
- 状态转换
- 回滚机制

#### Artifact Manager (internal/artifact)
- 工件打包
- 上传到MinIO
- 下载并解压
- 完整性验证

#### Data Manager (internal/data)
- 数据下载
- 加密/解密
- 挂载管理
- 结果上传

#### Cert Manager (internal/cert)
- 节点CA生成
- 沙箱证书生成
- 证书生命周期
- 指纹计算

#### Terminal Proxy (internal/terminal)
- WebSocket服务
- Token验证
- Pod Exec桥接
- 会话管理

#### REST API (internal/api/rest)
- Gin框架
- 中间件（日志、恢复）
- 沙箱管理接口
- 工件管理接口

### 4. API定义 (api/proto)

#### 通用消息 (common.proto)
- 空消息
- 状态消息
- 时间戳
- 资源配置

#### 节点服务 (node.proto)
- 注册接口
- 连接接口（双向流）
- 心跳接口
- 命令和配置

#### 证书服务 (cert.proto)
- 上传节点CA
- 上传沙箱证书
- 验证证书链

## 数据流

### 1. 沙箱创建流程

```
中心节点 → Agent → Lifecycle Manager → K8s → Pod
                                             ↓
                                        Cert Manager
                                             ↓
                                     生成沙箱证书
```

### 2. 数据处理流程

```
Edge Provider → MinIO (加密数据)
                  ↓
           Data Manager → 下载
                  ↓
              解密 (AES)
                  ↓
           Pod (/work/data)
                  ↓
              执行计算
                  ↓
           Pod (/work/output)
                  ↓
           加密 (AES_sender)
                  ↓
           MinIO (加密结果)
                  ↓
           Edge Receiver → 下载并解密
```

### 3. 工件管理流程

```
Debug Sandbox → Artifact Manager → 打包 /work/code
                                      ↓
                                  上传 MinIO
                                      ↓
                               Self-Test Sandbox
                                      ↓
                              Production Sandbox
```

## 安全机制

### 1. 通信安全
- mTLS双向认证
- 节点证书管理
- Token验证

### 2. 数据安全
- AES-256-GCM加密
- RSA-4096密钥交换
- 证书链验证

### 3. 隔离机制
- Kata Containers
- TEE支持
- NetworkPolicy

## 监控和可观测性

### Prometheus指标
- `sandbox_agent_sandbox_total` - 沙箱总数
- `sandbox_agent_api_request_duration_seconds` - API耗时
- `sandbox_agent_heartbeat_latency_seconds` - 心跳延迟
- `sandbox_agent_connection_status` - 连接状态

### 日志
- 结构化JSON日志
- 审计日志分离
- 敏感信息脱敏

### 追踪
- 请求ID追踪
- 错误堆栈
- 关键操作审计

## 部署架构

### Kubernetes部署
- DaemonSet模式
- 每节点一个Agent
- HostNetwork
- 挂载宿主机目录

### 高可用
- 心跳保活
- 自动重连
- 指数退避

### 资源管理
- CPU/内存限制
- 磁盘配额
- 网络隔离

## 开发规范

### 代码规范
- 包名：小写、简短
- 接口：名词，-er结尾
- 方法：动词开头
- 常量：大写+下划线

### 错误处理
- 使用`pkg/errors`包装
- 错误信息小写
- 关键路径记录日志

### 注释规范
- 公共函数必须注释
- 复杂逻辑行内注释
- 包级别注释

## 后续工作

### 待完善功能
1. K8s客户端的完整实现
2. MinIO客户端的完整实现
3. gRPC客户端的完整实现
4. Terminal Proxy的完整实现
5. 各管理器的具体业务逻辑

### 待添加测试
1. 单元测试（目标覆盖率 > 80%）
2. 集成测试
3. 端到端测试

### 待优化项
1. 性能优化
2. 错误处理完善
3. 日志优化
4. 文档完善

## 参考文档

- [Go Standard Project Layout](https://github.com/golang-standards/project-layout)
- [Kubernetes Client-Go](https://github.com/kubernetes/client-go)
- [MinIO Go SDK](https://github.com/minio/minio-go)
- [gRPC Go](https://grpc.io/docs/languages/go/)


# 燕云隐私计算平台 · 数据安全沙箱（Secure Sandbox）后端服务架构设计

**版本**：V1.0  
**作者**：杨方帆  
**日期**：2025-11-24  
**状态**：

---

## 1. 引言 (Introduction)

### 1.1 背景
随着隐私计算需求的增长，需要在不泄露原始数据的前提下，在边缘侧（数据使用方）提供一个安全、隔离的计算环境。本系统旨在构建一个“中心编排、边缘计算、数据不动、可用不可见”的分布式沙箱平台。

### 1.2 目标
构建一套生产级的后端服务架构，实现：
1.  **强安全隔离**：基于 Kata Containers / TEE 的硬件级隔离。
2.  **数据主权**：数据提供方（边缘）掌控密钥，沙箱内仅在运行时解密，计算后即销毁。
3.  **网络穿透**：适应边缘节点无公网 IP、防火墙限制的复杂网络环境。
4.  **全链路审计**：从任务发起到结果归档的每一步均可追溯。

### 1.3 术语表
- **Center (SecretPad-Center)**：中心管理节点，负责任务编排、元数据管理。
- **Edge (SecretPad-Edge)**：数据提供方节点，负责数据加密、密钥生成。
- **Sandbox Node**：数据使用方节点，运行安全容器和代理服务。
- **Sandbox Agent**：运行在沙箱节点的守护进程，负责与中心通信、Pod 管理。
- **Secure Container**：运行实际计算任务的 Pod，内部处理解密与计算。

### 1.4 技术栈与部署原则
- **SecretPad-Center（Java）**：基于 Spring Boot + gRPC-Java + MyBatis，部署在中心 K8s，依赖 MySQL/SQLite、Redis、中心 KMS 与统一证书服务。
- **SecretPad-Edge（Java）**：重用中心代码基线，常驻数据提供方集群，通过 HTTPS/gRPC 调用中心，负责密钥生成、数据打包与回传。
- **Sandbox Node（Go）**：由 `sandbox-agent`、`task-manager`、`data-proxy`、`sandbox-runner` 组成，使用 Go + gRPC + containerd shim 集成，运行在数据使用方 K8s 或物理集群，默认启用 Kata/TEE RuntimeClass。
- **部署策略**：
  - 全链路 mTLS，所有证书由中心 CA 签发，节点仅保留最小权限私钥。
  - 所有组件通过 Helmfile 统一发布，敏感配置写入 K8s Secret，日志落地 Loki/ELK 并与审计系统联动。
  - Sandbox Task 所需的宿主目录使用 `tmpfs`/加密分区，任务结束后自动 `shred`；MinIO/OSS 只存密文。

---

## 2. 整体架构 (Overall Architecture)

### 2.1 系统上下文
系统由三部分组成：**中心节点**（应用层/编排层）、**边缘节点**（数据源/结果接收方）、**沙箱节点**（安全计算域）、**共享 MinIO**（对象存储）。

```mermaid
graph TD
    subgraph Center Node [中心节点 - SecretPad]
        SP_C[SecretPad Center<br/>应用层/编排层]
        DB_C[(MySQL)]
        
        SP_C --> |管理| WS_Mgr[工作空间管理器]
        SP_C --> |管理| WB_Mgr[工作台管理器]
        SP_C --> |管理| Task_Mgr[任务编排器]
        SP_C --> |管理| Cert_Mgr[证书管理器]
    end

    subgraph Edge Nodes [边缘节点]
        Edge_P1[Edge Provider 1<br/>数据提供方]
        Edge_P2[Edge Provider 2<br/>数据提供方]
        Edge_R[Edge Receiver<br/>结果接收方]
    end

    subgraph Shared Storage [共享对象存储]
        MinIO[(MinIO<br/>独立部署)]
    end

    subgraph Sandbox Node [沙箱节点 - 安全计算域]
        Agent[Sandbox Agent<br/>Go守护进程]
        Node_CA[节点CA<br/>自签发]
        
        subgraph Workspace1 [工作空间 Namespace]
            WB1[工作台1 Pod<br/>Kata/TEE]
            WB2[工作台2 Pod<br/>Kata/TEE]
        end
    end

    %% 中心 -> 沙箱（主动调用）
    SP_C -->|1.创建工作空间| Agent
    SP_C -->|2.创建工作台| Agent
    SP_C -->|3.更新配置| Agent
    SP_C -->|4.启动任务| Agent
    
    %% 沙箱 -> 中心（长连接心跳 + 状态上报）
    Agent -.->|心跳/状态上报| SP_C
    
    %% 中心 -> 边缘（主动调用）
    SP_C -->|5.下发证书| Edge_P1
    SP_C -->|5.下发证书| Edge_P2
    SP_C -->|5.下发证书| Edge_R
    
    %% 边缘 -> 中心（回调通知）
    Edge_P1 -.->|6.返回加密密钥| SP_C
    Edge_P2 -.->|6.返回加密密钥| SP_C
    Edge_R -.->|6.返回加密密钥| SP_C
    
    %% 边缘 -> MinIO（直接上传）
    Edge_P1 -->|7.上传加密数据| MinIO
    Edge_P2 -->|7.上传加密数据| MinIO
    
    %% 边缘 -> 中心（上传完成通知）
    Edge_P1 -.->|8.上传完成通知| SP_C
    Edge_P2 -.->|8.上传完成通知| SP_C
    
    %% 沙箱 <-> MinIO
    WB1 <-->|9.读取加密数据<br/>10.写入加密结果| MinIO
    WB2 <-->|读写数据| MinIO
    
    %% 边缘 <- MinIO（下载结果）
    Edge_R -->|11.下载加密结果| MinIO
    
    %% 中心 -> MinIO（状态监控）
    SP_C -.->|监控上传状态| MinIO
    
    %% Agent 管理 Pod
    Agent -->|管理生命周期| WB1
    Agent -->|管理生命周期| WB2
    
    %% 节点CA签发工作台证书
    Node_CA -.->|签发证书| WB1
    Node_CA -.->|签发证书| WB2
```

**关键设计原则**：
1. **单向调用**：中心主动调用沙箱/边缘，沙箱/边缘仅通过长连接心跳或回调通知中心
2. **数据直连**：边缘节点直接上传/下载 MinIO，无需经过中心中转
3. **YAML 中心化**：所有 YAML 配置由中心节点生成和维护，存储在 MinIO
4. **证书自签发**：沙箱节点自己生成 CA，签发工作台证书

### 2.2 核心交互流程
基于新架构的宏观阶段划分：

1. **工作空间/工作台准备阶段**：中心创建工作空间和工作台，沙箱节点启动 Pod 并生成证书。
2. **数据申请与审批阶段**：中心下发证书到边缘，边缘审批后生成 AES 密钥并加密。
3. **YAML 配置阶段**：中心收集加密密钥，组装完整 YAML 配置，通知沙箱节点。
4. **数据上传阶段**：边缘直接上传加密数据到 MinIO，通知中心完成。
5. **任务执行阶段**：沙箱节点从 MinIO 下载数据，解密执行，加密结果并上传。
6. **结果获取阶段**：边缘从 MinIO 下载加密结果，解密后保存。

### 2.3 核心概念模型

#### 2.3.1 工作空间与沙箱 (Workspace & Sandbox)
- **Workspace (工作空间)**：对应 K8s 的 `Namespace`，是资源隔离、权限控制和计费的边界。一个项目对应一个工作空间，可配置 CPU/内存/存储 Quota。
- **Sandbox (沙箱)**：对应 K8s 的 `Pod`，是具体的计算运行单元。沙箱是临时性的，根据生命周期分为：
  - **Debug Sandbox**：调试用，允许 Web Terminal，挂载脱敏数据。
  - **Self-Test Sandbox**：自测用，无交互，自动化运行。
  - **Production Sandbox**：生产用，无网无交互，运行真实数据任务。
- **关系**：一个 Workspace 下可以创建多个 Sandbox Pod，但同一时间通常只运行一个任务对应的 Sandbox。

#### 2.3.2 证书与密钥体系
- **Node CA**：沙箱节点自建的 CA，用于签发 Sandbox 证书。
- **Sandbox Cert**：每个 Sandbox Pod 启动时动态生成的证书，用于身份认证和密钥交换。
- **AES Keys**：
  - `AES_data`：边缘节点生成的随机密钥，用于加密原始数据。
  - `AES_sender`：结果接收方生成的随机密钥，用于加密结果数据。
  - **密钥交换**：边缘节点使用 Sandbox Cert 公钥加密 AES Keys，将加密后的 Key (`Encrypted_Data_Key`) 传回中心。中心只负责存储加密 Key，不掌握私钥，无法解密。

#### 2.3.3 零信任配置流 (Zero-Trust Config Flow)
- **元数据驱动**：中心节点**不再生成或存储**包含敏感信息的 YAML 文件。
- **加密参数交换**：中心仅作为元数据交换的 Broker，负责在边缘和沙箱之间传递加密的 AES Key。
- **配置组装**：Sandbox Pod 在启动前，通过 API 从中心拉取加密参数，在 Pod 内部（内存中）组装最终的运行时配置。

#### 2.3.4 MinIO 部署架构
MinIO 采用**独立部署**模式，作为数据交换的中心枢纽：
- **边缘节点**：直接上传加密数据，下载加密结果。
- **沙箱节点**：直接下载加密数据，上传加密结果。
- **中心节点**：仅负责控制流（STS Token 发放、事件监听），不接触数据流。


#### 2.3.4 全生命周期与工件 (Lifecycle & Artifact)
为了实现严谨的研发交付流程，引入以下核心概念：

- **Lifecycle Stages (生命周期阶段)**：
  - **Debug (调试)**：开发态，允许 Web Terminal 访问，数据为脱敏/样例数据。
  - **Self-Test (自测)**：测试态，自动化运行，使用更全量的样例数据，验证代码准确性。
  - **Production (生产)**：运行态，完全黑盒，使用真实隐私数据，产出最终结果。

- **Artifact (工件)**：
  - 定义：用户在调试阶段产出的代码和配置包（如 `code.tar.gz`）。
  - 特性：**代码与数据严格分离**。Artifact 仅包含逻辑代码，不包含任何数据。
  - 流转：Artifact 是连接调试、自测、生产环境的唯一载体。版本化管理（v1, v2...）。
- 边缘节点（结果接收方）：只能读 `outputs/` 目录
- 中心节点：全局读写权限（用于状态监控）

### 2.4 整体数据、任务流程（根据生产沙箱设计）
完整任务流程如下：

#### 阶段 A：工作空间与沙箱准备（步骤 1-4）

**步骤 1：注册沙箱节点**

- **执行者**：Admin
- **操作**：在中心 SecretPad 创建沙箱节点记录
- **输出**：`node_id`（如 `rssbajff`）、`deploy_token`（一次性口令）

**步骤 2：部署沙箱节点**

- **执行者**：运维人员
- **操作**：执行 `deploy.sh -i rssbajff -t {token}`，沙箱节点生成自签发 CA 证书
- **输出**：节点 CA 证书（公钥上传中心）、建立长连接

**步骤 3：创建沙箱工作空间**

- **执行者**：中心 SecretPad
- **操作**：调用沙箱节点 API `POST /api/v1/workspaces`
- **输出**：在沙箱节点创建 Namespace `sandbox-ws-{workspace_id}`

**步骤 4：创建沙箱实例 (Sandbox Pod)**

- **执行者**：中心 SecretPad
- **操作**：调用沙箱节点 API `POST /api/v1/workspaces/{workspace_id}/sandboxes`
- **参数**：系统类型、CPU、内存、磁盘大小、沙箱类型（Debug/Prod）
- **沙箱节点动作**：
    1.  创建 Kata/TEE Pod
    2.  Pod 内 `sandbox-runner` 生成 RSA-4096 密钥对
    3.  使用节点 CA 签发 Sandbox 证书
    4.  返回证书公钥与指纹给中心（**不传递 YAML 模板**）
- **输出**：`sandbox_id`、Sandbox 证书公钥、证书指纹

#### 阶段 B：数据申请与配置交换（步骤 5-9）

**步骤 5：创建数据申请**

- **执行者**：中心 SecretPad
- **操作**：创建数据申请记录
- **参数**：
    - 数据提供方列表：`[edge_provider_1, edge_provider_2, ...]`
    - 结果接收方：`edge_receiver`
    - 关联沙箱：`sandbox_id`
- **输出**：`data_request_id`

**步骤 6：下发证书信息到边缘节点**

- **执行者**：中心 SecretPad
- **操作**：边缘节点拉取或中心推送证书元数据
- **参数**：
    
    ```json
    {
      "sandbox_id": "sb-abc123",
      "cert_pem": "-----BEGIN CERTIFICATE-----\n...", // Sandbox 证书公钥
      "cert_fingerprint": "sha256:abc123...",
      "node_ca_cert": "-----BEGIN CERTIFICATE-----\n..."
    }
    ```
    
- **边缘节点动作**：
    1.  验证证书链：Sandbox 证书 ← 节点 CA 证书
    2.  校验证书指纹
    3.  保存 Sandbox 公钥到内存/本地安全存储

**步骤 7：边缘节点审批（数据提供方）**

- **执行者**：数据提供方管理员
- **操作**：在边缘 SecretPad 审批数据申请
- **审批通过后动作**：
    1.  生成 `AES_data`（256位随机密钥）
    2.  使用 `AES_data` 加密原始 CSV 文件 → `data.csv.enc`
    3.  **关键步骤**：使用 Sandbox 证书公钥加密 `AES_data` → `AES_data_encrypted`
    4.  计算 `data.csv.enc` 的 SHA256
    5.  上传 `data.csv.enc` 到 MinIO `inputs/` 目录
    6.  调用中心 API 返回 `AES_data_encrypted` 和文件校验和

**步骤 8：边缘节点生成结果密钥（结果接收方）**

- **执行者**：结果接收方边缘节点
- **操作**：无需审批，直接生成结果密钥
- **动作**：
    1.  生成 `AES_sender`（256位随机密钥）
    2.  使用 Sandbox 证书公钥加密 `AES_sender` → `AES_sender_encrypted`
    3.  调用中心 API 返回 `AES_sender_encrypted`

**步骤 9：中心节点存储配置元数据**

- **执行者**：中心 SecretPad
- **操作**：
    1.  接收边缘节点返回的 `AES_data_encrypted` 和 `AES_sender_encrypted`
    2.  **不生成 YAML 文件**
    3.  将加密密钥更新到数据库的 `sandbox_task_config` 表中
- **安全优势**：中心节点只存储加密后的密钥，自身无私钥无法解密，也无明文配置落盘。

#### 阶段 C：任务执行准备（步骤 10-12）

**步骤 10：中心节点下发配置**

- **执行者**：中心 SecretPad
- **操作**：调用沙箱节点 API `PUT /api/v1/sandboxes/{sandbox_id}/config`
- **参数**（JSON Payload）：
    
    ```json
    {
      "data_providers": [
        {
          "edge_id": "edge-provider-1",
          "encrypted_data_key": "{AES_data_encrypted_Base64}",
          "data_file_path": "inputs/data_provider_edge-provider-1.csv.enc",
          "data_checksum": "sha256:..."
        }
      ],
      "result_receiver": {
        "edge_id": "edge-receiver",
        "encrypted_sender_key": "{AES_sender_encrypted_Base64}"
      },
      "minio_config": {
        "endpoint": "https://minio.privcalc.com",
        "access_key": "{STS_Token}",
        "secret_key": "{STS_Secret}",
        "bucket": "sandbox-shared",
        "workspace_path": "workspaces/ws-xyz789/sandboxes/sb-abc123"
      }
    }
    ```
    
- **沙箱节点动作**：
    1.  Sandbox Agent 接收 JSON 配置
    2.  将配置注入到 Pod 内存或挂载为临时文件（Tmpfs）
    3.  Pod 内 `sandbox-runner` 读取配置，准备就绪

**步骤 11：监听数据上传完成**

- **执行者**：中心 SecretPad / 沙箱节点
- **方案**：边缘节点上传后主动通知中心，中心再通知沙箱节点（保持不变）

**步骤 12：中心节点更新任务状态**

- **执行者**：中心 SecretPad
- **操作**：所有数据提供方上传完成后，更新任务状态
- **状态转换**：`PENDING_APPROVAL` → `DATA_READY` → `RUNNING`
- **触发**：调用沙箱节点 API `POST /api/v1/sandboxes/{sandbox_id}/tasks/start`

#### 阶段 D：任务执行（步骤 13-15）

**步骤 13：沙箱节点启动任务**

- **执行者**：沙箱节点
- **操作**：通知 Sandbox Pod 开始执行任务
- **Pod 内动作**：
    1.  `sandbox-runner` 读取内存中的配置
    2.  从 MinIO 下载所有加密数据文件到 `/mnt/input/`
    3.  校验文件 SHA256
    4.  使用 Sandbox 私钥解密 `AES_data_encrypted` → 得到 `AES_data`
    5.  使用 `AES_data` 解密数据文件到 `/work/in/` (tmpfs)

**步骤 14：执行计算任务**

- **执行者**：Sandbox Pod 内的用户程序
- **操作**：读取 `/work/in/` 的明文数据，执行计算，输出到 `/work/out/`

**步骤 15：加密并上传结果**

- **执行者**：Sandbox Pod 内的 `sandbox-runner`
- **操作**：
    1.  使用 Sandbox 私钥解密 `AES_sender_encrypted` → 得到 `AES_sender`
    2.  使用 `AES_sender` 加密 `/work/out/` 的结果文件 → `result.csv.enc`
    3.  计算 `result.csv.enc` 的 SHA256
    4.  上传 `result.csv.enc` 到 MinIO `outputs/` 目录
    5.  生成 `result_manifest.json` 并上传
    6.  通知沙箱节点任务完成

#### 阶段 E：结果获取与清理（步骤 16-18）

**步骤 16：沙箱节点通知中心**

- **执行者**：沙箱节点
- **操作**：调用中心 API `POST /api/v1/sandboxes/{sandbox_id}/tasks/complete`
- **参数**：
    
    ```json
    {
      "status": "SUCCESS",
      "result_checksum": "sha256:...",
      "result_file_path": "outputs/result.csv.enc",
      "result_size": 2048000
    }
    ```
    

**步骤 17：边缘节点下载并解密结果**

- **执行者**：结果接收方边缘节点
- **触发**：中心节点调用边缘 API 通知结果就绪
- **操作**：
    1.  从 MinIO 下载 `result.csv.enc`
    2.  校验 SHA256
    3.  使用本地保存的 `AES_sender` 解密 → 得到明文结果
    4.  保存到本地安全存储
    5.  调用中心 API 确认下载完成

**步骤 18：清理与归档**

- **执行者**：中心 SecretPad
- **操作**：
    1.  更新任务状态为 `ARCHIVED`
    2.  调用沙箱节点 API 清理 Sandbox Pod
    3.  **关键步骤**：如果 Workspace 被归档，调用 `DELETE /api/v1/workspaces/{workspace_id}` 清理整个 Namespace 资源
    4.  MinIO 中的加密数据保留 30 天后自动删除
    5.  审计日志归档到长期存储

```mermaid
sequenceDiagram
    participant Admin
    participant Center as SecretPad Center
    participant Agent as Sandbox Agent
    participant Pod as Sandbox Pod
    participant Edge_P as Edge Provider
    participant Edge_R as Edge Receiver
    participant MinIO

    %% 阶段A：工作空间/沙箱准备
    Admin->>Center: 1.创建沙箱节点
    Center-->>Admin: node_id, deploy_token
    
    Admin->>Agent: 2.部署沙箱节点
    Agent->>Agent: 生成自签发CA证书
    Agent->>Center: 注册并上传CA公钥
    Agent->>Center: 建立长连接（心跳）
    
    Admin->>Center: 3.创建工作空间
    Center->>Agent: POST /workspaces
    Agent->>Agent: 创建 Namespace
    Agent-->>Center: workspace_id
    
    Admin->>Center: 4.创建沙箱实例
    Center->>Agent: POST /workspaces/{ws_id}/sandboxes
    Agent->>Pod: 启动 Kata/TEE Pod
    Pod->>Pod: 生成 RSA-4096 密钥对
    Pod->>Pod: 使用节点CA签发 Sandbox 证书
    Agent->>Pod: 读取证书公钥
    Agent-->>Center: sandbox_id, 证书公钥 (无YAML)
    
    %% 阶段B：数据申请与配置交换
    Admin->>Center: 5.创建数据申请
    Center->>Edge_P: POST /data-requests/{id}/cert
    Note over Center,Edge_P: 下发 Sandbox 证书、节点CA证书
    Edge_P->>Edge_P: 验证证书链
    
    Center->>Edge_R: POST /data-requests/{id}/cert
    Edge_R->>Edge_R: 验证证书链
    
    Edge_P->>Edge_P: 6.审批通过
    Edge_P->>Edge_P: 生成 AES_data
    Edge_P->>Edge_P: 加密数据: data.csv -> data.csv.enc
    Edge_P->>Edge_P: 加密密钥: AES_data -> AES_data_enc (用Sandbox公钥)
    Edge_P->>MinIO: 7.上传 data.csv.enc
    Edge_P->>Center: 8.返回 AES_data_enc
    
    Edge_R->>Edge_R: 生成 AES_sender
    Edge_R->>Edge_R: 加密密钥: AES_sender -> AES_sender_enc (用Sandbox公钥)
    Edge_R->>Center: 返回 AES_sender_enc
    
    %% 阶段C：配置下发
    Center->>DB: 9.存储加密密钥到数据库 (不生成YAML)
    Center->>Agent: PUT /sandboxes/{sb_id}/config (JSON Payload)
    Note over Center,Agent: 传递加密密钥、MinIO配置
    Agent->>Pod: 注入配置到内存/tmpfs
    Agent-->>Center: 配置接收成功
    
    %% 阶段D：任务执行
    Edge_P->>Center: 10.上传完成通知
    Center->>Center: 更新状态: DATA_READY
    Center->>Agent: POST /sandboxes/{sb_id}/tasks/start
    
    Agent->>Pod: 11.通知开始执行
    Pod->>MinIO: 下载 data.csv.enc
    Pod->>Pod: 12.解密 AES_data_enc (用Sandbox私钥)
    Pod->>Pod: 13.解密数据到 /work/in
    Pod->>Pod: 14.执行计算任务
    Pod->>Pod: 15.解密 AES_sender_enc (用Sandbox私钥)
    Pod->>Pod: 16.加密结果: result.csv -> result.csv.enc
    Pod->>MinIO: 17.上传 result.csv.enc
    
    Agent->>Center: 18.任务完成通知
    
    %% 阶段E：结果获取
    Center->>Edge_R: 结果就绪通知
    Edge_R->>MinIO: 下载 result.csv.enc
    Edge_R->>Edge_R: 使用 AES_sender 解密
    Edge_R->>Center: 下载完成确认
    
    Center->>Center: 更新状态: ARCHIVED
    Center->>Agent: 19.清理 Sandbox Pod
    opt 如果工作空间归档
        Center->>Agent: DELETE /workspaces/{ws_id} (清理Namespace)
    end
```


### 2.5 端到端研发流程 (End-to-End Development Flow)

本架构将单一的任务执行升级为完整的研发交付流水线，包含 **调试 -> 提交 -> 自测 -> 发布 -> 生产** 以及 **回退** 机制。

#### 2.5.1 阶段一：调试 (Debug Stage)

**目标**：开发和验证算法逻辑，产出可执行的代码包。

1.  **准备环境**
    - 用户申请调试工作台，指定资源配置（CPU/Mem）。
    - 中心通知沙箱节点创建 **Debug Pod**。
    - Debug Pod 启动，生成工作台证书，挂载空的代码目录 `/work/code`。

2.  **数据接入**
    - 用户申请**样例/脱敏数据**（非真实隐私数据）。
    - 边缘节点加密样例数据，上传至 MinIO。
    - Debug Pod 下载并解密数据到 `/work/data` (tmpfs)。

3.  **交互式开发**
    - 用户通过前端 **Web Terminal** 连接到 Debug Pod。
    - 在 `/work/code` 目录下编写代码（Python/Shell）。
    - 实时运行脚本，验证逻辑，查看 `/work/data` 下的解密数据。
    - **约束**：只能访问白名单网络或无网，禁止将数据导出。

4.  **提交工件 (Commit)**
    - 调试完成后，用户点击"提交"。
    - 系统将 `/work/code` 目录打包，生成 **Artifact (v1.0)**。
    - Artifact 上传至 MinIO `artifacts/` 目录。
    - **关键点**：严禁打包 `/work/data`，确保数据隔离。
    - Debug Pod 可选择销毁或保留（建议保留以备回退）。

#### 2.5.2 阶段二：自测 (Self-Test Stage)

**目标**：在全自动化环境中，使用更全量的测试数据验证工件的稳定性。

1.  **创建自测任务**
    - 用户发起自测，选择 Artifact (v1.0)。
    - 系统创建全新的 **Self-Test Pod**（无 Exec 权限）。
    - **Inject**：系统将 Artifact (v1.0) 注入 `/work/code`。

2.  **数据注入**
    - 系统自动申请**自测数据**（可能是更大规模的脱敏数据）。
    - 边缘节点加密上传，Pod 下载解密到 `/work/data`。

3.  **自动化执行**
    - Pod 启动时强制执行入口脚本（如 `bash /work/code/run.sh`）。
    - 系统实时采集标准输出日志（Stream Logs）推送给用户。
    - 若脚本退出码为 0，标记自测通过 (`ST_PASSED`)；否则标记失败 (`ST_FAILED`)。

4.  **回退 (Rollback)**
    - 若自测失败，用户点击"回退"。
    - 系统基于 Artifact (v1.0) 重建 Debug Pod（或恢复之前的 Debug Pod）。
    - 用户修改代码后，提交新版本 (v1.1)。

#### 2.5.3 阶段三：生产 (Production Stage)

**目标**：在完全黑盒的环境中，使用真实隐私数据产出结果。

1.  **发布任务**
    - 用户选择已通过自测的 Artifact (v1.0) 发起生产任务。
    - 系统创建 **Production Pod**（高安全等级，无网，无 Exec）。
    - 注入 Artifact (v1.0) 到 `/work/code`。

2.  **真实数据注入**
    - 边缘节点加密**真实隐私数据**。
    - Pod 下载解密到 `/work/data`。

3.  **执行与产出**
    - 自动执行 `run.sh`。
    - 结果文件写入 `/work/output`。
    - Pod 自动加密结果并上传 MinIO。
    - 任务结束，Pod 立即销毁。

4.  **结果交付**
    - 结果接收方边缘节点从 MinIO 下载并解密结果。


### 2.6 部署拓扑与网络通道
- **控制面**：中心暴露 NodeService gRPC 与 REST Admin 接口；沙箱节点只建立出向 mTLS 长连接并复用心跳/指令/数据流通道，避免入站端口。
- **数据面**：沙箱节点本地 MinIO 提供输入/输出缓存；中心仅透传密文流，不在本地磁盘落盘；所有对象携带 SHA256/长度校验。
- **文件挂载**：`/opt/sandbox/tasks/{task_id}` 下分 `input`、`output`, `certs` 子目录，结合 `initContainer` 执行权限设置，目录默认 `tmpfs` 或 LUKS。
- **镜像与运行时**：业务镜像托管在中心 Harbor，沙箱节点通过离线同步或内网拉取；RuntimeClass 指向 Kata/TDX/SGX，必要时支持 runc（仅测试）。

---

## 3. 详细服务设计 (Detailed Service Design)

### 3.1 中心服务 (Center Service / SecretPad-Center)

#### 3.1.1 架构设计与模块职责

中心服务（SecretPad）是系统的**应用层/编排层**，采用 **单体架构**（打包为一个 JAR），基于 Spring Boot 实现。经过架构简化，核心模块包括：

| 模块 | 职责 | 技术栈 | 说明 |
|------|------|--------|------|
| **Node Manager** | 沙箱节点注册、节点CA证书管理、心跳监控 | Spring Boot + gRPC-Java | 不签发证书，仅接收节点CA公钥；不存储metrics，按需查询 |
| **Sandbox Manager** | 工作空间（Namespace）和沙箱（Pod）统一管理、生命周期控制、类型转换、工件管理 | Spring Boot + REST Client | 合并原Workspace Manager和Workbench Manager |
| **Cert Manager** | 证书校验、指纹管理、证书链验证、分发通知 | Spring Boot | 管理节点CA和沙箱证书 |
| **MinIO Manager** | MinIO连接配置管理、STS Token生成、权限策略管理 | Spring Boot + MinIO SDK | 管理沙箱节点部署的MinIO实例 |
| **Execution Monitor** | 自测/生产沙箱执行状态跟踪、结果收集、失败重试 | Spring Boot + Scheduled | 轻量级执行监控，替代Task Orchestrator |
| **Edge Coordinator** | 数据请求下发、证书分发、上传完成通知接收 | Spring Boot + REST | 协调边缘节点数据上传 |

**架构特点**：
1. **单体部署**：SecretPad 打包为一个 JAR，通过 Docker 运行，便于部署和维护
2. **简化模块**：合并Workspace/Workbench Manager为Sandbox Manager，移除Task Orchestrator
3. **主动调用**：中心主动调用沙箱节点REST API（不调用边缘节点，边缘节点主动回调中心）
4. **状态驱动**：通过数据库状态机驱动流程，无需消息队列
5. **证书被动管理**：接收沙箱节点上传的证书，不主动签发
6. **按需查询**：资源指标不存储，通过API实时查询沙箱节点

**模块交互关系**：
```
前端请求 → API Gateway (Spring MVC)
              ↓
    ┌─────────┴──────────┐
    │  SecretPad Core     │
    │  ┌───────────────┐  │
    │  │ Node Manager  │  │ ← 接收沙箱节点心跳（gRPC）
    │  └───────────────┘  │
    │  ┌───────────────┐  │
    │  │Sandbox Manager│  │ → 调用沙箱节点API（REST）
    │  │(统一管理)     │  │   管理Namespace和Pod
    │  └───────────────┘  │
    │  ┌───────────────┐  │
    │  │ Cert Manager  │  │ → 分发证书到边缘节点
    │  └───────────────┘  │
    │  ┌───────────────┐  │
    │  │ MinIO Manager │  │ → 生成STS Token
    │  └───────────────┘  │
    │  ┌───────────────┐  │
    │  │Execution Mon. │  │ → 轮询沙箱执行状态
    │  └───────────────┘  │
    │  ┌───────────────┐  │
    │  │Edge Coord.    │  │ ← 接收边缘节点回调
    │  └───────────────┘  │
    └────────┬────────────┘
             ↓
         MySQL 8.0
         
边缘节点 ──回调通知──> Edge Coordinator
沙箱节点 <──REST API──> Sandbox Manager
沙箱节点MinIO <──STS Token──> MinIO Manager
```

#### 3.1.2 Node Manager（节点管理器）

##### 3.1.2.1 功能职责

- **节点注册**：Admin 通过 REST API 创建沙箱节点，生成 `node_id` 与一次性 `deploy_token`
- **证书接收**：沙箱节点首次启动时上传自签发的节点 CA 证书公钥，中心保存用于后续验证
- **MinIO配置接收**：沙箱节点注册时上报MinIO访问信息（endpoint、admin凭证），中心保存用于生成STS Token
- **长连接管理**：维护与所有在线沙箱节点的 gRPC 双向流，接收心跳上报
- **心跳监控**：每 30 秒接收沙箱节点心跳，超时 90 秒标记为 `OFFLINE`
- **按需查询**：需要资源指标时，调用沙箱节点API实时查询，不存储历史数据

**关键变更**：
- ❌ **不再签发证书**：沙箱节点自己生成 CA 并签发沙箱证书
- ✅ **被动接收证书**：仅接收和保存节点 CA 公钥，用于验证沙箱证书链
- ✅ **被动接收心跳**：沙箱节点主动推送心跳，中心不主动 Ping
- ❌ **不存储metrics**：删除`sandbox_node_metrics`表，按需调用沙箱节点API查询
- ✅ **简化心跳消息**：只携带汇总信息（活跃沙箱数），不携带详细资源指标

##### 3.1.2.2 沙箱节点注册流程

```mermaid
sequenceDiagram
    participant Admin
    participant NodeMgr as Node Manager
    participant DB as MySQL
    participant Sandbox

    %% 阶段1：Admin创建节点
    Admin->>NodeMgr: POST /api/v1/sandbox/nodes
    NodeMgr->>NodeMgr: 生成 node_id (8位随机字符)
    NodeMgr->>NodeMgr: 生成 deploy_token (32位随机字符)
    NodeMgr->>DB: INSERT INTO sandbox_node<br/>(node_id, token_hash, status=OFFLINE)
    NodeMgr-->>Admin: 返回 {node_id, deploy_token}

    %% 阶段2：沙箱节点部署与自签发CA
    Note over Sandbox: 运维人员执行 deploy.sh -i {node_id} -t {deploy_token}
    Sandbox->>Sandbox: 生成节点CA根证书（自签发）<br/>CN=SandboxNodeCA-{node_id}
    Sandbox->>Sandbox: 保存CA私钥到本地<br/>/etc/sandbox/ca/ca.key
    Sandbox->>NodeMgr: gRPC Register(node_id, token, node_ca_cert_pem)
    NodeMgr->>DB: SELECT token_hash WHERE node_id=?
    NodeMgr->>NodeMgr: 校验 bcrypt(token) == token_hash
    NodeMgr->>NodeMgr: 计算节点CA证书指纹
    NodeMgr->>DB: UPDATE sandbox_node<br/>SET cert_status='CONFIGURED',<br/>node_ca_cert=?, node_ca_fingerprint=?
    NodeMgr-->>Sandbox: 返回 {success: true}

    %% 阶段3：建立长连接
    Sandbox->>NodeMgr: gRPC Connect (建立双向流)
    NodeMgr->>DB: UPDATE sandbox_node<br/>SET status='ONLINE', last_heartbeat=NOW()
    NodeMgr-->>Sandbox: 连接成功
    
    %% 阶段4：上报MinIO配置
    Sandbox->>NodeMgr: gRPC UpdateMinIOConfig(endpoint, admin_key, admin_secret)
    NodeMgr->>DB: UPDATE sandbox_node<br/>SET minio_endpoint=?, minio_admin_key=?
    NodeMgr-->>Sandbox: 配置保存成功
    
    loop 心跳循环 (每30秒)
        Sandbox->>NodeMgr: Heartbeat {summary: {active_workspaces, active_sandboxes}}
        NodeMgr->>DB: UPDATE last_heartbeat=NOW()
        NodeMgr-->>Sandbox: ACK
    end
    
    Note over NodeMgr,Sandbox: 如果90秒未收到心跳，标记为OFFLINE
```

**关键变更说明**：
1. **沙箱节点自签发 CA**：不再提交 CSR，而是上传已生成的节点 CA 证书公钥
2. **中心不签发证书**：仅接收和保存节点 CA 公钥，用于后续验证沙箱证书链
3. **心跳方向调整**：沙箱节点主动推送心跳，中心被动接收（不再主动 Ping）
4. **无需 Redis**：节点状态直接写入 MySQL，心跳数据可使用本地缓存（Caffeine）
5. **MinIO配置管理**：沙箱节点注册时上报MinIO访问信息，中心保存用于生成STS Token
6. **简化心跳消息**：只携带汇总信息，不携带详细资源指标

##### 3.1.2.3 数据库设计

**表：`sandbox_node`（沙箱节点主表）**

```sql
CREATE TABLE `sandbox_node` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '主键',
    `node_id`         VARCHAR(64) NOT NULL UNIQUE COMMENT '节点ID，如 rssbajff',
    `name`            VARCHAR(256) NOT NULL COMMENT '节点名称',
    `description`     TEXT COMMENT '节点描述',
    `token_hash`      VARCHAR(128) NOT NULL COMMENT 'bcrypt(deploy_token)，用于首次注册校验',
    `cert_status`     ENUM('UNCONFIGURED','CONFIGURED','EXPIRED') DEFAULT 'UNCONFIGURED' COMMENT '证书状态',
    `status`          ENUM('OFFLINE','ONLINE','SUSPENDED') DEFAULT 'OFFLINE' COMMENT '节点状态',
    `node_ca_cert`    TEXT COMMENT '节点CA证书 (PEM格式，自签发)',
    `node_ca_fingerprint` VARCHAR(128) COMMENT '节点CA证书指纹 SHA256',
    `version`         VARCHAR(64) COMMENT 'Agent 版本号',
    `labels`          JSON COMMENT '节点标签 {region, env, ...}',
    
    -- MinIO配置（新增）
    `minio_endpoint`  VARCHAR(512) COMMENT 'MinIO访问地址，如 https://minio.sandbox-node.com:9000',
    `minio_admin_key` VARCHAR(256) COMMENT 'MinIO admin access key（加密存储）',
    `minio_admin_secret` VARCHAR(512) COMMENT 'MinIO admin secret key（加密存储）',
    `minio_region`    VARCHAR(64) DEFAULT 'us-east-1' COMMENT 'MinIO region',
    
    `last_heartbeat`  DATETIME COMMENT '最近心跳时间',
    `gmt_create`      DATETIME DEFAULT CURRENT_TIMESTAMP,
    `gmt_modified`    DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX `idx_status` (`status`),
    INDEX `idx_cert_status` (`cert_status`),
    INDEX `idx_last_heartbeat` (`last_heartbeat`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='沙箱节点注册表';
```

**关键字段说明**：
- `node_ca_cert`：沙箱节点自签发的 CA 证书公钥，用于验证沙箱证书链
- `node_ca_fingerprint`：节点 CA 证书的 SHA256 指纹，用于快速校验
- `minio_endpoint`：沙箱节点部署的MinIO访问地址
- `minio_admin_key/secret`：MinIO管理员凭证，用于生成STS Token（需加密存储）

**移除的表**：
- ❌ `sandbox_node_metrics`：不再存储资源指标历史数据，改为按需调用沙箱节点API查询

##### 3.1.2.4 心跳与节点信息获取

**方案选择**：采用 **简化心跳** + **按需查询接口** 的模式。

1. **简化心跳消息**（每 30 秒）：
   - 只携带汇总信息（活跃工作空间数、活跃沙箱数）
   - 不携带详细资源指标（CPU/内存/磁盘）
   - 优点：减少心跳负载和流量；缺点：需要额外接口查询详细信息

2. **按需查询详细信息**（Admin/监控调用）：
   - 调用沙箱节点API：`GET /api/v1/nodes/{node_id}/metrics`
   - 返回实时资源指标（CPU/内存/磁盘/网络）
   - 返回沙箱列表和状态
   - 优点：实时性高，不存储历史数据；缺点：需要网络请求

**简化心跳消息定义**：

```json
{
  "node_id": "rssbajff",
  "status": "ONLINE",
  "version": "v1.2.0",
  "timestamp": 1732608000,
  "summary": {
    "active_workspaces": 3,
    "active_sandboxes": {
      "DEBUG": 2,
      "SELF_TEST": 1,
      "PRODUCTION": 0
    },
    "total_sandboxes": 3
  }
}
```

**按需查询API**（中心节点调用沙箱节点）：

```http
GET /api/v1/nodes/{node_id}/metrics
Authorization: Bearer {center_token}

Response:
{
  "node_id": "rssbajff",
  "resources": {
    "cpu_usage": 45.2,
    "mem_usage": 68.5,
    "disk_usage": 32.1,
    "network_in_mbps": 120.5,
    "network_out_mbps": 85.3
  },
  "sandboxes": [
    {
      "sandbox_id": "sb-debug-001",
      "type": "DEBUG",
      "status": "RUNNING",
      "cpu": "2",
      "memory": "4Gi"
    }
  ],
  "timestamp": 1732608000
}
```

##### 3.1.2.5 REST API 设计

**1. 创建沙箱节点**

```http
POST /api/v1/sandbox/nodes
Content-Type: application/json
Authorization: Bearer {admin_token}

Request Body:
{
  "name": "sandbox-prod-01",
  "description": "生产环境沙箱节点-杭州机房",
  "labels": {
    "region": "cn-hangzhou",
    "env": "production"
  }
}

Response (200 OK):
{
  "code": 0,
  "message": "success",
  "data": {
    "node_id": "rssbajff",
    "deploy_token": "zNV3SfEAZrIsInJ5JGfWb3sdLWc4QHvm",
    "expires_at": "2025-12-01T00:00:00Z"  // token 7天有效
  }
}

Error (400):
{
  "code": 40001,
  "message": "节点名称已存在"
}
```

**2. 查询节点详情**

```http
GET /api/v1/sandbox/nodes/{node_id}
Authorization: Bearer {admin_token}

Response (200 OK):
{
  "code": 0,
  "data": {
    "node_id": "rssbajff",
    "name": "sandbox-prod-01",
    "status": "ONLINE",
    "cert_status": "CONFIGURED",
    "version": "v1.2.3",
    "last_heartbeat": "2025-11-24T10:30:00Z",
    "metrics": {
      "cpu_usage": 45.2,
      "mem_usage": 68.5,
      "active_tasks": 3
    },
    "labels": {
      "region": "cn-hangzhou"
    },
    "created_at": "2025-11-20T08:00:00Z"
  }
}
```

**3. 查询节点列表（分页）**

```http
GET /api/v1/sandbox/nodes?page=1&size=20&status=ONLINE&region=cn-hangzhou

Response (200 OK):
{
  "code": 0,
  "data": {
    "total": 45,
    "page": 1,
    "size": 20,
    "nodes": [
      {
        "node_id": "rssbajff",
        "name": "sandbox-prod-01",
        "status": "ONLINE",
        "active_tasks": 3,
        "last_heartbeat": "2025-11-24T10:30:00Z"
      }
      // ...
    ]
  }
}
```

**4. 删除节点（需先停止所有任务）**

```http
DELETE /api/v1/sandbox/nodes/{node_id}?force=false
Authorization: Bearer {admin_token}

Response (200 OK):
{
  "code": 0,
  "message": "节点已删除"
}

Error (409):
{
  "code": 40901,
  "message": "节点仍有 2 个运行中任务，请先停止或使用 force=true"
}
```

##### 3.1.2.6 gRPC API 设计

```protobuf
syntax = "proto3";
package secretpad.sandbox.node;

// 节点注册与连接服务
service NodeService {
    // 节点首次注册（单次调用）
    rpc Register(RegisterRequest) returns (RegisterResponse);
    
    // 建立长连接（双向流）
    rpc Connect(stream NodeMessage) returns (stream CenterMessage);
    
    // 更新证书状态（证书配置完成后调用）
    rpc UpdateCertStatus(UpdateCertStatusRequest) returns (UpdateCertStatusResponse);

    // Web Terminal 隧道
    rpc StreamTerminal(stream TerminalFrame) returns (stream TerminalFrame);

    // 实时日志流
    rpc StreamLogs(LogRequest) returns (stream LogFrame);
}

message RegisterRequest {
    string node_id = 1;
    string deploy_token = 2;
    string csr_pem = 3;           // PKCS#10 格式
    string agent_version = 4;
    map<string, string> labels = 5;
}

message RegisterResponse {
    string cert_pem = 1;          // 签发的节点证书
    string ca_pem = 2;            // 中心 CA 证书
    int64 cert_expires_at = 3;    // 证书过期时间戳
    string node_id = 4;
}

message NodeMessage {
    oneof payload {
        NodeHeartbeat heartbeat = 1;
        CommandAck ack = 2;
        CertUploadNotify cert_notify = 3;
        ResultNotify result_notify = 4;
    }
}

message CenterMessage {
    oneof payload {
        NodeCommand command = 1;
        DataTransfer data = 2;
        ConfigUpdate config = 3;
    }
}

message NodeHeartbeat {
    string node_id = 1;
    NodeStatus status = 2;
    NodeMetrics metrics = 3;
    string version = 4;
    int64 timestamp = 5;
}

message CommandAck {
    string command_id = 1;
    bool success = 2;
    string message = 3;
    int64 timestamp = 4;
}
```

##### 3.1.2.7 异常处理与监控

**异常场景**：

| 场景 | 检测方式 | 处理策略 | 告警级别 |
|------|----------|----------|----------|
| 心跳超时 | 90秒未收到 Pong | 标记 OFFLINE，停止新任务调度 | WARNING |
| 证书过期 | 定时任务检查 `cert_expires_at` | 提前 30 天发送续期通知 | INFO |
| 连接断开 | gRPC 流异常 | 指数退避重连（1s, 2s, 4s...60s） | ERROR |
| Token 泄露 | 同一 token 多次注册 | 拒绝后续请求，冻结 node_id | CRITICAL |
| 资源耗尽 | CPU>90% 持续 5 分钟 | 暂停新任务调度，通知运维 | WARNING |

**监控指标（Prometheus）**：

```prometheus
# 节点在线数量
sandbox_node_online_total{region="cn-hangzhou"} 12

# 心跳延迟（毫秒）
sandbox_node_heartbeat_latency_ms{node_id="rssbajff",quantile="0.99"} 45

# 注册失败次数
sandbox_node_register_failed_total{reason="invalid_token"} 3

# 长连接数
sandbox_node_grpc_connections_active 12
```

##### 3.1.2.8 配置文件

**Node Manager 配置（application.yml）**

```yaml
sandbox:
  node-manager:
    # 证书签发配置
    ca:
      cert-path: /etc/secretpad/ca/ca.crt
      key-path: /etc/secretpad/ca/ca.key
      validity-days: 365
    
    # 心跳配置
    heartbeat:
      interval: 30s
      timeout: 90s
      max-missed: 3
    
    # Token 配置
    token:
      length: 32
      validity-days: 7
      bcrypt-rounds: 12
    
    # gRPC 配置
    grpc:
      port: 7443
      max-connections: 1000
      keepalive-time: 30s
      keepalive-timeout: 10s
```

---

#### 3.1.3 Sandbox Manager（沙箱管理器）

**说明**：本模块统一管理工作空间（Namespace）和沙箱（Pod）。

##### 3.1.3.1 功能职责

- **工作空间管理**：创建/删除K8s Namespace，设置资源配额
- **沙箱生命周期管理**：创建、启动、停止、删除沙箱Pod
- **类型转换**：处理DEBUG→SELF_TEST→PRODUCTION的沙箱类型转换
- **工件管理**：协调工件提交、版本管理、回滚操作
- **配置下发**：协调配置信息下发到沙箱节点
- **状态同步**：同步沙箱状态到数据库

##### 3.1.3.2 数据库设计

```sql
-- 沙箱实例表（合并workspace和workbench）
CREATE TABLE `sandbox_instance` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `sandbox_id`      VARCHAR(64) NOT NULL UNIQUE COMMENT '沙箱ID',
    `workspace_id`    VARCHAR(64) NOT NULL COMMENT '工作空间ID（逻辑概念）',
    `node_id`         VARCHAR(64) NOT NULL COMMENT '所在沙箱节点',
    `name`            VARCHAR(256) NOT NULL COMMENT '沙箱名称',
    `type`            ENUM('DEBUG','SELF_TEST','PRODUCTION') NOT NULL COMMENT '沙箱类型',
    `status`          ENUM('CREATING','RUNNING','SUCCESS','FAILED','STOPPED') DEFAULT 'CREATING',
    
    -- K8s资源信息
    `namespace`       VARCHAR(128) COMMENT 'K8s Namespace名称',
    `pod_name`        VARCHAR(128) COMMENT 'K8s Pod名称',
    
    -- 工件关联
    `artifact_id`     VARCHAR(64) COMMENT '关联的工件ID（自测/生产沙箱）',
    
    -- 证书信息
    `cert_fingerprint` VARCHAR(128) COMMENT '沙箱证书指纹',
    
    -- 资源配置
    `resources`       JSON COMMENT '{"cpu":"2","memory":"4Gi"}',
    
    -- 执行结果
    `exit_code`       INT COMMENT '退出码',
    `start_time`      DATETIME COMMENT '启动时间',
    `end_time`        DATETIME COMMENT '结束时间',
    
    `created_at`      DATETIME DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX `idx_workspace` (`workspace_id`),
    INDEX `idx_node` (`node_id`),
    INDEX `idx_type_status` (`type`, `status`),
    FOREIGN KEY (`node_id`) REFERENCES `sandbox_node`(`node_id`) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='沙箱实例表';

-- 工件表
CREATE TABLE `sandbox_artifacts` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `artifact_id`     VARCHAR(64) NOT NULL UNIQUE COMMENT '工件ID',
    `workspace_id`    VARCHAR(64) NOT NULL COMMENT '所属工作空间',
    `source_sandbox_id` VARCHAR(64) NOT NULL COMMENT '来源调试沙箱ID',
    `commit_message`  TEXT COMMENT '提交说明',
    `entry_command`   VARCHAR(512) DEFAULT '/bin/bash /work/code/run.sh' COMMENT '执行入口',
    
    -- MinIO存储信息
    `minio_path`      VARCHAR(512) NOT NULL COMMENT 'MinIO对象路径',
    `checksum`        VARCHAR(128) NOT NULL COMMENT 'SHA256校验和',
    `size_bytes`      BIGINT NOT NULL COMMENT '文件大小',
    
    `created_at`      DATETIME DEFAULT CURRENT_TIMESTAMP,
    `created_by`      VARCHAR(64) COMMENT '创建用户ID',
    
    INDEX `idx_workspace` (`workspace_id`),
    INDEX `idx_source_sandbox` (`source_sandbox_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='沙箱工件表';

-- 配置表（存储加密密钥）
CREATE TABLE `sandbox_config` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `config_id`       VARCHAR(64) NOT NULL UNIQUE COMMENT '配置ID',
    `sandbox_id`      VARCHAR(64) NOT NULL UNIQUE COMMENT '沙箱ID',
    
    -- 加密密钥
    `encrypted_keys`  JSON COMMENT '加密的数据密钥列表',
    
    -- MinIO配置
    `minio_config`    JSON COMMENT 'MinIO配置快照（包含STS Token）',
    
    `created_at`      DATETIME DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX `idx_sandbox` (`sandbox_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='沙箱配置表';
```

##### 3.1.3.3 核心流程（伪代码）

**创建调试沙箱**：

```
function CreateDebugSandbox(workspaceId, name, resources):
    1. 生成sandboxId和namespace名称
    2. 保存沙箱元数据到数据库（状态=CREATING）
    
    3. 调用沙箱节点API创建Namespace（如果不存在）:
       POST /api/v1/workspaces
       Body: {workspace_id, quota: resources}
    
    4. 调用沙箱节点API创建DEBUG类型Pod:
       POST /api/v1/workspaces/{workspace_id}/sandboxes
       Body: {
         sandbox_id,
         type: "DEBUG",
         resources: {cpu, memory}
       }
    
    5. 沙箱节点返回Pod信息和证书指纹
    6. 更新数据库（状态=RUNNING, pod_name, cert_fingerprint）
    7. 返回sandboxId和访问信息
```

**提交工件**：

```
function CommitArtifact(debugSandboxId, commitMessage):
    1. 验证沙箱类型为DEBUG且状态为RUNNING
    2. 生成artifactId
    
    3. 调用沙箱节点API打包工件:
       POST /api/v1/sandboxes/{sandbox_id}/commit
       Body: {commit_message}
    
    4. 沙箱节点打包/work/code目录并上传到MinIO
    5. 沙箱节点返回{artifact_id, minio_path, checksum, size}
    
    6. 保存工件元数据到数据库
    7. 返回artifactId
```

**转换为自测沙箱**：

```
function PromoteToSelfTest(debugSandboxId, artifactId):
    1. 查询调试沙箱信息（workspace_id, node_id, resources）
    2. 验证工件存在
    3. 生成新的selfTestSandboxId
    
    4. 调用沙箱节点API创建SELF_TEST类型Pod:
       POST /api/v1/workspaces/{workspace_id}/sandboxes
       Body: {
         sandbox_id: selfTestSandboxId,
         type: "SELF_TEST",
         artifact_id,
         resources
       }
    
    5. 保存新沙箱元数据到数据库
    6. Execution Monitor开始跟踪执行状态
    7. 返回selfTestSandboxId
```

**回滚到调试沙箱**：

```
function RollbackToDebug(currentSandboxId):
    1. 查询当前沙箱信息（workspace_id, artifact_id, resources）
    2. 生成新的debugSandboxId
    
    3. 调用沙箱节点API回滚:
       POST /api/v1/sandboxes/{current_sandbox_id}/rollback
    
    4. 沙箱节点:
       - 删除当前Pod
       - 创建新的DEBUG Pod
       - 加载工件到/work/code（可读写）
    
    5. 保存新沙箱元数据到数据库
    6. 返回新的debugSandboxId
```

##### 3.1.3.4 REST API设计

**沙箱管理API**：

| 方法 | 路径 | 功能 | 说明 |
|------|------|------|------|
| POST | `/api/v1/workspaces/{ws_id}/sandboxes` | 创建沙箱 | 创建DEBUG/SELF_TEST/PRODUCTION沙箱 |
| GET | `/api/v1/sandboxes/{sb_id}` | 查询沙箱详情 | 返回沙箱状态、资源、证书等信息 |
| GET | `/api/v1/sandboxes/{sb_id}/status` | 获取沙箱状态 | 实时查询沙箱执行状态 |
| GET | `/api/v1/sandboxes/{sb_id}/logs` | 获取沙箱日志 | 支持tail和follow参数 |
| DELETE | `/api/v1/sandboxes/{sb_id}` | 删除沙箱 | 删除Pod和相关资源 |

**工件管理API**：

| 方法 | 路径 | 功能 | 说明 |
|------|------|------|------|
| POST | `/api/v1/sandboxes/{sb_id}/commit` | 提交工件 | 从调试沙箱提交工件 |
| POST | `/api/v1/sandboxes/{sb_id}/promote` | 晋升沙箱 | DEBUG→SELF_TEST→PRODUCTION |
| POST | `/api/v1/sandboxes/{sb_id}/rollback` | 回滚沙箱 | 回滚到调试状态 |
| GET | `/api/v1/artifacts/{artifact_id}` | 查询工件详情 | 返回工件元数据 |

**工作空间管理API**：

| 方法 | 路径 | 功能 | 说明 |
|------|------|------|------|
| GET | `/api/v1/workspaces/{ws_id}/sandboxes` | 查询工作空间下的沙箱列表 | 支持类型和状态过滤 |
| DELETE | `/api/v1/workspaces/{ws_id}` | 删除工作空间 | 删除Namespace和所有沙箱 |

---

#### 3.1.4 Cert Manager（证书管理器）

##### 3.1.4.1 功能职责
- **节点CA接收**：接收沙箱节点上传的自签发节点 CA 证书，验证并存储。
- **工作台证书接收**：接收沙箱节点上传的工作台证书，验证证书链。
- **证书链验证**：验证工作台证书是否由节点 CA 签发，确保证书来源可信。
- **指纹管理**：计算并存储证书 SHA256 指纹，用于防篡改校验。
- **证书分发**：将工作台证书和节点 CA 证书分发给边缘节点，供数据加密使用。
- **过期监控**：监控证书有效期，提前 30 天通知续期。

##### 3.1.4.2 证书接收与验证流程

**流程概述**：
1. 沙箱节点首次注册时上传自签发的节点 CA 证书
2. 创建工作台时，沙箱节点生成工作台证书并上传
3. 中心验证证书链（工作台证书 ← 节点 CA）
4. 中心将证书分发给边缘节点

```mermaid
sequenceDiagram
    participant Agent as Sandbox Agent
    participant Pod as Workbench Pod
    participant CertMgr as Cert Manager
    participant DB as MySQL
    participant Edge as Edge Node
    
    %% 阶段1：节点CA上传（节点注册时）
    Note over Agent,CertMgr: 阶段1：节点CA证书上传
    Agent->>Agent: 生成自签发节点CA证书
    Agent->>CertMgr: gRPC UploadNodeCA(node_id, ca_cert_pem)
    CertMgr->>CertMgr: 解析CA证书
    CertMgr->>CertMgr: 计算CA指纹
    CertMgr->>DB: UPDATE sandbox_node<br/>SET node_ca_cert=?, node_ca_fingerprint=?
    CertMgr-->>Agent: 返回 {success, ca_fingerprint}
    
    %% 阶段2：工作台证书上传（创建工作台时）
    Note over Agent,CertMgr: 阶段2：工作台证书上传
    Agent->>Pod: 创建工作台Pod
    Pod->>Pod: 生成 RSA-4096 密钥对
    Pod->>Pod: 使用节点CA签发工作台证书
    Pod->>Pod: 写入 /mnt/certs/workbench_cert.pem
    Agent->>Agent: 读取工作台证书
    Agent->>CertMgr: gRPC UploadWorkbenchCert(workbench_id, cert_pem)
    
    %% 阶段3：证书链验证
    Note over CertMgr: 阶段3：证书链验证
    CertMgr->>DB: 查询节点CA证书
    CertMgr->>CertMgr: 验证工作台证书由节点CA签发
    CertMgr->>CertMgr: 验证证书有效期
    CertMgr->>CertMgr: 计算工作台证书指纹
    CertMgr->>DB: INSERT INTO sandbox_workbench_cert
    CertMgr-->>Agent: 返回 {success, cert_fingerprint}
    
    %% 阶段4：证书分发到边缘
    Note over CertMgr,Edge: 阶段4：证书分发
    CertMgr->>Edge: POST /edges/{edge_id}/data-requests/{id}/cert
    Note over CertMgr,Edge: Body: {workbench_cert, node_ca_cert, fingerprints}
    Edge->>Edge: 验证证书链
    Edge->>Edge: 保存证书公钥
    Edge-->>CertMgr: 200 OK
```

##### 3.1.4.3 证书链验证机制

**证书层级**：
```
沙箱节点 CA 证书（自签发，根证书）
  └── 工作台证书（节点 CA 签发）
```

**中心节点验证逻辑**：

```java
@Service
public class CertificateChainValidator {
    
    /**
     * 验证工作台证书链
     */
    public boolean validateWorkbenchCertificate(
        String workbenchCertPem,
        String nodeId
    ) throws Exception {
        
        // 1. 解析工作台证书
        X509Certificate workbenchCert = parseCertificate(workbenchCertPem);
        
        // 2. 从数据库获取节点 CA 证书
        SandboxNode node = sandboxNodeRepository.findByNodeId(nodeId);
        if (node == null || node.getNodeCaCert() == null) {
            log.error("节点不存在或未配置CA证书: {}", nodeId);
            return false;
        }
        
        X509Certificate nodeCaCert = parseCertificate(node.getNodeCaCert());
        
        // 3. 验证工作台证书是否由节点 CA 签发
        try {
            workbenchCert.verify(nodeCaCert.getPublicKey());
            log.info("工作台证书验证通过：由节点CA签发");
        } catch (Exception e) {
            log.error("工作台证书验证失败：未由节点CA签发", e);
            return false;
        }
        
        // 4. 验证证书有效期
        Date now = new Date();
        if (now.before(workbenchCert.getNotBefore()) || 
            now.after(workbenchCert.getNotAfter())) {
            log.error("证书已过期或未生效");
            return false;
        }
        
        // 5. 验证证书用途
        boolean[] keyUsage = workbenchCert.getKeyUsage();
        if (keyUsage == null || !keyUsage[0]) {  // digitalSignature
            log.error("证书用途不正确");
            return false;
        }
        
        // 6. 验证公钥算法和长度
        PublicKey publicKey = workbenchCert.getPublicKey();
        if (!"RSA".equals(publicKey.getAlgorithm())) {
            log.error("仅支持 RSA 算法");
            return false;
        }
        
        RSAPublicKey rsaKey = (RSAPublicKey) publicKey;
        if (rsaKey.getModulus().bitLength() < 4096) {
            log.error("密钥长度必须 >= 4096 位");
            return false;
        }
        
        log.info("证书链验证通过");
        return true;
    }
    
    /**
     * 计算证书指纹
     */
    public String calculateFingerprint(X509Certificate cert) throws Exception {
        MessageDigest md = MessageDigest.getInstance("SHA-256");
        byte[] der = cert.getEncoded();
        md.update(der);
        byte[] digest = md.digest();
        return "sha256:" + Hex.encodeHexString(digest);
    }
    
    /**
     * 解析 PEM 格式证书
     */
    private X509Certificate parseCertificate(String certPem) throws Exception {
        CertificateFactory cf = CertificateFactory.getInstance("X.509");
        ByteArrayInputStream bis = new ByteArrayInputStream(certPem.getBytes());
        return (X509Certificate) cf.generateCertificate(bis);
    }
}
```

**边缘节点验证逻辑**（边缘接收证书时）：

```java
@Service
public class EdgeCertificateValidator {
    
    /**
     * 边缘节点验证接收到的证书链
     */
    public boolean validateReceivedCertificate(
        String workbenchCertPem,
        String nodeCaCertPem,
        String expectedWorkbenchFingerprint,
        String expectedCaFingerprint
    ) throws Exception {
        
        // 1. 解析证书
        X509Certificate workbenchCert = parseCertificate(workbenchCertPem);
        X509Certificate nodeCaCert = parseCertificate(nodeCaCertPem);
        
        // 2. 验证节点 CA 证书指纹
        String actualCaFingerprint = calculateFingerprint(nodeCaCert);
        if (!actualCaFingerprint.equals(expectedCaFingerprint)) {
            log.error("节点CA证书指纹不匹配");
            return false;
        }
        
        // 3. 验证工作台证书是否由节点 CA 签发
        try {
            workbenchCert.verify(nodeCaCert.getPublicKey());
        } catch (Exception e) {
            log.error("工作台证书验证失败：未由节点CA签发", e);
            return false;
        }
        
        // 4. 验证工作台证书指纹
        String actualWorkbenchFingerprint = calculateFingerprint(workbenchCert);
        if (!actualWorkbenchFingerprint.equals(expectedWorkbenchFingerprint)) {
            log.error("工作台证书指纹不匹配");
            return false;
        }
        
        // 5. 验证证书有效期
        Date now = new Date();
        if (now.before(workbenchCert.getNotBefore()) || 
            now.after(workbenchCert.getNotAfter())) {
            log.error("证书已过期或未生效");
            return false;
        }
        
        log.info("证书链验证通过");
        return true;
    }
}
```

##### 3.1.4.4 数据库设计

**表：`sandbox_workbench_cert`（工作台证书表）**

```sql
CREATE TABLE `sandbox_workbench_cert` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `workbench_id`    VARCHAR(64) NOT NULL UNIQUE COMMENT '关联工作台',
    `node_id`         VARCHAR(64) NOT NULL COMMENT '关联沙箱节点',
    `cert_pem`        TEXT NOT NULL COMMENT '工作台证书内容 (PEM格式)',
    `public_key_pem`  TEXT NOT NULL COMMENT '公钥 (PEM格式)',
    `fingerprint`     VARCHAR(128) NOT NULL UNIQUE COMMENT 'SHA256 指纹',
    `algorithm`       VARCHAR(64) DEFAULT 'RSA-4096' COMMENT '算法',
    `issued_by`       VARCHAR(128) COMMENT '签发者（节点CA指纹）',
    `not_before`      DATETIME COMMENT '证书生效时间',
    `not_after`       DATETIME COMMENT '证书过期时间',
    `status`          ENUM('ACTIVE','EXPIRED','REVOKED') DEFAULT 'ACTIVE',
    `notified_edges`  JSON COMMENT '已通知的边缘节点列表',
    `gmt_create`      DATETIME DEFAULT CURRENT_TIMESTAMP,
    `gmt_modified`    DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX `idx_fingerprint` (`fingerprint`),
    INDEX `idx_expires` (`not_after`),
    INDEX `idx_status` (`status`),
    FOREIGN KEY (`workbench_id`) REFERENCES `sandbox_workbench`(`workbench_id`) ON DELETE CASCADE,
    FOREIGN KEY (`node_id`) REFERENCES `sandbox_node`(`node_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='工作台证书表';
```

**表：`sandbox_cert_distribution`（证书分发记录表）**

```sql
CREATE TABLE `sandbox_cert_distribution` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `workbench_id`    VARCHAR(64) NOT NULL COMMENT '关联工作台',
    `edge_id`         VARCHAR(64) NOT NULL COMMENT '边缘节点ID',
    `cert_fingerprint` VARCHAR(128) NOT NULL COMMENT '证书指纹',
    `status`          ENUM('PENDING','SUCCESS','FAILED') DEFAULT 'PENDING',
    `retry_count`     INT DEFAULT 0 COMMENT '重试次数',
    `error_message`   TEXT COMMENT '失败原因',
    `distributed_at`  DATETIME COMMENT '分发成功时间',
    `gmt_create`      DATETIME DEFAULT CURRENT_TIMESTAMP,
    
    INDEX `idx_workbench_edge` (`workbench_id`, `edge_id`),
    INDEX `idx_status` (`status`),
    FOREIGN KEY (`workbench_id`) REFERENCES `sandbox_workbench`(`workbench_id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='证书分发记录表';
```

##### 3.1.4.5 gRPC API 设计

```protobuf
service CertService {
    // 沙箱节点上传节点CA证书（节点注册时）
    rpc UploadNodeCA(UploadNodeCARequest) returns (UploadNodeCAResponse);
    
    // 沙箱节点上传工作台证书（创建工作台时）
    rpc UploadWorkbenchCert(UploadWorkbenchCertRequest) returns (UploadWorkbenchCertResponse);
    
    // 验证证书链（内部调用）
    rpc VerifyCertChain(VerifyCertChainRequest) returns (VerifyCertChainResponse);
}

message UploadNodeCARequest {
    string node_id = 1;
    string ca_cert_pem = 2;
    int64 not_before = 3;  // Unix timestamp
    int64 not_after = 4;   // Unix timestamp
}

message UploadNodeCAResponse {
    bool success = 1;
    string ca_fingerprint = 2;
    string message = 3;
}

message UploadWorkbenchCertRequest {
    string workbench_id = 1;
    string node_id = 2;
    string cert_pem = 3;
    string public_key_pem = 4;
    int64 not_before = 5;
    int64 not_after = 6;
}

message UploadWorkbenchCertResponse {
    bool success = 1;
    string cert_fingerprint = 2;
    string message = 3;
}

message VerifyCertChainRequest {
    string workbench_cert_pem = 1;
    string node_id = 2;
}

message VerifyCertChainResponse {
    bool valid = 1;
    string message = 2;
    CertChainInfo chain_info = 3;
}

message CertChainInfo {
    string workbench_fingerprint = 1;
    string ca_fingerprint = 2;
    int64 expires_at = 3;
}
```

##### 3.1.4.6 边缘回调接口

**中心调用边缘节点的证书分发接口**：

```http
POST /api/v1/edges/{edge_id}/data-requests/{request_id}/cert
Content-Type: application/json
Authorization: Bearer {center_token}
X-Signature: {HMAC-SHA256签名}

Request Body:
{
  "data_request_id": "req-abc123",
  "workbench_id": "wb-xyz789",
  "workbench_cert": {
    "cert_pem": "-----BEGIN CERTIFICATE-----\n...",
    "public_key_pem": "-----BEGIN PUBLIC KEY-----\n...",
    "fingerprint": "sha256:abc123...",
    "not_before": "2025-11-24T00:00:00Z",
    "not_after": "2026-11-24T00:00:00Z"
  },
  "node_ca_cert": {
    "cert_pem": "-----BEGIN CERTIFICATE-----\n...",
    "fingerprint": "sha256:def456..."
  },
  "callback_id": "cb-xyz789"
}

Response (200 OK):
{
  "code": 0,
  "message": "证书已接收并验证通过",
  "callback_id": "cb-xyz789"
}

Error (400):
{
  "code": 40001,
  "message": "证书链验证失败：工作台证书未由节点CA签发"
}

Error (500):
{
  "code": 50001,
  "message": "证书解析失败"
}
```

**重试策略**：
- 首次失败：1秒后重试
- 二次失败：5秒后重试
- 三次失败：30秒后重试
- 三次后仍失败：标记分发失败，写入审计日志，通知管理员

##### 3.1.4.7 证书指纹管理与防篡改

**防篡改措施**：

1. **证书指纹双向校验**
   - 中心下发证书时携带指纹
   - 边缘节点计算证书指纹并对比
   - 指纹不匹配则拒绝使用

2. **证书链完整性验证**
   - 验证工作台证书由节点 CA 签发
   - 验证节点 CA 在中心信任列表中
   - 任一环节失败则拒绝

3. **YAML 数字签名**（在 YAML Manager 中实现）
   - 中心节点使用 RSA 私钥对 YAML 签名
   - 边缘节点使用中心公钥验证签名
   - 签名不匹配则拒绝使用

4. **时间戳校验**
   - YAML 包含创建时间戳
   - 边缘节点检查时间戳是否在合理范围内（如 1 小时内）
   - 防止重放攻击

**证书更新流程**（提前 30 天）：

```mermaid
sequenceDiagram
    participant Center
    participant Agent
    participant Pod
    
    Center->>Center: 定时任务检测证书过期
    Center->>Agent: POST /workbenches/{id}/renew-cert
    
    Agent->>Pod: 通知续期
    Pod->>Pod: 生成新密钥对
    Pod->>Pod: 使用节点CA签发新证书
    Agent->>Agent: 读取新证书
    Agent->>Center: UploadWorkbenchCert(new_cert)
    
    Center->>Center: 验证新证书链
    Center->>Center: 更新数据库
    Center->>Center: 生成新 YAML
    Center->>Center: 通知所有相关边缘节点
```

##### 3.1.4.8 异常处理与监控

**异常场景**：

| 场景 | 检测方式 | 处理策略 | 告警级别 |
|------|----------|----------|----------|
| 证书链验证失败 | 工作台证书无法通过节点CA验证 | 拒绝证书上传，通知沙箱节点 | CRITICAL |
| 证书指纹不匹配 | 计算指纹与上报指纹不一致 | 拒绝证书，标记节点异常 | CRITICAL |
| 证书即将过期 | 定时任务检查 `not_after` | 提前 30 天通知续期 | WARNING |
| 证书已过期 | 边缘节点使用时检查 | 拒绝使用，要求更新 | ERROR |
| 分发失败 | 边缘节点回调失败 | 重试 3 次，记录失败原因 | ERROR |
| 节点CA变更 | 节点上传新CA | 验证后更新，通知所有工作台续期 | WARNING |

**监控指标（Prometheus）**：

```prometheus
# 证书上传成功/失败次数
sandbox_cert_upload_total{type="node_ca|workbench",status="success|failed"} 10

# 证书链验证耗时
sandbox_cert_validation_duration_seconds{quantile="0.99"} 0.05

# 证书分发成功率
sandbox_cert_distribution_success_rate{edge_id="edge-1"} 0.98

# 即将过期的证书数量
sandbox_cert_expiring_soon_total{days="30"} 5

# 证书验证失败次数
sandbox_cert_validation_failed_total{reason="chain_invalid|expired|fingerprint_mismatch"} 2
```

---

#### 3.1.5 MinIO Manager（对象存储管理器）

##### 3.1.5.1 功能职责

- **MinIO连接配置管理**：管理沙箱节点上报的MinIO访问信息
- **STS Token生成**：为不同角色生成临时访问凭证
- **权限策略管理**：定义和管理不同角色的访问权限
- **Bucket管理**：确保必要的Bucket存在并配置正确

##### 3.1.5.2 STS Token生成流程

```
function GenerateSTSToken(role, duration):
    1. 根据角色确定权限策略:
       - data_provider: 只能上传到sandbox-data/raw/{edge_id}/
       - result_receiver: 只能下载sandbox-results/encrypted/
       - sandbox_node: 全部权限
    
    2. 查询MinIO admin凭证（从sandbox_node表）
    3. 使用MinIO SDK生成STS Token:
       - accessKey: temp_xxx
       - secretKey: temp_yyy
       - sessionToken: token_zzz
       - expiration: 当前时间 + duration
       - policy: 根据角色生成的策略
    
    4. 返回临时凭证
```

##### 3.1.5.3 权限策略模板

```json
{
  "data_provider": {
    "Version": "2012-10-17",
    "Statement": [{
      "Effect": "Allow",
      "Action": ["s3:PutObject"],
      "Resource": ["arn:aws:s3:::sandbox-data/raw/${edge_id}/*"]
    }]
  },
  "result_receiver": {
    "Version": "2012-10-17",
    "Statement": [{
      "Effect": "Allow",
      "Action": ["s3:GetObject"],
      "Resource": ["arn:aws:s3:::sandbox-results/encrypted/${workspace_id}/*"]
    }]
  },
  "sandbox_node": {
    "Version": "2012-10-17",
    "Statement": [{
      "Effect": "Allow",
      "Action": ["s3:*"],
      "Resource": ["arn:aws:s3:::*"]
    }]
  }
}
```

##### 3.1.5.4 REST API设计

| 方法 | 路径 | 功能 | 说明 |
|------|------|------|------|
| POST | `/api/v1/minio/sts-tokens` | 生成STS Token | 为边缘节点或沙箱节点生成临时凭证 |
| GET | `/api/v1/minio/config` | 查询MinIO配置 | 返回endpoint等配置信息 |

---

#### 3.1.6 Execution Monitor（执行监控器）

##### 3.1.6.1 功能职责

- **执行状态跟踪**：轮询沙箱节点API，获取自测/生产沙箱的执行状态
- **结果收集**：收集执行结果和日志
- **状态更新**：更新数据库中的沙箱状态
- **失败重试**：可选的失败重试逻辑

##### 3.1.6.2 监控流程（伪代码）

```
function MonitorExecution(sandboxId):
    启动定时任务（每10秒）:
        1. 查询沙箱信息（node_id, pod_name）
        2. 调用沙箱节点API查询状态:
           GET /api/v1/sandboxes/{sandbox_id}/status
        
        3. 根据返回状态更新数据库:
           if status == "SUCCESS":
               更新sandbox_instance状态为SUCCESS
               更新exit_code和end_time
               停止监控
           
           if status == "FAILED":
               更新sandbox_instance状态为FAILED
               更新exit_code和end_time
               记录错误日志
               停止监控
           
           if status == "RUNNING":
               继续监控
```

---

#### 3.1.7 Edge Coordinator（边缘协调器）

##### 3.1.7.1 功能职责

- **数据请求下发**：向边缘节点下发数据请求（包含沙箱证书）
- **上传完成通知接收**：接收边缘节点的上传完成回调
- **多方协调**：协调多个边缘节点的数据上传

##### 3.1.7.2 边缘节点通知流程

```
function HandleUploadComplete(uploadId, edgeId, uploadInfo):
    1. 验证uploadId和edgeId的合法性
    2. 验证上传文件的完整性（checksum）
    
    3. 保存上传信息到数据库:
       - minio_path
       - checksum
       - size
       - encrypted_aes_key
    
    4. 检查是否所有边缘节点都已上传完成
    5. 如果全部完成，调用沙箱节点API下发配置:
       POST /api/v1/sandboxes/{sandbox_id}/config
       Body: {
         encrypted_keys: [...],
         minio_config: {...}
       }
    
    6. 更新沙箱状态为READY
    7. 返回成功响应
```

##### 3.1.7.3 REST API设计

| 方法 | 路径 | 功能 | 说明 |
|------|------|------|------|
| POST | `/api/v1/data-uploads/{upload_id}/complete` | 接收上传完成通知 | 边缘节点回调此接口 |
| GET | `/api/v1/data-uploads/{upload_id}/status` | 查询上传状态 | 查询多方上传进度 |

---

### 3.2 边缘节点服务 (Edge Service / SecretPad-Edge)

#### 3.2.1 架构设计

边缘节点服务负责数据的安全封装和结果接收。采用**简化架构**，核心模块包括：

| 模块 | 职责 | 技术栈 | 说明 |
|------|------|--------|------|
| **Data Provider** | 数据提供方功能，加密数据并上传到MinIO | Spring Boot + MinIO SDK | 生成AES密钥，使用沙箱证书公钥加密 |
| **Result Receiver** | 结果接收方功能，从MinIO下载加密结果 | Spring Boot + MinIO SDK | 使用STS Token临时访问MinIO |
| **Encryption Service** | 加密服务，生成AES密钥，加密数据 | Spring Boot + JCE | AES-256-GCM加密 |
| **MinIO Client** | MinIO客户端，临时连接MinIO | MinIO SDK | 使用STS Token，用完即释放 |

**架构特点**：
1. **简化模块**：只保留核心的数据提供和结果接收功能
2. **临时连接**：与MinIO建立临时连接，使用STS Token，用完即释放
3. **主动回调**：上传完成后主动回调中心节点API
4. **无状态设计**：不维护复杂的状态机，简化为待处理→处理中→已完成

#### 3.2.2 数据库设计（简化）

```sql
-- 数据请求表
CREATE TABLE `data_requests` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `request_id`      VARCHAR(64) NOT NULL UNIQUE COMMENT '请求ID',
    `workspace_id`    VARCHAR(64) NOT NULL COMMENT '工作空间ID',
    `sandbox_cert_fingerprint` VARCHAR(128) COMMENT '沙箱证书指纹',
    `status`          ENUM('PENDING','PROCESSING','COMPLETED','FAILED') DEFAULT 'PENDING',
    `created_at`      DATETIME DEFAULT CURRENT_TIMESTAMP,
    `updated_at`      DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    INDEX `idx_status` (`status`),
    INDEX `idx_workspace` (`workspace_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='数据请求表';

-- 证书缓存表
CREATE TABLE `cert_cache` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `cert_id`         VARCHAR(64) NOT NULL UNIQUE COMMENT '证书ID',
    `sandbox_cert`    TEXT COMMENT '沙箱证书（PEM格式）',
    `node_ca_cert`    TEXT COMMENT '节点CA证书',
    `fingerprint`     VARCHAR(128) COMMENT '证书指纹',
    `expires_at`      DATETIME COMMENT '过期时间',
    `created_at`      DATETIME DEFAULT CURRENT_TIMESTAMP,
    
    INDEX `idx_fingerprint` (`fingerprint`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='证书缓存表';

-- 上传记录表
CREATE TABLE `upload_records` (
    `id`              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `upload_id`       VARCHAR(64) NOT NULL UNIQUE COMMENT '上传ID',
    `request_id`      VARCHAR(64) NOT NULL COMMENT '关联请求ID',
    `minio_path`      VARCHAR(512) NOT NULL COMMENT 'MinIO对象路径',
    `checksum`        VARCHAR(128) NOT NULL COMMENT 'SHA256校验和',
    `size_bytes`      BIGINT NOT NULL COMMENT '文件大小',
    `uploaded_at`     DATETIME DEFAULT CURRENT_TIMESTAMP,
    
    INDEX `idx_request` (`request_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='上传记录表';
```

#### 3.2.3 MinIO临时连接方案

**连接模式**：边缘节点不维护MinIO长连接，采用**临时连接**模式。

**STS Token获取流程**：

```
function GetMinIOSTSToken(role):
    1. 边缘节点调用中心节点API:
       POST /api/v1/minio/sts-tokens
       Body: {
         "edge_id": "edge-001",
         "role": "data_provider",  // 或 "result_receiver"
         "duration": 1800  // 30分钟
       }
    
    2. 中心节点生成STS Token:
       - 使用MinIO admin凭证
       - 根据role生成权限策略
       - 设置有效期
    
    3. 返回临时凭证:
       {
         "access_key": "temp_access_key",
         "secret_key": "temp_secret_key",
         "session_token": "session_token",
         "expiration": "2025-11-27T10:30:00Z",
         "endpoint": "https://minio.sandbox-node.com:9000"
       }
    
    4. 边缘节点使用临时凭证创建MinIO客户端
    5. 完成上传/下载后释放连接
```

#### 3.2.4 数据上传流程（伪代码）

**数据提供方上传流程**：

```
function UploadEncryptedData(requestId, dataPath):
    1. 查询数据请求，获取沙箱证书:
       request = QueryDataRequest(requestId)
       sandboxCert = QueryCertCache(request.cert_fingerprint)
    
    2. 生成AES密钥:
       aesDataKey = GenerateAES256Key()
    
    3. 加密数据文件:
       plainData = ReadFile(dataPath)
       encryptedData = AES_GCM_Encrypt(plainData, aesDataKey)
    
    4. 使用沙箱证书公钥加密AES密钥:
       sandboxPublicKey = ExtractPublicKey(sandboxCert)
       encryptedAESKey = RSA_OAEP_Encrypt(aesDataKey, sandboxPublicKey)
    
    5. 计算校验和:
       checksum = SHA256(encryptedData)
    
    6. 向中心节点请求STS Token:
       stsToken = GetMinIOSTSToken("data_provider")
    
    7. 创建MinIO客户端（使用STS Token）:
       minioClient = CreateMinIOClient(
         endpoint: stsToken.endpoint,
         accessKey: stsToken.access_key,
         secretKey: stsToken.secret_key,
         sessionToken: stsToken.session_token
       )
    
    8. 上传加密数据到MinIO:
       minioPath = "sandbox-data/raw/" + edgeId + "/" + requestId + "/data.csv.enc"
       minioClient.PutObject(
         bucket: "sandbox-data",
         path: minioPath,
         data: encryptedData
       )
    
    9. 释放MinIO连接
    
    10. 调用中心节点API通知上传完成:
        POST /api/v1/data-uploads/{upload_id}/complete
        Body: {
          "edge_id": edgeId,
          "upload_id": GenerateUUID(),
          "request_id": requestId,
          "minio_path": minioPath,
          "checksum": checksum,
          "size": len(encryptedData),
          "encrypted_aes_key": Base64Encode(encryptedAESKey)
        }
    
    11. 更新本地数据库状态为COMPLETED
```

#### 3.2.5 结果下载流程（伪代码）

**结果接收方下载流程**：

```
function DownloadEncryptedResult(workspaceId, resultId):
    1. 向中心节点请求STS Token:
       stsToken = GetMinIOSTSToken("result_receiver")
    
    2. 创建MinIO客户端（使用STS Token）:
       minioClient = CreateMinIOClient(stsToken)
    
    3. 从MinIO下载加密结果:
       minioPath = "sandbox-results/encrypted/" + workspaceId + "/" + resultId + "/result.csv.enc"
       encryptedResult = minioClient.GetObject(
         bucket: "sandbox-results",
         path: minioPath
       )
    
    4. 验证校验和:
       actualChecksum = SHA256(encryptedResult)
       expectedChecksum = QueryExpectedChecksum(resultId)
       if actualChecksum != expectedChecksum:
           return Error("Checksum mismatch")
    
    5. 保存到本地:
       localPath = "/data/results/" + resultId + ".enc"
       WriteFile(localPath, encryptedResult)
    
    6. 释放MinIO连接
    
    7. 返回本地文件路径
```

#### 3.2.6 权限控制

**数据提供方权限**：
- 只能上传到 `sandbox-data/raw/{edge_id}/` 路径
- 不能读取其他边缘节点的数据
- 不能访问结果数据
- STS Token有效期30分钟

**结果接收方权限**：
- 只能下载 `sandbox-results/encrypted/{workspace_id}/` 路径
- 不能访问原始数据
- 不能上传数据
- STS Token有效期30分钟

**权限策略示例**：

```json
{
  "data_provider_policy": {
    "Version": "2012-10-17",
    "Statement": [{
      "Effect": "Allow",
      "Action": ["s3:PutObject"],
      "Resource": ["arn:aws:s3:::sandbox-data/raw/${edge_id}/*"]
    }]
  },
  "result_receiver_policy": {
    "Version": "2012-10-17",
    "Statement": [{
      "Effect": "Allow",
      "Action": ["s3:GetObject"],
      "Resource": ["arn:aws:s3:::sandbox-results/encrypted/${workspace_id}/*"]
    }]
  }
}
```

#### 3.2.7 REST API设计

**数据请求接收API**（中心节点调用）：

| 方法 | 路径 | 功能 | 说明 |
|------|------|------|------|
| POST | `/api/v1/data-requests/{request_id}/cert` | 接收沙箱证书 | 中心节点下发沙箱证书 |
| GET | `/api/v1/data-requests/{request_id}` | 查询请求详情 | 查询请求状态 |

**中心节点回调API**（边缘节点调用中心）：

| 方法 | 路径 | 功能 | 说明 |
|------|------|------|------|
| POST | `/api/v1/minio/sts-tokens` | 请求STS Token | 获取临时MinIO访问凭证 |
| POST | `/api/v1/data-uploads/{upload_id}/complete` | 通知上传完成 | 边缘节点上传完成后回调 |

#### 3.2.8 证书接收与验证流程

```
function ReceiveSandboxCert(requestId, certData):
    1. 验证证书链:
       - 验证节点CA指纹
       - 验证沙箱证书由节点CA签发
       - 验证证书有效期
       - 验证证书指纹
    
    2. 如果验证通过:
       - 提取沙箱公钥
       - 保存证书到cert_cache表
       - 更新数据请求状态为PROCESSING
       - 返回200 OK
       - 开始生成AES密钥和加密数据
    
    3. 如果验证失败:
       - 记录审计日志
       - 更新数据请求状态为FAILED
       - 返回400 Bad Request
```

#### 3.2.9 配置示例

```yaml
edge:
  node_id: "edge-001"
  center_endpoint: "https://center.privcalc.com"
  
  # 数据目录
  data_root: "/data/edge"
  
  # 重试策略
  retry_policy:
    max_attempts: 3
    backoff: [1s, 3s, 5s]
  
  # 日志配置
  logging:
    level: "info"
    audit_enabled: true
    audit_file: "/var/log/edge/audit.log"
```

---

### 3.3 MinIO架构设计

#### 3.3.1 部署方案

**单个MinIO实例**：
- 部署在沙箱节点服务器
- 所有角色（中心、边缘、沙箱）通过网络访问同一个MinIO实例
- 使用STS Token进行细粒度权限控制

**网络访问拓扑**：

```
中心节点 ──HTTPS──> MinIO (沙箱节点服务器)
                      ↑
边缘节点 ──HTTPS──────┘
                      ↑
沙箱Agent ──本地──────┘ (localhost:9000)
```

#### 3.3.2 Bucket结构

```
sandbox-data/          # 原始加密数据
├── raw/
│   ├── edge-001/
│   │   └── request-123/
│   │       └── data.csv.enc
│   └── edge-002/
│       └── request-456/
│           └── data.csv.enc

sandbox-artifacts/     # 工件存储
├── workspace-001/
│   ├── artifact-001.tar.gz
│   └── artifact-002.tar.gz

sandbox-results/       # 加密结果
├── encrypted/
│   ├── workspace-001/
│   │   └── result-001/
│   │       ├── result.csv.enc
│   │       └── manifest.json
```

#### 3.3.3 STS Token生成

**中心节点生成STS Token的流程**：

```
function GenerateSTSToken(role, edgeId, workspaceId, duration):
    1. 查询MinIO admin凭证（从sandbox_node表）
    2. 根据role生成权限策略:
       if role == "data_provider":
           policy = DataProviderPolicy(edgeId)
       else if role == "result_receiver":
           policy = ResultReceiverPolicy(workspaceId)
       else if role == "sandbox_node":
           policy = FullAccessPolicy()
    
    3. 使用MinIO SDK生成STS Token:
       credentials = minioAdmin.AssumeRole(
         policy: policy,
         durationSeconds: duration
       )
    
    4. 返回临时凭证:
       return {
         access_key: credentials.AccessKey,
         secret_key: credentials.SecretKey,
         session_token: credentials.SessionToken,
         expiration: credentials.Expiration,
         endpoint: minioEndpoint
       }
```

---

### 3.4 沙箱节点服务 (Sandbox Node Service)

沙箱节点采用 **Go 语言**实现，负责管理沙箱的完整生命周期，包括**调试沙箱**、**自测沙箱**、**生产沙箱**三种类型的创建、运行、转换和回滚。核心模块包括：**Sandbox Agent**（通信网关与API服务）、**Lifecycle Manager**（生命周期管理）、**Terminal Proxy**（Web终端代理）、**Artifact Manager**（工件管理）、**Data Manager**（数据管理）。

#### 3.4.1 架构设计

**模块组成**：

| 模块 | 职责 | 技术栈 | 部署形态 |
|------|------|--------|----------|
| **Sandbox Agent** | 节点注册、gRPC通信、REST API网关、心跳上报 | Go + gRPC + Gin | DaemonSet (每节点1个) |
| **Lifecycle Manager** | 沙箱生命周期管理、Pod创建/删除、状态转换、回滚 | Go + client-go | 内嵌在 Agent 进程 |
| **Terminal Proxy** | WebSocket代理到Pod Exec，支持前端Terminal控制台 | Go + gorilla/websocket + client-go | 独立服务（同节点部署） |
| **Artifact Manager** | 工件打包、上传MinIO、下载、版本管理 | Go + MinIO SDK | 内嵌在 Agent 进程 |
| **Data Manager** | 从中心MinIO下载加密数据、解密、挂载到Pod | Go + MinIO SDK | 内嵌在 Agent 进程 |

**进程架构**：

```
sandbox-agent (主进程)
├── gRPC Client (连接中心)
│   ├── Register() - 节点注册
│   ├── Connect() - 双向流
│   └── Heartbeat() - 心跳上报
├── REST API Server (Gin, :9000)
│   ├── POST /api/v1/workspaces/{ws_id}/sandboxes - 创建沙箱
│   ├── POST /api/v1/sandboxes/{sb_id}/commit - 提交工件
│   ├── POST /api/v1/sandboxes/{sb_id}/rollback - 回滚到调试
│   ├── GET /api/v1/sandboxes/{sb_id}/status - 获取状态
│   ├── GET /api/v1/sandboxes/{sb_id}/logs - 获取日志
│   └── DELETE /api/v1/sandboxes/{sb_id} - 删除沙箱
├── Lifecycle Manager (Goroutine Pool)
│   ├── Sandbox Controller - 创建/删除/转换沙箱
│   ├── Pod Watcher - 监听Pod状态变化
│   └── State Machine - 管理沙箱状态转换
├── Artifact Manager
│   ├── Packager - 打包/work/code目录
│   ├── Uploader - 上传到MinIO
│   └── Downloader - 下载并解压工件
├── Data Manager
│   ├── MinIO Client - 连接中心MinIO
│   ├── Decryptor - 解密数据
│   └── Mount Handler - 挂载数据到Pod
└── Metrics Exporter (Prometheus)
    ├── /metrics (HTTP 9090)
    └── 指标采集 (CPU/Mem/Sandbox/Pod)

terminal-proxy (独立进程)
├── WebSocket Server (:8080)
│   ├── /terminal/{sandbox_id} - Terminal连接端点
│   └── Token验证
└── Exec Bridge (client-go)
    ├── SPDY Executor - 连接K8s API
    └── Stream Multiplexer - 双向流转发
```

**沙箱类型与生命周期**：

```
┌─────────────────┐
│   调试沙箱       │  特点：
│  (Debug)        │  - 支持前端Terminal交互
│                 │  - 用户可编写/调试代码
│                 │  - /work/code可读写
└────────┬────────┘
         │ 提交工件 (Commit)
         ▼
┌─────────────────┐
│   自测沙箱       │  特点：
│  (Self-Test)    │  - 新建Pod，加载工件
│                 │  - 自动执行run.sh
│                 │  - /work/code只读
└────────┬────────┘  - 不支持Terminal
         │ 测试通过
         ▼
┌─────────────────┐
│   生产沙箱       │  特点：
│  (Production)   │  - 新建Pod，加载工件
│                 │  - 自动执行run.sh
│                 │  - /work/code只读
└─────────────────┘  - 处理生产数据
         │
         │ 回滚 (Rollback)
         └──────────────────────┐
                                ▼
                        重新创建调试沙箱
                        (加载已提交的工件)
```

---

#### 3.4.2 Sandbox Agent（通信网关与API服务）

##### 3.4.2.1 功能职责

- **节点注册**：首次启动时向中心注册，获取签发的节点证书
- **长连接维护**：建立 mTLS 双向流，复用通道传输心跳、指令
- **REST API网关**：暴露HTTP API供中心节点调用（沙箱创建、状态查询、日志获取等）
- **沙箱生命周期管理**：协调Lifecycle Manager创建/删除/转换沙箱
- **工件管理**：协调Artifact Manager打包、上传、下载工件
- **数据管理**：协调Data Manager下载和解密数据
- **心跳上报**：每30秒上报节点状态、资源使用率、活跃沙箱数
- **证书管理**：管理节点证书生命周期，提前30天自动续期

##### 3.4.2.2 注册与启动流程

```mermaid
sequenceDiagram
    participant Admin
    participant K8s
    participant Agent
    participant Center
    participant LifecycleMgr as Lifecycle Manager
    
    Admin->>Admin: 执行 deploy.sh -i rssbajff -t zNV...
    Admin->>K8s: kubectl apply -f sandbox-agent.yaml
    K8s->>Agent: 启动 Pod (挂载 ConfigMap)
    
    Agent->>Agent: 读取 /etc/sandbox/config.yaml
    Agent->>Agent: 生成 RSA-4096 密钥对
    Agent->>Agent: 生成 CSR (CN=sandbox-rssbajff)
    
    Agent->>Center: gRPC Register(node_id, token, csr)
    Center->>Center: 校验 token，签发证书
    Center-->>Agent: 返回 {cert_pem, ca_pem}
    
    Agent->>Agent: 保存证书到 /etc/sandbox/certs/node.crt
    Agent->>Agent: 加载证书，建立 mTLS 连接
    
    Agent->>Center: gRPC Connect (双向流)
    Center-->>Agent: 连接成功
    
    Agent->>LifecycleMgr: 启动 Lifecycle Manager
    Agent->>Agent: 启动 Artifact Manager
    Agent->>Agent: 启动 Data Manager
    Agent->>Agent: 启动 REST API Server (:9000)
    Agent->>Agent: 启动 Metrics Exporter (:9090)
    
    loop 心跳循环 (每30秒)
        Agent->>Agent: 采集系统指标（CPU/Mem/活跃沙箱数）
        Agent->>Center: 发送 NodeHeartbeat
        Center-->>Agent: ACK
    end
```

##### 3.4.2.3 配置文件设计

**文件路径**：`/etc/sandbox/config.yaml`

```yaml
# 节点基础配置
node:
  node_id: "rssbajff"                    # 节点ID（部署时注入）
  deploy_token: "zNV3SfEAZrIsInJ5JGfWb3sdLWc4QHvm"  # 一次性 token
  labels:
    region: "cn-hangzhou"
    env: "production"

# 中心连接配置
center:
  endpoint: "grpcs://center.privcalc.com:7443"
  ca_file: "/etc/sandbox/ca/ca.crt"
  timeout: "30s"
  retry:
    max_attempts: 5
    backoff: [1s, 2s, 4s, 8s, 16s]

# 心跳配置
heartbeat:
  interval: "30s"
  timeout: "90s"

# 运行时配置
runtime:
  kata_runtime_class: "kata-qemu"
  tee_runtime_class: "tdx-qemu"
  default_runtime: "kata"
  pod_namespace_prefix: "sandbox-ws-"    # Namespace前缀

# 存储配置（连接中心MinIO）
storage:
  minio_endpoint: "https://minio.privcalc.com:9000"  # 中心MinIO地址
  minio_use_ssl: true
  artifact_bucket: "sandbox-artifacts"   # 工件存储桶
  data_bucket: "sandbox-data"            # 数据存储桶
  sandbox_root: "/opt/sandbox"           # 沙箱根目录

# API服务配置
api:
  listen_addr: ":9000"
  tls_enabled: false
  cors_enabled: true

# 监控配置
metrics:
  enabled: true
  port: 9090
  path: "/metrics"

# 日志配置
logging:
  level: "info"
  format: "json"
  output: "/var/log/sandbox/agent.log"
```

##### 3.4.2.4 核心流程（伪代码）

**启动流程**：

```
function Start():
    1. 加载配置文件 /etc/sandbox/config.yaml
    2. 如果没有节点证书:
        - 生成 RSA-4096 密钥对和 CSR
        - 调用中心 gRPC Register 接口
        - 保存签发的证书到 /etc/sandbox/certs/
    3. 使用证书建立 mTLS gRPC 连接到中心
    4. 启动子模块:
        - Lifecycle Manager (管理沙箱生命周期)
        - Artifact Manager (管理工件)
        - Data Manager (管理数据)
        - REST API Server (监听 :9000)
        - Metrics Exporter (监听 :9090)
    5. 启动心跳协程 (每30秒上报状态)
    6. 进入主循环，等待退出信号
```

**心跳上报**：

```
function HeartbeatLoop():
    每30秒执行:
        1. 采集系统指标:
            - CPU使用率
            - 内存使用率
            - 磁盘使用率
            - 活跃沙箱数量
        2. 构造 NodeHeartbeat 消息
        3. 通过 gRPC 流发送到中心
        4. 如果发送失败，触发重连逻辑
```

**REST API处理**：

```
function HandleAPIRequest(request):
    根据请求路径分发:
        POST /api/v1/workspaces/{ws_id}/sandboxes:
            -> lifecycleManager.CreateSandbox()
        
        POST /api/v1/sandboxes/{sb_id}/commit:
            -> artifactManager.CommitArtifact()
        
        POST /api/v1/sandboxes/{sb_id}/rollback:
            -> lifecycleManager.RollbackToDebug()
        
        GET /api/v1/sandboxes/{sb_id}/status:
            -> lifecycleManager.GetSandboxStatus()
        
        GET /api/v1/sandboxes/{sb_id}/logs:
            -> lifecycleManager.GetPodLogs()
        
        DELETE /api/v1/sandboxes/{sb_id}:
            -> lifecycleManager.DeleteSandbox()
```

##### 3.4.2.5 REST API端点设计

**沙箱管理API**：

| 方法 | 路径 | 功能 | 请求体 | 响应 |
|------|------|------|--------|------|
| POST | `/api/v1/workspaces/{ws_id}/sandboxes` | 创建沙箱 | `{sandbox_id, type, resources, artifact_id?}` | `{success, pod_name, cert_fingerprint}` |
| DELETE | `/api/v1/sandboxes/{sb_id}` | 删除沙箱 | - | `{success}` |
| GET | `/api/v1/sandboxes/{sb_id}/status` | 获取状态 | - | `{status, exit_code, start_time, end_time}` |
| GET | `/api/v1/sandboxes/{sb_id}/logs` | 获取日志 | `?tail=100&follow=false` | `{logs}` |

**工件管理API**：

| 方法 | 路径 | 功能 | 请求体 | 响应 |
|------|------|------|--------|------|
| POST | `/api/v1/sandboxes/{sb_id}/commit` | 提交工件 | `{commit_message, entry_command}` | `{artifact_id, size}` |
| POST | `/api/v1/sandboxes/{sb_id}/rollback` | 回滚到调试 | - | `{new_sandbox_id, artifact_id}` |

**健康检查API**：

| 方法 | 路径 | 功能 | 响应 |
|------|------|------|------|
| GET | `/health` | 健康检查 | `{status: "ok"}` |
| GET | `/metrics` | Prometheus指标 | Prometheus格式 |

##### 3.4.2.6 监控指标

**Prometheus 指标**：

```
# 心跳延迟
sandbox_agent_heartbeat_latency_seconds{node_id="rssbajff"}

# API请求耗时
sandbox_agent_api_duration_seconds{method="POST", path="/sandboxes", status="200"}

# 连接状态
sandbox_agent_connection_status{node_id="rssbajff"} 1

# 活跃沙箱数
sandbox_agent_active_sandboxes{node_id="rssbajff", type="DEBUG|SELF_TEST|PRODUCTION"}

# 沙箱创建成功率
sandbox_agent_sandbox_create_success_rate{node_id="rssbajff"}

# 工件上传成功率
sandbox_agent_artifact_upload_success_rate{node_id="rssbajff"}
```

---

#### 3.4.3 Lifecycle Manager（沙箱生命周期管理器）

##### 3.4.3.1 功能职责

- **沙箱创建**：根据类型（DEBUG/SELF_TEST/PRODUCTION）创建不同配置的Pod
- **状态管理**：管理沙箱状态转换（调试→自测→生产）
- **回滚机制**：支持从自测/生产回滚到调试沙箱
- **Pod监控**：监听Pod状态变化，更新沙箱状态
- **证书管理**：生成和管理沙箱证书
- **资源清理**：删除Pod和相关资源

##### 3.4.3.2 沙箱创建流程

**调试沙箱创建流程**：

```mermaid
sequenceDiagram
    participant Center as 中心节点
    participant Agent as Sandbox Agent
    participant LifecycleMgr as Lifecycle Manager
    participant K8s as Kubernetes API
    participant Pod as Debug Pod
    
    Center->>Agent: POST /api/v1/workspaces/{ws_id}/sandboxes<br/>{type: DEBUG, resources}
    
    Agent->>LifecycleMgr: CreateSandbox(DEBUG)
    
    LifecycleMgr->>LifecycleMgr: 生成调试Pod Spec<br/>- 挂载emptyDir到/work/code（可读写）<br/>- 挂载tmpfs到/work/data（内存盘）<br/>- 启动sshd或等待exec
    
    LifecycleMgr->>K8s: CreatePod(namespace, podSpec)
    K8s-->>LifecycleMgr: Pod Created
    
    K8s->>Pod: 启动容器
    Pod->>Pod: sandbox-runner启动<br/>生成RSA-4096密钥对<br/>生成沙箱证书
    Pod->>Pod: 写入证书到/mnt/certs/sandbox_cert.pem
    
    LifecycleMgr->>Pod: 读取证书文件（通过hostPath）
    LifecycleMgr->>LifecycleMgr: 计算证书指纹
    
    LifecycleMgr-->>Agent: 返回{pod_name, cert_fingerprint}
    Agent-->>Center: 200 OK
    
    Center->>Center: 保存沙箱元数据到数据库
```

**自测/生产沙箱创建流程**：

```mermaid
sequenceDiagram
    participant Center as 中心节点
    participant Agent as Sandbox Agent
    participant LifecycleMgr as Lifecycle Manager
    participant ArtifactMgr as Artifact Manager
    participant MinIO
    participant K8s as Kubernetes API
    participant Pod as Auto Pod
    
    Center->>Agent: POST /api/v1/workspaces/{ws_id}/sandboxes<br/>{type: SELF_TEST, artifact_id}
    
    Agent->>LifecycleMgr: CreateSandbox(SELF_TEST, artifact_id)
    
    LifecycleMgr->>ArtifactMgr: DownloadArtifact(artifact_id)
    ArtifactMgr->>MinIO: GetObject(artifacts/{artifact_id}.tar.gz)
    MinIO-->>ArtifactMgr: 工件数据流
    ArtifactMgr->>ArtifactMgr: 解压到/opt/sandbox/{sandbox_id}/code
    
    LifecycleMgr->>LifecycleMgr: 生成自测Pod Spec<br/>- 挂载hostPath到/work/code（只读）<br/>- 挂载tmpfs到/work/data<br/>- Command: ["/bin/bash", "/work/code/run.sh"]
    
    LifecycleMgr->>K8s: CreatePod(namespace, podSpec)
    K8s-->>LifecycleMgr: Pod Created
    
    K8s->>Pod: 启动容器
    Pod->>Pod: sandbox-runner启动<br/>生成证书<br/>等待数据就绪
    Pod->>Pod: 数据就绪后自动执行<br/>/bin/bash /work/code/run.sh
    
    LifecycleMgr-->>Agent: 返回{pod_name, cert_fingerprint}
    Agent-->>Center: 200 OK
```

##### 3.4.3.3 Pod Spec 生成（伪代码）

**调试沙箱Pod Spec**：

```
function GenerateDebugPodSpec(sandboxID, workspaceID, resources):
    namespace = "sandbox-ws-" + workspaceID
    podName = "sandbox-" + sandboxID
    
    return PodSpec{
        Name: podName
        Namespace: namespace
        RuntimeClass: "kata-qemu"  // 或 "tdx-qemu"
        RestartPolicy: "Never"
        
        Labels: {
            "app": "sandbox",
            "sandbox-id": sandboxID,
            "type": "DEBUG"
        }
        
        SecurityContext: {
            RunAsNonRoot: true,
            RunAsUser: 1000,
            FSGroup: 1000
        }
        
        Containers: [{
            Name: "sandbox-runner",
            Image: "sandbox-runner:v1.0",
            Command: ["/usr/local/bin/sandbox-runner", "--mode=debug"],
            
            Resources: {
                CPU: resources.cpu,      // 如 "2"
                Memory: resources.memory  // 如 "4Gi"
            },
            
            VolumeMounts: [
                {Name: "code", Path: "/work/code", ReadOnly: false},      // emptyDir，可读写
                {Name: "data", Path: "/work/data", ReadOnly: false},      // tmpfs，内存盘
                {Name: "output", Path: "/work/output", ReadOnly: false},  // tmpfs
                {Name: "certs", Path: "/mnt/certs", ReadOnly: false}      // emptyDir
            ],
            
            Env: [
                {"INPUT_DIR": "/work/data"},
                {"OUTPUT_DIR": "/work/output"},
                {"SANDBOX_MODE": "DEBUG"}
            ]
        }],
        
        Volumes: [
            {Name: "code", Type: "emptyDir"},
            {Name: "data", Type: "emptyDir", Medium: "Memory"},  // tmpfs
            {Name: "output", Type: "emptyDir", Medium: "Memory"},
            {Name: "certs", Type: "emptyDir"}
        ]
    }
```

**自测/生产沙箱Pod Spec**：

```
function GenerateAutoPodSpec(sandboxID, workspaceID, sandboxType, artifactPath, resources):
    namespace = "sandbox-ws-" + workspaceID
    podName = "sandbox-" + sandboxID
    
    return PodSpec{
        Name: podName
        Namespace: namespace
        RuntimeClass: "kata-qemu"
        RestartPolicy: "Never"
        
        Labels: {
            "app": "sandbox",
            "sandbox-id": sandboxID,
            "type": sandboxType  // "SELF_TEST" 或 "PRODUCTION"
        }
        
        SecurityContext: {
            RunAsNonRoot: true,
            RunAsUser: 1000,
            FSGroup: 1000
        }
        
        Containers: [{
            Name: "sandbox-runner",
            Image: "sandbox-runner:v1.0",
            Command: ["/usr/local/bin/sandbox-runner", "--mode=auto"],
            
            Resources: {
                CPU: resources.cpu,
                Memory: resources.memory
            },
            
            VolumeMounts: [
                {Name: "code", Path: "/work/code", ReadOnly: true},       // hostPath，只读
                {Name: "data", Path: "/work/data", ReadOnly: false},      // tmpfs
                {Name: "output", Path: "/work/output", ReadOnly: false},  // tmpfs
                {Name: "certs", Path: "/mnt/certs", ReadOnly: false}
            ],
            
            Env: [
                {"INPUT_DIR": "/work/data"},
                {"OUTPUT_DIR": "/work/output"},
                {"SANDBOX_MODE": sandboxType},
                {"ENTRY_SCRIPT": "/work/code/run.sh"}
            ]
        }],
        
        Volumes: [
            {Name: "code", Type: "hostPath", Path: artifactPath, ReadOnly: true},  // 挂载工件目录
            {Name: "data", Type: "emptyDir", Medium: "Memory"},
            {Name: "output", Type: "emptyDir", Medium: "Memory"},
            {Name: "certs", Type: "emptyDir"}
        ]
    }
```

##### 3.4.3.4 状态管理与转换

**沙箱状态机**：

```
CREATING → RUNNING → SUCCESS/FAILED
    ↓
STOPPED (可重启或删除)
```

**状态转换逻辑（伪代码）**：

```
function WatchPodStatus(sandboxID, podName, namespace):
    启动Pod状态监听协程:
        循环监听Pod状态变化:
            if Pod.Phase == "Running":
                更新沙箱状态为 RUNNING
                通知中心节点
            
            if Pod.Phase == "Succeeded":
                exitCode = Pod.ContainerStatuses[0].ExitCode
                更新沙箱状态为 SUCCESS
                更新 exit_code
                通知中心节点
            
            if Pod.Phase == "Failed":
                exitCode = Pod.ContainerStatuses[0].ExitCode
                更新沙箱状态为 FAILED
                更新 exit_code
                通知中心节点
```

##### 3.4.3.5 回滚机制

**回滚到调试沙箱流程（伪代码）**：

```
function RollbackToDebug(currentSandboxID):
    1. 获取当前沙箱信息:
        sandbox = GetSandbox(currentSandboxID)
        workspaceID = sandbox.workspace_id
        artifactID = sandbox.artifact_id
    
    2. 删除当前沙箱Pod:
        DeletePod(sandbox.pod_name, sandbox.namespace)
        更新沙箱状态为 STOPPED
    
    3. 创建新的调试沙箱:
        newSandboxID = GenerateUUID()
        
        // 如果有工件，先下载到本地
        if artifactID != "":
            artifactPath = DownloadArtifact(artifactID)
            // 将工件内容复制到新Pod的emptyDir（通过initContainer）
        
        podSpec = GenerateDebugPodSpec(newSandboxID, workspaceID, resources)
        
        // 添加initContainer来复制工件
        if artifactID != "":
            podSpec.InitContainers = [{
                Name: "init-artifact",
                Image: "busybox",
                Command: ["sh", "-c", "cp -r /artifact/* /work/code/"],
                VolumeMounts: [
                    {Name: "artifact-source", Path: "/artifact", ReadOnly: true},
                    {Name: "code", Path: "/work/code", ReadOnly: false}
                ]
            }]
            podSpec.Volumes.append({
                Name: "artifact-source",
                Type: "hostPath",
                Path: artifactPath,
                ReadOnly: true
            })
        
        CreatePod(podSpec)
    
    4. 返回新沙箱ID:
        return newSandboxID
```

##### 3.4.3.6 资源清理

**沙箱删除流程（伪代码）**：

```
function DeleteSandbox(sandboxID):
    1. 获取沙箱信息:
        sandbox = GetSandbox(sandboxID)
    
    2. 删除K8s Pod:
        k8sClient.DeletePod(sandbox.pod_name, sandbox.namespace)
    
    3. 清理本地工件目录（如果存在）:
        artifactDir = "/opt/sandbox/" + sandboxID
        if DirectoryExists(artifactDir):
            // 使用shred安全擦除敏感文件
            ShredDirectory(artifactDir + "/code")
            RemoveDirectory(artifactDir)
    
    4. 更新数据库:
        UpdateSandboxStatus(sandboxID, "DELETED")
    
    5. 通知中心节点:
        NotifyCenter("sandbox_deleted", sandboxID)
```

##### 3.4.3.7 状态查询与日志获取

**获取沙箱状态（伪代码）**：

```
function GetSandboxStatus(sandboxID):
    1. 查询本地缓存:
        sandbox = localCache.Get(sandboxID)
        if sandbox == null:
            return Error("Sandbox not found")
    
    2. 查询Pod实时状态:
        pod = k8sClient.GetPod(sandbox.pod_name, sandbox.namespace)
        
        status = {
            "sandbox_id": sandboxID,
            "status": sandbox.status,  // CREATING/RUNNING/SUCCESS/FAILED
            "pod_phase": pod.Status.Phase,
            "exit_code": pod.ContainerStatuses[0].ExitCode,
            "start_time": pod.Status.StartTime,
            "end_time": pod.Status.ContainerStatuses[0].FinishedAt
        }
    
    3. 返回状态:
        return status
```

**获取Pod日志（伪代码）**：

```
function GetPodLogs(sandboxID, tail, follow):
    1. 获取沙箱信息:
        sandbox = GetSandbox(sandboxID)
    
    2. 调用K8s API获取日志:
        logOptions = {
            Container: "sandbox-runner",
            Follow: follow,
            TailLines: tail,
            Timestamps: true
        }
        
        logStream = k8sClient.GetPodLogs(
            sandbox.pod_name,
            sandbox.namespace,
            logOptions
        )
    
    3. 读取日志内容:
        if follow:
            // 流式返回
            return logStream
        else:
            // 一次性返回
            logs = ReadAll(logStream)
            return logs
```

---

#### 3.4.4 Terminal Proxy（Web终端代理）

##### 3.4.4.1 功能职责

- **WebSocket服务**：监听`:8080`端口，接收前端Terminal连接
- **Token验证**：验证前端提供的临时访问Token（由中心节点签发）
- **Exec桥接**：使用`client-go`的`remotecommand`包连接K8s Pod Exec API
- **双向流转发**：在WebSocket和SPDY流之间转发stdin/stdout/stderr
- **会话管理**：管理Terminal会话生命周期，支持resize、断线重连
- **权限控制**：仅允许调试沙箱连接，自测/生产沙箱不支持Terminal

##### 3.4.4.2 架构设计

**连接流程**：

```
前端浏览器 
  ↓ WebSocket (ws://sandbox-node:8080/terminal/{sandbox_id}?token=xxx)
Terminal Proxy
  ↓ SPDY/WebSocket (client-go remotecommand)
K8s API Server
  ↓ Container Runtime (CRI)
Debug Pod (/bin/bash)
```

**Token验证机制**：

1. 前端从中心节点获取临时Token（有效期5分钟）
2. Token包含：`sandbox_id`、`user_id`、`expire_time`、`signature`
3. Terminal Proxy验证Token签名和有效期
4. 验证通过后建立WebSocket连接

##### 3.4.4.3 核心流程（伪代码）

**WebSocket处理**：

```
function HandleTerminalWebSocket(conn, sandboxID, token):
    1. 验证Token:
        if !VerifyToken(token, sandboxID):
            return Error("Invalid token")
    
    2. 检查沙箱类型:
        sandbox = GetSandbox(sandboxID)
        if sandbox.type != "DEBUG":
            return Error("Terminal only available for DEBUG sandbox")
    
    3. 检查Pod状态:
        pod = GetPod(sandbox.pod_name, sandbox.namespace)
        if pod.Status.Phase != "Running":
            return Error("Pod is not running")
    
    4. 建立Exec连接:
        execOptions = {
            Command: ["/bin/bash"],
            Stdin: true,
            Stdout: true,
            Stderr: true,
            TTY: true
        }
        
        execStream = k8sClient.Exec(
            sandbox.pod_name,
            sandbox.namespace,
            "sandbox-runner",
            execOptions
        )
    
    5. 启动双向转发:
        go ForwardWebSocketToExec(conn, execStream)
        go ForwardExecToWebSocket(execStream, conn)
    
    6. 等待会话结束:
        WaitForSessionEnd()
```

**消息格式**：

```json
// 前端 -> Terminal Proxy
{
    "type": "stdin",
    "data": "ls -l\n"
}

{
    "type": "resize",
    "rows": 24,
    "cols": 80
}

// Terminal Proxy -> 前端
{
    "type": "stdout",
    "data": "total 4\ndrwxr-xr-x..."
}

{
    "type": "stderr",
    "data": "error message"
}

{
    "type": "exit",
    "code": 0
}
```

##### 3.4.4.4 安全机制

**访问控制**：

- 仅调试沙箱支持Terminal访问
- Token必须由中心节点签发，包含数字签名
- Token有效期5分钟，过期自动断开
- 每个沙箱同时最多3个Terminal会话

**审计日志**：

```
记录所有Terminal会话:
- 用户ID
- 沙箱ID
- 连接时间
- 断开时间
- 执行的命令（可选，需要额外配置）
```

##### 3.4.4.5 部署配置

**独立服务部署**：

```yaml
# terminal-proxy.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: terminal-proxy
  namespace: sandbox-system
spec:
  replicas: 1
  template:
    spec:
      containers:
      - name: terminal-proxy
        image: terminal-proxy:v1.0
        ports:
        - containerPort: 8080
          name: websocket
        env:
        - name: TOKEN_SECRET
          valueFrom:
            secretKeyRef:
              name: terminal-secret
              key: token-secret
        - name: MAX_SESSIONS_PER_SANDBOX
          value: "3"
        - name: SESSION_TIMEOUT
          value: "30m"
```

**Service暴露**：

```yaml
apiVersion: v1
kind: Service
metadata:
  name: terminal-proxy
  namespace: sandbox-system
spec:
  type: NodePort
  ports:
  - port: 8080
    targetPort: 8080
    nodePort: 30080  # 前端通过此端口访问
  selector:
    app: terminal-proxy
```

---

#### 3.4.5 Artifact Manager（工件管理器）

##### 3.4.5.1 功能职责

- **工件打包**：将调试沙箱的`/work/code`目录打包为tar.gz
- **工件上传**：上传到MinIO的`artifacts`存储桶
- **工件下载**：从MinIO下载工件到沙箱节点本地
- **工件解压**：解压工件到指定目录
- **版本管理**：支持查询历史工件版本
- **元数据管理**：记录工件的提交信息、入口命令等

##### 3.4.5.2 工件提交流程

```mermaid
sequenceDiagram
    participant User as 用户（前端）
    participant Center as 中心节点
    participant Agent as Sandbox Agent
    participant ArtifactMgr as Artifact Manager
    participant Pod as Debug Pod
    participant MinIO
    
    User->>Center: POST /api/v1/sandboxes/{sb_id}/commit<br/>{commit_message, entry_command}
    Center->>Agent: POST /api/v1/sandboxes/{sb_id}/commit
    
    Agent->>ArtifactMgr: CommitArtifact(sandboxID, commitMsg, entryCmd)
    
    ArtifactMgr->>Pod: 在Pod内执行打包命令<br/>tar -czf /tmp/artifact.tar.gz /work/code
    Pod-->>ArtifactMgr: 返回tar.gz数据流
    
    ArtifactMgr->>ArtifactMgr: 生成artifact_id = UUID()
    ArtifactMgr->>MinIO: PutObject(<br/>  bucket: "sandbox-artifacts",<br/>  path: "{workspace_id}/{artifact_id}.tar.gz",<br/>  data: tarStream<br/>)
    MinIO-->>ArtifactMgr: 上传成功，返回ETag
    
    ArtifactMgr->>ArtifactMgr: 计算文件SHA256校验和
    ArtifactMgr->>Center: 保存工件元数据<br/>{artifact_id, workspace_id, sandbox_id, <br/> commit_message, entry_command, <br/> minio_path, size, checksum}
    
    ArtifactMgr-->>Agent: 返回{artifact_id, size}
    Agent-->>Center: 200 OK
    Center-->>User: 提交成功
```

##### 3.4.5.3 工件下载与解压流程

```
function DownloadAndExtractArtifact(artifactID, targetDir):
    1. 查询工件元数据:
        artifact = QueryArtifactMetadata(artifactID)
        minioPath = artifact.minio_path
        checksum = artifact.checksum
    
    2. 从MinIO下载:
        objectStream = minioClient.GetObject(
            bucket: "sandbox-artifacts",
            path: minioPath
        )
    
    3. 保存到本地临时文件:
        tmpFile = "/tmp/" + artifactID + ".tar.gz"
        WriteStreamToFile(objectStream, tmpFile)
    
    4. 校验文件完整性:
        actualChecksum = CalculateSHA256(tmpFile)
        if actualChecksum != checksum:
            return Error("Checksum mismatch")
    
    5. 解压到目标目录:
        CreateDirectory(targetDir)
        ExtractTarGz(tmpFile, targetDir)
    
    6. 清理临时文件:
        RemoveFile(tmpFile)
    
    7. 返回解压路径:
        return targetDir
```

##### 3.4.5.4 MinIO路径设计

**Bucket结构**：

```
sandbox-artifacts/
├── {workspace_id}/
│   ├── {artifact_id_1}.tar.gz
│   ├── {artifact_id_2}.tar.gz
│   └── {artifact_id_3}.tar.gz
└── {workspace_id_2}/
    └── ...
```

**本地缓存目录**：

```
/opt/sandbox/
├── {sandbox_id_1}/
│   └── code/              # 解压后的工件
│       ├── run.sh
│       ├── main.py
│       └── requirements.txt
└── {sandbox_id_2}/
    └── code/
        └── ...
```

##### 3.4.5.5 工件打包实现（伪代码）

```
function PackageArtifact(sandboxID):
    1. 获取沙箱Pod信息:
        sandbox = GetSandbox(sandboxID)
        podName = sandbox.pod_name
        namespace = sandbox.namespace
    
    2. 在Pod内执行打包命令:
        execOptions = {
            Command: ["tar", "-czf", "-", "-C", "/work/code", "."],
            Stdout: true,
            Stderr: true
        }
        
        execResult = k8sClient.Exec(podName, namespace, "sandbox-runner", execOptions)
    
    3. 读取tar.gz数据流:
        tarData = ReadAll(execResult.Stdout)
    
    4. 返回打包数据:
        return tarData
```

---

#### 3.4.6 Data Manager（数据管理器）

##### 3.4.6.1 功能职责

- **数据下载**：从中心MinIO下载加密数据（使用STS Token）
- **数据解密**：使用沙箱证书私钥解密AES密钥，再解密数据
- **数据挂载**：将解密后的数据写入Pod的`/work/data`目录（tmpfs）
- **结果加密**：加密`/work/output`目录的结果文件
- **结果上传**：上传加密结果到MinIO

**注意**：不再依赖本地MinIO，直接连接中心MinIO。

##### 3.4.6.2 数据下载与解密流程

```mermaid
sequenceDiagram
    participant Center as 中心节点
    participant Agent as Sandbox Agent
    participant DataMgr as Data Manager
    participant MinIO as 中心MinIO
    participant Pod as Sandbox Pod
    
    Center->>Agent: 下发任务配置<br/>{sandbox_id, sts_token, data_path, encrypted_aes_key}
    
    Agent->>DataMgr: PrepareData(config)
    
    DataMgr->>MinIO: GetObject(<br/>  bucket: "sandbox-data",<br/>  path: data_path,<br/>  credentials: sts_token<br/>)
    MinIO-->>DataMgr: 返回加密数据流
    
    DataMgr->>DataMgr: 保存加密数据到临时文件<br/>/tmp/{sandbox_id}/data.csv.enc
    
    DataMgr->>Pod: 读取沙箱证书私钥<br/>/mnt/certs/sandbox_key.pem
    Pod-->>DataMgr: 返回私钥
    
    DataMgr->>DataMgr: 使用私钥解密AES密钥<br/>AES_data = RSA_Decrypt(encrypted_aes_key, private_key)
    
    DataMgr->>DataMgr: 使用AES密钥解密数据<br/>data_plain = AES_Decrypt(data.csv.enc, AES_data)
    
    DataMgr->>Pod: 写入解密数据到tmpfs<br/>/work/data/data.csv
    
    DataMgr-->>Agent: 数据准备完成
    Agent->>Pod: 通知sandbox-runner数据就绪
    Pod->>Pod: 开始执行任务
```

##### 3.4.6.3 核心流程（伪代码）

**数据下载与解密**：

```
function PrepareDataForSandbox(sandboxID, dataConfig):
    1. 使用STS Token连接MinIO:
        minioClient = NewMinIOClient(
            endpoint: dataConfig.minio_endpoint,
            accessKey: dataConfig.sts_token.access_key,
            secretKey: dataConfig.sts_token.secret_key,
            sessionToken: dataConfig.sts_token.session_token
        )
    
    2. 下载加密数据:
        encryptedData = minioClient.GetObject(
            bucket: "sandbox-data",
            path: dataConfig.data_path
        )
        
        tmpFile = "/tmp/" + sandboxID + "/data.csv.enc"
        SaveToFile(encryptedData, tmpFile)
    
    3. 读取沙箱私钥:
        sandbox = GetSandbox(sandboxID)
        privateKeyPath = GetPodFilePath(sandbox, "/mnt/certs/sandbox_key.pem")
        privateKey = ReadFile(privateKeyPath)
    
    4. 解密AES密钥:
        encryptedAESKey = Base64Decode(dataConfig.encrypted_aes_key)
        aesKey = RSADecrypt(encryptedAESKey, privateKey)
    
    5. 解密数据:
        plainData = AESDecrypt(tmpFile, aesKey)
    
    6. 写入Pod的tmpfs:
        podDataPath = GetPodFilePath(sandbox, "/work/data/data.csv")
        WriteFile(podDataPath, plainData)
    
    7. 清理临时文件:
        RemoveFile(tmpFile)
        SecureErase(aesKey)  // 从内存中擦除密钥
    
    8. 通知Pod数据就绪:
        NotifyPod(sandbox, "DATA_READY")
```

**结果加密与上传**：

```
function UploadEncryptedResult(sandboxID, resultConfig):
    1. 读取结果文件:
        sandbox = GetSandbox(sandboxID)
        resultPath = GetPodFilePath(sandbox, "/work/output/result.csv")
        resultData = ReadFile(resultPath)
    
    2. 解密AES_sender密钥:
        privateKey = ReadFile(GetPodFilePath(sandbox, "/mnt/certs/sandbox_key.pem"))
        aesSenderKey = RSADecrypt(resultConfig.encrypted_aes_sender, privateKey)
    
    3. 加密结果:
        encryptedResult = AESEncrypt(resultData, aesSenderKey)
    
    4. 上传到MinIO:
        minioClient = NewMinIOClient(resultConfig.sts_token)
        minioClient.PutObject(
            bucket: "sandbox-results",
            path: resultConfig.result_path,
            data: encryptedResult
        )
    
    5. 生成结果清单:
        manifest = {
            "sandbox_id": sandboxID,
            "result_file": resultConfig.result_path,
            "size": len(encryptedResult),
            "checksum": CalculateSHA256(encryptedResult),
            "timestamp": CurrentTime()
        }
        
        minioClient.PutObject(
            bucket: "sandbox-results",
            path: resultConfig.result_path + ".manifest.json",
            data: JSONEncode(manifest)
        )
    
    6. 通知中心节点:
        NotifyCenter("result_uploaded", sandboxID, manifest)
```

##### 3.4.6.4 安全机制

**数据保护**：

- 加密数据仅在内存中解密（tmpfs挂载）
- AES密钥使用后立即从内存擦除
- 临时文件使用`shred`命令安全删除
- Pod退出后tmpfs自动清空

**权限控制**：

- STS Token有效期30分钟
- Token仅授权访问特定路径
- 每个沙箱使用独立的Token

---


---

### 3.5 运行时环境 (Secure Runtime)

#### 3.5.1 启动引导 (Bootstrap)

容器镜像内需包含 `sandbox-runner` 引导程序，作为 Entrypoint。根据沙箱类型（DEBUG/SELF_TEST/PRODUCTION），执行不同的启动逻辑。

**标准目录结构**：

- `/work/code`: 用户代码与工件
  - 调试沙箱：emptyDir挂载，可读写
  - 自测/生产沙箱：hostPath挂载，只读
- `/work/data`: 解密后的数据，**tmpfs内存盘**，严禁持久化
- `/work/output`: 结果输出目录，**tmpfs内存盘**
- `/mnt/certs`: 证书目录，emptyDir挂载

**调试沙箱启动逻辑**：

```
1. Init阶段:
   - 生成RSA-4096密钥对
   - 生成沙箱证书（使用节点CA签发）
   - 写入证书到 /mnt/certs/sandbox_cert.pem
   - 写入私钥到 /mnt/certs/sandbox_key.pem
   - 计算证书指纹并写入 /mnt/certs/cert.fingerprint

2. 等待数据（可选）:
   - 如果任务需要数据，等待Data Manager将数据写入 /work/data

3. 调试模式:
   - 启动后台进程，保持容器运行
   - 等待前端Terminal连接（通过Terminal Proxy）
   - 用户可通过Terminal执行任意命令
   - 用户可在 /work/code 目录编写和调试代码

4. 持续运行:
   - 容器保持运行状态，直到用户手动停止或提交工件
```

**自测/生产沙箱启动逻辑**：

```
1. Init阶段:
   - 生成RSA-4096密钥对
   - 生成沙箱证书
   - 写入证书和私钥到 /mnt/certs/

2. 等待数据:
   - 轮询检查 /work/data 目录是否有数据文件
   - 等待Data Manager完成数据解密和写入

3. 数据解密（如果需要）:
   - 读取配置中的加密AES密钥
   - 使用私钥解密得到AES_data
   - 解密数据文件到 /work/data/

4. 自动执行:
   - 检查 /work/code/run.sh 是否存在
   - 如果不存在，报错退出
   - 执行: /bin/bash /work/code/run.sh
   - 捕获stdout/stderr到日志

5. 结果加密:
   - 读取 /work/output 目录下的所有结果文件
   - 使用AES_sender密钥加密结果
   - 写入加密结果到指定位置
   - 生成result_manifest.json清单

6. 退出:
   - 写入退出码到 /mnt/certs/exit_code
   - 容器退出，触发Pod销毁
```

#### 3.5.2 密钥与证书管理

**证书生命周期**：

- 沙箱证书在Pod启动时动态生成，由节点CA签发
- 证书和私钥存储在emptyDir挂载的 `/mnt/certs` 目录
- Pod销毁后，emptyDir自动清空，证书和私钥被销毁
- 证书有效期1年，但Pod生命周期通常只有几小时

**密钥安全**：

- `AES_data`和`AES_sender`密钥仅在内存中存在（tmpfs挂载）
- 密钥使用后立即从内存擦除
- 私钥文件权限设置为0600，仅容器内进程可读
- 禁止将密钥写入持久化存储

**证书验证**：

- 沙箱证书指纹通过Agent上报到中心节点
- 中心节点验证证书链的完整性
- Edge节点使用证书公钥加密AES密钥
- 确保只有对应的沙箱私钥能解密

#### 3.5.3 结果处理

**结果文件**：

- 用户程序将结果写入 `/work/output` 目录
- 支持多个结果文件（如result.csv, model.pkl, report.pdf）
- sandbox-runner自动扫描output目录并加密所有文件

**结果清单**：

```json
{
  "sandbox_id": "sb-prod-001",
  "files": [
    {
      "name": "result.csv",
      "size": 1024000,
      "checksum": "sha256:abc123...",
      "encrypted_path": "results/sb-prod-001/result.csv.enc"
    }
  ],
  "timestamp": "2025-11-26T10:05:00Z",
  "exit_code": 0
}
```

**错误处理**：

- 如果run.sh执行失败，捕获exit_code
- 将错误信息写入 `/work/output/error.log`
- 错误日志也会被加密并上传
- 中心节点可查询错误日志进行问题排查

#### 3.5.4 标准化入口 (run.sh)

在自测和生产阶段，Artifact **必须**包含 `run.sh` 作为标准入口点，且需遵循以下规范：

**基本规范**：

```bash
#!/bin/bash
set -e  # 遇到错误立即退出

# 1. 定义输入输出路径（环境变量由sandbox-runner注入）
INPUT_DIR="${INPUT_DIR:-/work/data}"
OUTPUT_DIR="${OUTPUT_DIR:-/work/output}"

# 2. 检查数据文件
if [ ! -f "$INPUT_DIR/data.csv" ]; then
    echo "Error: Input data not found" >&2
    exit 1
fi

# 3. 执行核心逻辑 (如 Python)
python3 main.py --input "$INPUT_DIR/data.csv" --output "$OUTPUT_DIR/result.csv"

# 4. 验证结果
if [ ! -f "$OUTPUT_DIR/result.csv" ]; then
    echo "Error: Result file not generated" >&2
    exit 2
fi

echo "Success: Task completed"
exit 0
```

**高级示例（包含依赖安装）**：

```bash
#!/bin/bash
set -e

# 1. 安装依赖（如果需要）
if [ -f "requirements.txt" ]; then
    pip install -r requirements.txt -q
fi

# 2. 检查数据
INPUT_DIR="${INPUT_DIR:-/work/data}"
OUTPUT_DIR="${OUTPUT_DIR:-/work/output}"

if [ ! -f "$INPUT_DIR/data.csv" ]; then
    echo "Error: Input data not found" >&2
    exit 1
fi

# 3. 执行数据处理
echo "Starting data processing..."
python3 preprocess.py --input "$INPUT_DIR/data.csv" --output /tmp/processed.csv

# 4. 执行模型推理
echo "Running model inference..."
python3 inference.py --data /tmp/processed.csv --output "$OUTPUT_DIR/result.csv"

# 5. 生成报告
echo "Generating report..."
python3 generate_report.py --result "$OUTPUT_DIR/result.csv" --output "$OUTPUT_DIR/report.pdf"

# 6. 验证输出
if [ ! -f "$OUTPUT_DIR/result.csv" ] || [ ! -f "$OUTPUT_DIR/report.pdf" ]; then
    echo "Error: Output files not generated" >&2
    exit 2
fi

echo "Success: Task completed successfully"
exit 0
```

**约束条件**：

- `run.sh` 必须位于工件根目录（`/work/code/run.sh`）
- 必须有执行权限（chmod +x run.sh）
- 必须使用`#!/bin/bash`作为shebang
- 错误信息应输出到stderr（`>&2`）
- 正常退出码为0，错误退出码为非0
- 执行时间限制：自测30分钟，生产2小时（可配置）

---

### 3.6 API设计汇总

本节汇总沙箱节点对外暴露的所有API接口，包括REST API和WebSocket API。

#### 3.6.1 REST API（Sandbox Agent）

**基础信息**：
- 基础路径：`http://sandbox-node:9000/api/v1`
- 认证方式：mTLS（中心节点证书）
- 内容类型：`application/json`

**沙箱管理API**：

| 方法 | 路径 | 功能 | 请求体 | 响应 |
|------|------|------|--------|------|
| POST | `/workspaces/{ws_id}/sandboxes` | 创建沙箱 | `{sandbox_id, type, resources, artifact_id?}` | `{success, pod_name, cert_fingerprint}` |
| GET | `/sandboxes/{sb_id}` | 查询沙箱详情 | - | `{sandbox_id, type, status, pod_name, ...}` |
| GET | `/sandboxes/{sb_id}/status` | 获取沙箱状态 | - | `{status, exit_code, start_time, end_time}` |
| GET | `/sandboxes/{sb_id}/logs` | 获取沙箱日志 | `?tail=100&follow=false` | `{logs}` |
| DELETE | `/sandboxes/{sb_id}` | 删除沙箱 | - | `{success}` |

**工件管理API**：

| 方法 | 路径 | 功能 | 请求体 | 响应 |
|------|------|------|--------|------|
| POST | `/sandboxes/{sb_id}/commit` | 提交工件 | `{commit_message, entry_command}` | `{artifact_id, size}` |
| POST | `/sandboxes/{sb_id}/rollback` | 回滚到调试 | - | `{new_sandbox_id, artifact_id}` |

**Workspace管理API**：

| 方法 | 路径 | 功能 | 请求体 | 响应 |
|------|------|------|--------|------|
| POST | `/workspaces` | 创建Workspace (Namespace) | `{workspace_id, quota}` | `{success, namespace_name}` |
| DELETE | `/workspaces/{ws_id}` | 删除Workspace | - | `{success}` |

**健康检查API**：

| 方法 | 路径 | 功能 | 响应 |
|------|------|------|------|
| GET | `/health` | 健康检查 | `{status: "ok", version: "v1.0"}` |
| GET | `/metrics` | Prometheus指标 | Prometheus格式文本 |

#### 3.6.2 WebSocket API（Terminal Proxy）

**连接端点**：
- URL：`ws://sandbox-node:8080/terminal/{sandbox_id}?token={auth_token}`
- 协议：WebSocket
- 认证：临时Token（由中心节点签发，有效期5分钟）

**消息格式**：

**客户端→服务端**：

```json
// 输入命令
{
  "type": "stdin",
  "data": "ls -l\n"
}

// 调整终端大小
{
  "type": "resize",
  "rows": 24,
  "cols": 80
}

// 心跳
{
  "type": "ping"
}
```

**服务端→客户端**：

```json
// 标准输出
{
  "type": "stdout",
  "data": "total 4\ndrwxr-xr-x..."
}

// 标准错误
{
  "type": "stderr",
  "data": "error message"
}

// 退出
{
  "type": "exit",
  "code": 0
}

// 心跳响应
{
  "type": "pong"
}
```

**连接限制**：
- 每个沙箱最多3个并发Terminal会话
- 会话超时：30分钟无活动自动断开
- 仅调试沙箱支持Terminal连接

---

## 4. 接口规范 (Interface Specifications)

### 4.1 NodeService (gRPC)
用于沙箱节点与中心的交互。

```protobuf
service NodeService {
    // 注册节点
    rpc Register(RegisterRequest) returns (RegisterResponse);
    // 建立长连接控制流
    rpc Connect(stream NodeStatus) returns (stream NodeCommand);
    // Web Terminal 隧道
    rpc StreamTerminal(stream TerminalFrame) returns (stream TerminalFrame);
    // 实时日志流
    rpc StreamLogs(LogRequest) returns (stream LogFrame);
}

message TerminalFrame {
    string session_id = 1;
    string type = 2; // "STDIN", "STDOUT", "STDERR", "RESIZE"
    bytes data = 3;
    int32 rows = 4;
    int32 cols = 5;
}

message LogRequest {
    string pod_name = 1;
    bool follow = 2;
    int32 tail_lines = 3;
}

message LogFrame {
    string pod_name = 1;
    bytes log_line = 2;
    string timestamp = 3;
}

message NodeCommand {
    string command_id = 1;
    oneof payload {
        CreateTaskRequest create_task = 2;
        TransferDataRequest transfer_data = 3; // 中心推送数据
        StopTaskRequest stop_task = 4;
    }
}
```

### 4.2 TaskService (REST/gRPC)
用于中心内部或前端调用。

```protobuf
service TaskService {
    // 创建任务（第一阶段）
    rpc CreateTask(CreateTaskRequest) returns (CreateTaskResponse);
    // 提交数据配置（第二阶段，边缘调用）
    rpc SubmitDataConfig(SubmitDataConfigRequest) returns (Empty);
}
```

### 4.3 数据面流式接口
```protobuf
message TransferDataRequest {
    string task_id = 1;
    string chunk_id = 2;
    bytes  payload = 3;
    string sha256 = 4;
    bool   is_last = 5;
    string object_path = 6;
}

message TransferResultRequest {
    string task_id = 1;
    string object_path = 2;
    string sha256 = 3;
    uint64 size = 4;
}

service DataPlaneService {
    rpc TransferData(stream TransferDataRequest) returns (TransferAck);
    rpc TransferResult(TransferResultRequest) returns (TransferAck);
}

message TransferAck {
    string command_id = 1;
    bool   success = 2;
    string message = 3;
}
```

### 4.4 Edge 回调与下载 API
- `POST /edges/{edge_id}/tasks/{task_id}/cert`：中心通知证书可用，Body 包含 `cert_pem`、`fingerprint`、`expires_at`。
- `PUT /tasks/{task_id}/packages`：Edge 上传密文，支持 `Content-Range` 断点续传；返回 `upload_id`。
- `POST /tasks/{task_id}/packages/complete`：通知中心数据上传完成，Body 提供对象列表与校验和。
- `GET /tasks/{task_id}/results`：Edge 拉取结果下载地址与 STS Token；中心返回一次性 URL，10 分钟有效。
- `POST /tasks/{task_id}/results/ack`：Edge 下载并校验成功后调用，驱动中心将任务状态转为 `ARCHIVED`。

---

## 5. 运维与安全 (Operations & Security)

### 5.1 安全策略
- **mTLS**: 节点与中心通信必须双向认证。
- **最小权限**: Pod 启用 `drop_all_capabilities`，仅允许必要的 syscall。
- **网络隔离**: NetworkPolicy 禁止 Pod 访问除 MinIO 外的任何网络。
- **数据销毁**: 任务结束后，Agent 负责 `shred` 宿主机挂载目录下的临时文件。

### 5.2 故障恢复
- **Agent 重连**: 指数退避策略（1s, 2s, 4s... max 60s）。
- **断点续传**: Data Proxy 记录 MinIO Upload ID，支持网络中断后恢复传输。

### 5.3 监控指标
- `sandbox_active_tasks`: 当前运行任务数。
- `sandbox_data_transfer_rate`: 数据传输速率。
- `sandbox_pod_startup_latency`: Pod 启动耗时。

---

## 6. 附录：18步流程映射表 (Flow Mapping)

| 步骤 | 描述 | 负责服务 | 涉及接口/模块 |
|---|---|---|---|
| 1 | 中心发起任务 | Center | TaskOrchestrator.CreateTask |
| 2 | 沙箱启动Pod，挂载目录 | Sandbox | TaskManager.StartPod |
| 3 | 容器生成证书 | Runtime | Runner.GenCert |
| 4 | 生成工作目录 | Runtime | Runner.InitWorkDir |
| 5 | 中心获取证书 | Sandbox->Center | Agent.UploadCert |
| 6 | 中心通知边缘 | Center->Edge | Callback/Notification |
| 7 | 边缘生成AES | Edge | KeyGen |
| 8 | 边缘加密AES并更新YAML | Edge | Encryptor |
| 9 | 边缘加密原始数据 | Edge | Encryptor |
| 10 | 上传数据至中心转发沙箱 | Edge->Center->Sandbox | DataRelay -> DataProxy |
| 11 | 沙箱落盘YAML和AES | Sandbox | DataProxy.WriteMeta |
| 12 | 沙箱拉取加密数据 | Sandbox | DataProxy.DownloadToMount |
| 13 | 容器解密数据 | Runtime | Runner.DecryptData |
| 14 | 容器运行并加密结果 | Runtime | Runner.Run & EncryptResult |
| 15 | 结果推送到MinIO | Sandbox | DataProxy.UploadResult |
| 16 | 边缘获取结果 | Edge<-Center | DataRelay.Download |
| 17 | 边缘解密结果 | Edge | Decryptor |
| 18 | 销毁与清理 | Sandbox | TaskManager.Cleanup |

---

## 7. 任务配置 YAML 规范

```yaml
apiVersion: sandbox.privcalc.com/v1
kind: TaskConfig
metadata:
  task_id: "task-uuid"
  workspace_id: "ws-uuid"
encryption:
  # 经容器公钥加密后的 AES Key (Base64)
  encrypted_data_key: "..."
  encrypted_sender_key: "..."
  # 对应容器证书的指纹，用于校验
  cert_fingerprint: "sha256:..."
storage:
  bucket: "sandbox-local"
  input_file: "data.csv.enc"
  input_sha256: "..."
  output_file: "result.csv.enc"
  output_manifest: "result_manifest.json"
runtime:
  command: ["python", "train.py"]
  resources:
    cpu: "2"
    memory: "4Gi"
  env:
    - name: DATASET_NAME
      value: "loan_default"
result:
  keep_days: 30
  sender_key_fingerprint: "sha256:..."
audit:
  task_fingerprint: "sha256(task_id+cert)"
```

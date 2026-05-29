# limi-connect

## 项目简介

limi-connect 是一款企业级 AI Agent 调度网关，将本地/内网的 CLI Agents（如 Claude Code, Gemini-CLI）转化为手机可控、安全可审计的"数字员工"。

## 核心功能

- **会话管理**：Workspace 隔离，Session 挂载与并发控制
- **流式交互**：基于 PTY 支持 ANSI 颜色、进度条展示，500ms 聚合更新
- **手机审批流**：高危操作自动挂起，飞书推送审批卡片，一键授权

## 快速开始

### 1. 依赖

- Go 1.25+
- Linux/macOS（PTY 支持）

### 2. 配置

复制并编辑配置文件：

```bash
cp configs/config.yaml configs/config.yaml.local
```

修改 `configs/config.yaml` 中的飞书应用信息：

```yaml
feishu:
  app_id: "your-app-id"
  app_secret: "your-app-secret"
  webhook_url: "https://your-domain.com"
```

### 3. 运行

```bash
make run
# 或
./scripts/start.sh
```

服务端启动在 `:8080`，接收飞书事件回调。

### 4. 飞书配置

在飞书开放平台：
1. 创建企业自建应用
2. 开启机器人能力
3. 配置事件订阅地址：`https://your-domain.com/webhook`
4. 获取 AppID 和 AppSecret 填入配置

## 项目结构

```
limi-connect/
├── cmd/limictl/           # 启动入口
├── internal/
│   ├── transport/         # L1: 飞书卡片与 WS 逻辑
│   ├── app/               # L2: 业务指令处理
│   ├── orchestrator/      # L3: Session 路由与队列管理
│   ├── runtime/           # L4: PTY 管理与文件流写入
│   ├── adapter/           # L5: Claude/Gemini 适配逻辑
│   ├── policy/            # 拦截规则引擎
│   ├── store/             # SQLite 元数据管理
│   ├── config/            # 配置管理
│   ├── mgmt/              # 管理 API（healthz, pprof, metrics）
│   ├── heartbeat/         # 心跳检测
│   ├── doctor/            # 启动前健康检查
│   ├── cron/              # 持久化定时任务
│   ├── dedup/             # 消息去重
│   ├── ratelimit/         # 令牌桶限流
│   └── redact/            # 日志脱敏
├── pkg/
│   ├── ringbuffer/        # 内存输出缓冲
│   ├── terminal/          # ANSI 清洗工具
│   ├── recover/           # Panic recovery 包装
│   └── atomicwrite/       # 原子文件写入
├── configs/
│   ├── config.yaml        # 主配置
│   ├── policy.yaml        # 拦截规则
│   └── patterns.yaml      # Agent 交互特征库
└── scripts/               # 部署与初始化脚本
```

## 架构

```
Transport -> Application -> Orchestrator -> Runtime -> Adapter
   (飞书)      (指令解析)      (会话编排)      (PTY)      (Agent)
```

## 安全特性

- 路径沙箱：Agent 进程强制限定在 Workspace 目录下
- 命令拦截：正则匹配高危命令，自动触发审批
- 语义拦截：Agent 输出触发审批模式时自动挂起
- 审计日志：全量 Stdin/Stdout 本地文件记录

## 开发

```bash
# 运行所有测试（含 race 检测）
go test -race ./...

# 运行集成测试
go test -race -v ./tests/integration/...

# 构建发布版本
make build-release

# 运行健康检查
./limictl doctor
```

## License

MIT

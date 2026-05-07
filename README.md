# learnClaw_GO — learnClaw 的 Go 语言实现

[learnClaw](https://github.com/brucecaocs-cpu/learnClaw) 个性化教育学习智能体的 Go 语言版本，1:1 复刻 Python 版核心架构（Agent Loop、Context Builder、Memory System、Skill System）。

## 与 learnClaw (Python) 的区别

| 对比项 | learnClaw (Python) | learnClaw_GO (Go) |
|--------|-------------------|-------------------|
| 语言 | Python 3.11+ | Go 1.24+ |
| Web 框架 | FastAPI | net/http + gorilla/websocket |
| 前端通信 | WebSocket | WebSocket |
| 用户数据存储 | JSON 文件 | Redis (Protobuf 序列化)，降级为文件存储 |
| 序列化 | JSON | Protobuf (user/memory) |
| 配置管理 | .env + pydantic-settings | config.yaml |
| 依赖管理 | pip | Go Modules |

## 核心架构

与 Python 版保持一致的模块划分：

```
Agent Loop → Context Builder → LLM Provider → Tool/Skill 调度 → 响应
```

- **Agent Loop** (`agent/loop.go`) — 主循环，驱动思考→决策→工具调用→响应
- **Agent Runner** (`agent/runner.go`) — 上下文裁剪与 token 预算管理
- **Context Builder** (`agent/context.go`) — 动态构建 Soul、Memory、Skills 上下文
- **Memory System** (`agent/memory.go`) — 长期记忆 + 短期记忆，Redis/文件双模式
- **Skill System** (`agent/skills.go`) — 技能注册与按需加载
- **LLM Provider** (`provider/anthropic.go`) — Anthropic 兼容 API 调用
- **WebSocket Server** (`server/`) — 实时交互，流式响应

## 技能池（Demo 阶段）

> **注意**：当前技能为演示版本，验证 Go 版 Agent 架构的可行性。与 Python 版共用相同的 Skill Prompt 定义。

| 技能 | 功能 | 当前状态 |
|------|------|----------|
| learning_plan | 生成体系化的学习路径 | Demo 可用 |
| video_recommend | 推荐相关 B 站学习视频 | Demo 可用 |
| quiz | 输出不同难度的测试题 | Demo 可用 |
| knowledge_animation | 生成 HTML 形式的知识动画 | Demo 可用 |
| memory | 两层记忆系统 | Demo 可用 |
| openmaic | 调用 OpenMAIC 互动课堂 | 实验性功能 |

## 快速开始

### 1. 克隆项目

```bash
git clone https://github.com/brucecaocs-cpu/learnClaw_GO.git
cd learnClaw_GO
```

### 2. 安装依赖

```bash
go mod download
```

### 3. 配置

复制配置模板并修改：

```bash
cp config.yaml.example config.yaml
```

编辑 `config.yaml`，填入你的 API 配置：

```yaml
llm:
  base_url: "your-api-base-url"
  auth_token: "your-api-token"
  model: "glm-5.1"

tavily:
  api_key: "your-tavily-api-key"
```

也可以通过环境变量覆盖（优先级更高）：

```bash
export ANTHROPIC_AUTH_TOKEN="your-token"
export TAVILY_API_KEY="your-tavily-key"
```

### 4. （可选）启动 Redis

```bash
# Docker 方式
docker run -d -p 6379:6379 redis:7
```

> 不启动 Redis 也能运行，会自动降级为文件存储模式。

### 5. 编译运行

```bash
go build -o learnclaw_go . && ./learnclaw_go
```

- Web UI：http://localhost:18902
- WebSocket：ws://localhost:18902/ws/chat

## 项目结构

```
learnClaw_GO/
├── agent/          # 核心 Agent 模块
│   ├── loop.go     # Agent 主循环
│   ├── runner.go   # 运行器（上下文裁剪、token 预算）
│   ├── context.go  # 上下文构建器
│   ├── memory.go   # 记忆系统（Redis + 文件）
│   ├── skills.go   # 技能调度
│   └── users.go    # 用户管理
├── config/         # YAML 配置加载
├── provider/       # LLM 提供商（Anthropic 兼容 API）
├── server/         # HTTP/WebSocket 服务
├── session/        # 会话管理
├── skills/         # 技能 Prompt 定义
├── tool/           # 工具集（web_search、文件操作等）
├── proto/          # Protobuf 定义与生成代码
├── web/            # 前端 UI
├── workspace/      # 运行时数据
├── main.go         # 入口
├── config.yaml.example  # 配置模板
└── go.mod
```

## 依赖

尽量减少三方依赖，核心依赖仅：

- [gorilla/websocket](https://github.com/gorilla/websocket) — WebSocket
- [go-redis](https://github.com/redis/go-redis) — Redis 客户端
- [yaml.v3](https://gopkg.in/yaml.v3) — YAML 配置解析

## License

MIT

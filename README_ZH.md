# Reply

简体中文 · [English](README.md)

Reply 是一套可自托管的客服系统。它把网站在线咨询、基于知识库的 AI 回复、人工接待和工单处理放在同一套系统里。

## 主要功能

- 通过 Reply Widget SDK 嵌入网站客服，使用签名会话识别已登录客户。
- 管理 FAQ 和文档，测试草稿知识库，发布或回滚知识库版本。
- 配置兼容 OpenAI API 的模型、检索和工作流，让 AI 回答常见问题，并在需要时转交人工。
- 处理会话、工单和客户资料，管理客服组及排班。
- 按租户分配成员角色，由平台超级管理员管理租户和系统设置。

## 使用 Docker 启动

Docker Compose 会启动 Reply、MySQL 8.4 和 Qdrant。

```sh
cp .env.example .env
```

新数据库首次启动前，在 `.env` 中设置 12–72 字节的独立管理员密码 `REPLY_BOOTSTRAP_ADMIN_PASSWORD`。使用至少 32 个字符的独立随机值设置 `CUSTOMER_SESSION_SECRET`，用于签发客户会话。

```sh
docker compose up -d --build
```

打开[登录页](http://localhost:8083/dashboard/login)，使用账号 `admin` 和刚设置的密码登录。[客服工作台](http://localhost:8083/workbench)和[网站组件示例](http://localhost:8083/support/demo)使用同一个服务。配置模型和知识库后即可使用 AI 回复。

对外开放服务前，请在 Compose 的数据库服务和[应用配置](docker/reply.yaml)里换掉示例数据库密码，并设置 `REPLY_PRODUCTION=true`。初始化后从 `.env` 移除管理员初始密码。需要独立部署边界的组织应使用各自的实例、数据库、存储和签名凭据。

## 从源码开发

准备 Go 1.26 或更新版本、Node.js 22 或更新版本、pnpm、MySQL 8.4 和 Qdrant。

```sh
cp config/config.example.yaml config/config.yaml
pnpm --dir flowgram-editor install --frozen-lockfile
pnpm --dir flowgram-editor build
pnpm --dir web install --frozen-lockfile
```

参考[配置模板](config/config.example.yaml)设置本地 MySQL DSN 和 Qdrant 地址。在两个终端分别运行以下命令。前端开发服务监听 3000 端口，并将 API 请求转发给 8083 端口的 Go 服务。

```sh
go run -tags dev ./cmd/server
pnpm --dir web dev
```

安装 [Task](https://taskfile.dev/) 后可运行 `task build`，在 `dist/` 生成独立可执行文件。在 Windows 上，配置好本地 `reply-mysql` 和 `reply-qdrant` Docker 容器后，可通过 [start-reply.cmd](start-reply.cmd) 重新构建并启动服务。

```sh
go test -tags dev ./internal/...
pnpm --dir web typecheck
```

运行数据库集成测试时，将 `REPLY_TEST_MYSQL_DSN` 指向可丢弃的 MySQL 8.4 实例。测试账号需要创建和删除临时数据库的权限。

## 仓库结构

| 目录 | 用途 |
| --- | --- |
| `cmd/`、`internal/` | Go 服务、接口、业务逻辑与数据迁移 |
| `web/` | Next.js 前端、翻译和 Widget SDK 源码 |
| `flowgram-editor/` | 内嵌流程编辑器源码 |
| `config/`、`docker/` | 配置模板和容器配置 |
| `examples/order-support/` | 带签名的站点组件集成示例 |

网站接入流程见[集成示例](examples/order-support/README.md)。前端构建会从源码生成 SDK 和静态页面。

## 许可证

[Apache License 2.0](LICENSE)。第三方资产的许可证随对应文件提供。

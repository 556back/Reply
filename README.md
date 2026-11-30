# Reply

English · [简体中文](README_ZH.md)

Reply is a self-hosted customer support platform. It combines web chat, AI replies grounded in a knowledge base, and a staff workspace for handling conversations and tickets.

## Features

- Embed support chat on a website with the Reply Widget SDK and signed customer sessions.
- Maintain FAQs and documents, test draft knowledge, and publish or roll back knowledge-base versions.
- Configure AI agents with OpenAI-compatible models, retrieval, and workflows. Route conversations to staff when human support is needed.
- Manage conversations, tickets, customer records, agent teams, and schedules.
- Use tenant roles for day-to-day work and a platform administrator account for tenant and system management.

## Quick start with Docker

Docker Compose starts Reply, MySQL 8.4, and Qdrant.

```sh
cp .env.example .env
```

For a new database, set `REPLY_BOOTSTRAP_ADMIN_PASSWORD` in `.env` to a unique password of 12–72 bytes. Configure `CUSTOMER_SESSION_SECRET` with a random value of at least 32 characters for signed customer sessions.

```sh
docker compose up -d --build
```

Open the [login page](http://localhost:8083/dashboard/login) and sign in as `admin` with the password you configured. The [staff workspace](http://localhost:8083/workbench) and [widget demo](http://localhost:8083/support/demo) use the same service. Configure a model and knowledge base in the dashboard to enable AI answers.

Before exposing the service, replace the Compose database example passwords in the database service and [application configuration](docker/reply.yaml), and set `REPLY_PRODUCTION=true`. Remove the bootstrap password from `.env` after initialization. Use separate instances, databases, storage, and signing credentials for separate organizations that require a deployment boundary.

## Develop from source

Use Go 1.26 or newer, Node.js 22 or newer, pnpm, MySQL 8.4, and Qdrant.

```sh
cp config/config.example.yaml config/config.yaml
pnpm --dir flowgram-editor install --frozen-lockfile
pnpm --dir flowgram-editor build
pnpm --dir web install --frozen-lockfile
```

Set the MySQL DSN and Qdrant address in `config/config.yaml`. See the [configuration template](config/config.example.yaml) for the available settings. Start the following commands in separate terminals so the frontend development server on port 3000 can proxy requests to Go on port 8083.

```sh
go run -tags dev ./cmd/server
pnpm --dir web dev
```

Install [Task](https://taskfile.dev/) to run `task build` and produce a standalone executable in `dist/`. On Windows, [start-reply.cmd](start-reply.cmd) rebuilds and starts the application after you configure access to the local `reply-mysql` and `reply-qdrant` Docker containers.

```sh
go test -tags dev ./internal/...
pnpm --dir web typecheck
```

Set `REPLY_TEST_MYSQL_DSN` to a disposable MySQL 8.4 instance to run database integration tests. The test user needs permission to create and drop temporary test schemas.

## Repository layout

| Directory | Contents |
| --- | --- |
| `cmd/` and `internal/` | Go server, API, business logic, and migrations |
| `web/` | Next.js frontend, translations, and Widget SDK source |
| `flowgram-editor/` | Embedded workflow editor source |
| `config/` and `docker/` | Configuration templates and container settings |
| `examples/order-support/` | Signed website widget integration example |

See the [integration example](examples/order-support/README.md) for the widget request flow. Frontend builds generate the SDK and static pages from source.

## License

[Apache License 2.0](LICENSE). Third-party notices are included with the corresponding assets.

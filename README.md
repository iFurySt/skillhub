# skillhub

`skillhub` 是一个用 Go 写的 skills 分发服务和 CLI，目标只抓三件事：简单易用易部署、性能好、安全性高。

## 简单易用易部署

- 服务端只需要一个二进制：`cmd/skillhub`
- CLI 只需要一个二进制：`cmd/skillhub-cli`
- 配置只读 `.env` 或 `env`
- 数据库按配置切换 `postgres` 或 `mysql`
- 缓存按配置切换 `redis single / sentinel / cluster`
- 对象存储直接支持 MinIO / S3 兼容接口
- 默认提供 `docker compose`，开箱可跑 `Postgres 18 + Redis 7.2 + MinIO`

最短启动方式：

```bash
docker compose up --build
```

启动后：

- 首页: `http://127.0.0.1:8080`
- 健康检查: `http://127.0.0.1:8080/healthz`
- MinIO Console: `http://127.0.0.1:9001`

最短 CLI 用法：

```bash
skillhub search prompt
skillhub install prompt-wizard
skillhub list --tag prompt
```

如果要先注册一个 registry：

```bash
skillhub registry add local --api-base-url http://127.0.0.1:8080 --default
skillhub search prompt --registry local
```

如果是私有 registry：

```bash
printf '%s\n' 'your-token' | skillhub registry login local --token-stdin
skillhub install prompt-wizard --registry local
```

## 性能好

当前读路径做了几件关键优化：

- 服务端无状态，天然支持多副本横向扩容
- Redis 缓存覆盖技能详情、manifest、列表查询和分页结果
- 标签查询已经正规化为 `tags + skill_tags` 两张表，不走字符串 `LIKE`
- MinIO/S3 承载压缩包，避免数据库吞大对象
- 健康检查区分 DB / Redis / Storage，便于负载均衡和探针判断

下面这组数据来自本地真实压测环境：

- `Postgres 18`
- `Redis 7.2 Cluster`
- `MinIO`
- `5000` 条技能数据
- 真实 HTTP API，不是纯内存 benchmark

| 场景 | 请求 | 吞吐 | 平均延迟 | P95 |
| --- | --- | ---: | ---: | ---: |
| 搜索列表 `GET /api/v1/skills?query=bench&limit=20` | 5000 / 并发 100 | 10098 req/s | 7.7 ms | 18.0 ms |
| 标签筛选 `GET /api/v1/skills?tag=bench&limit=20` | 5000 / 并发 100 | 9375 req/s | 6.6 ms | 10.9 ms |
| 技能详情 `GET /api/v1/skills/prompt-wizard` | 5000 / 并发 100 | 10142 req/s | 4.2 ms | 3.8 ms |
| 健康检查 `GET /healthz` | 5000 / 并发 100 | 2634 req/s | 36.0 ms | 85.9 ms |
| 写入更新 `PUT /api/v1/skills/prompt-wizard` | 2000 / 并发 20 | 718 req/s | 26.2 ms | 75.3 ms |

这些数据说明：

- 常见读路径已经能稳定扛高并发
- 标签筛选不是附属能力，而是可索引、可扩展的主路径
- 写请求延迟主要花在数据库写入和缓存失效，不会拖慢读流量

## 安全性高

当前安全能力重点覆盖私有 skills 分发：

- 服务端支持可选鉴权
- 可分别配置读 token 和写 token
- 公共 registry 可以不开鉴权，私有 registry 可以强制要求 `Authorization: Bearer <token>`
- CLI 支持注册多个 registry，并按名字切换
- CLI 支持 `registry login/logout`
- token 不写入 lockfile，不混到已安装技能元数据里

服务端私有模式配置：

```env
SKILLHUB_AUTH_ENABLED=true
SKILLHUB_AUTH_READ_TOKENS=read-token-1,read-token-2
SKILLHUB_AUTH_WRITE_TOKENS=write-token-1
```

CLI 本地 registry 配置保存在：

```text
~/.skillhub/registries.json
```

存储策略：

- 文件权限强制为 `0600`
- 目录权限强制为 `0700`
- token 只保存在本机本用户目录
- `skillhub registry list` 只显示是否已登录，不直接回显 token

这套模型和 `docker login` 的使用习惯接近，但实现更直接：

- 先 `registry add`
- 再 `registry login`
- 后续 `search/install/upgrade` 自动携带该 registry 的 token

## 验证

单测：

```bash
go test ./...
```

端到端：

```bash
./scripts/e2e.sh
```

私有 registry 端到端：

```bash
AUTH_TOKEN=token-1 ./scripts/e2e.sh
```

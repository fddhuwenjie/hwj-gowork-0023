# 本质评测环境说明

## 项目

- 项目编号：`hwj-gowork-0023`
- 项目名称：气象探空仪放行服务
- 项目说明：管理探空仪、传感器校验、放球任务、装配记录和回收结果。

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-gowork-0023:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-0023:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-gowork-0023:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 气象探空仪放行服务

本服务是一个使用 Go 标准库实现的 HTTP JSON API，用于管理探空仪、传感器校验、放球任务、装配记录和回收结果。

## 功能特性

- 登记探空仪、记录传感器校验、创建放球任务、装配设备、放行确认、记录回收结果
- 业务规则：
  - 只有各传感器最近一次校验均合格且未过期的探空仪才能装配
  - 同一设备不能占用两个未结束任务
  - 放行时间必须位于任务窗口内
  - 装配撤销或放行失败时设备占用完整回滚
  - 回收成功的设备恢复可用，回收失败的设备转为退役
  - 可用设备查询综合校验有效期、任务状态和回收状态，并稳定排序
- 线程安全的内存存储，可注入时钟
- 标准库 HTTP JSON 接口
- 完整的单元测试，覆盖连续业务链、失败后状态不变、规则交互及查询结果

## 目录结构

```
.
├── cmd/
│   └── server/
│       └── main.go              # 程序入口
├── internal/
│   ├── domain/                  # 领域模型与错误定义
│   │   ├── entity.go
│   │   └── errors.go
│   ├── service/                 # 业务逻辑
│   │   ├── ports.go             # 存储与时钟接口
│   │   ├── service.go           # 业务方法实现
│   │   └── service_test.go      # 业务逻辑测试
│   ├── memorystore/             # 内存存储实现
│   │   └── store.go
│   └── httpapi/                 # HTTP API 处理器
│       └── handler.go
├── docs/
│   └── API.md                   # 接口与状态说明
├── go.mod
├── README.md
├── Dockerfile                   # 已存在，不覆盖
├── benzhi.Dockerfile            # 已存在，与 Dockerfile 逐字一致
├── .dockerignore                # 已存在
├── build_docker.sh              # 已存在
└── build_benzhi_docker.sh       # 已存在
```

## 快速开始

### 运行服务

```bash
go run ./cmd/server
```

服务默认监听 `:8080`。

### API 示例

#### 登记探空仪

```bash
curl -X POST http://localhost:8080/radiosondes \
  -H "Content-Type: application/json" \
  -d '{"id":"RS-001","model":"Vaisala RS41","serial_number":"SN12345"}'
```

#### 登记传感器校验

```bash
curl -X POST http://localhost:8080/calibrations \
  -H "Content-Type: application/json" \
  -d '{"radiosonde_id":"RS-001","sensor_type":"temperature","calibrated_at":"2025-01-01T00:00:00Z","valid_until":"2025-01-02T00:00:00Z","result":"passed"}'
```

#### 创建放球任务

```bash
curl -X POST http://localhost:8080/tasks \
  -H "Content-Type: application/json" \
  -d '{"id":"T-001","window_start":"2025-01-01T10:00:00Z","window_end":"2025-01-01T12:00:00Z"}'
```

#### 装配设备

```bash
curl -X POST http://localhost:8080/tasks/T-001/assemble \
  -H "Content-Type: application/json" \
  -d '{"radiosonde_id":"RS-001"}'
```

#### 放行确认

```bash
curl -X POST http://localhost:8080/tasks/T-001/release \
  -H "Content-Type: application/json" \
  -d '{"release_time":"2025-01-01T11:00:00Z"}'
```

#### 记录回收

```bash
curl -X POST http://localhost:8080/tasks/T-001/recover \
  -H "Content-Type: application/json" \
  -d '{"recovery_time":"2025-01-01T14:00:00Z","success":true,"telemetry_end_time":"2025-01-01T13:30:00Z"}'
```

#### 查询可用设备

```bash
curl http://localhost:8080/radiosondes/available
```

## 测试

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

## 容器构建

本项目已包含 Dockerfile、benzhi.Dockerfile（与 Dockerfile 逐字一致）、.dockerignore、build_docker.sh 和 build_benzhi_docker.sh，可分别构建 linux/amd64 和 linux/arm64 镜像。

```bash
./build_docker.sh        # 构建 amd64 镜像
./build_benzhi_docker.sh # 构建 arm64 镜像
```

## 环境要求

- Go 1.26.5（GOTOOLCHAIN=local）
- go.mod 中 language version 为 go 1.21

传感器校验的 `valid_until` 为失效时刻，当前时间到达该时刻即视为过期。

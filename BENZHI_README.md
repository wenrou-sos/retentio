基于 Go 实现的数据留存治理 Web API 项目，一款控制平面服务，完成资产登记、策略评估、法定保留、清除调度与审计追踪。

# Retentio 评测环境

## 构建镜像

```bash
./build_benzhi_docker.sh retentio-benzhi linux/amd64
```

## 启动评测容器

```bash
docker run --rm -it retentio-benzhi
```

## 构建与测试

```bash
go build ./...
go test ./... -count=1
```

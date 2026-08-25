基于 Go 实现的 GeoWell 项目，一款地热井联控服务，协调钻进循环、井控屏障、试采回灌与故障恢复。

服务以本地事件日志和原子快照保存状态，通过 JSON API 提供作业、设备、联锁与事件查询。

运行：`go run ./cmd/geowell -addr 127.0.0.1:21230 -data ./data`

构建：`go build -mod=vendor ./...`

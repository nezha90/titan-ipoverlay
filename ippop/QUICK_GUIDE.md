# IPPop 性能优化快速指南

## 🚀 快速开始

### 1. 编译优化版本

```bash
cd /Users/nezha/titan/titan-ipoverlay/ippop
go build -o ippop
```

### 2. 运行优化版本

```bash
# 设置环境变量以优化 GC
export GOGC=200
export GOMAXPROCS=8  # 根据 CPU 核心数调整

# 启动服务
./ippop -f etc/server.yaml
```

### 3. 监控性能

```bash
# 使用 perf 监控
sudo perf top -p $(pgrep ippop)

# 或使用测试脚本
./perf_test.sh full 30
```

## 📊 优化内容总结

### 已优化的文件

1. **bufferpool.go** (新增)
   - 实现了 4KB、16KB、64KB 三个 buffer 池
   - 使用 `sync.Pool` 自动管理 buffer 生命周期

2. **messagepool.go** (新增)
   - Protobuf Message 对象池
   - CreateSessionReply 对象池
   - DestAddr 对象池

3. **tcpproxy.go** (修改)
   - `proxyConn()` 使用 buffer 池
   - 避免每次循环分配 4KB 内存

4. **tunnel.go** (修改)
   - `onMessage()` 使用消息对象池
   - `onProxyDataFromProxy()` 使用消息对象池
   - `onProxyTCPConnClose()` 使用消息对象池
   - `onClientCreateByDomain()` 使用对象池
   - `requestCreateProxySession()` 使用对象池
   - `acceptSocks5TCPConn()` 使用对象池

## 🎯 关键优化点

### 1. Buffer 复用
**优化前:**
```go
buf := make([]byte, 4096)  // 每次循环都分配
```

**优化后:**
```go
bufPtr := GetSmallBuffer()
defer PutSmallBuffer(bufPtr)
buf := *bufPtr
```

### 2. 对象池复用
**优化前:**
```go
msg := &pb.Message{}  // 每次都创建新对象
```

**优化后:**
```go
msg := GetMessage()
defer PutMessage(msg)
```

## 📈 预期性能提升

| 指标 | 优化前 | 优化后 | 提升 |
|------|--------|--------|------|
| 内存分配 | 100% | 50-60% | ↓ 40-50% |
| GC 压力 | 100% | 40-50% | ↓ 50-60% |
| CPU 使用 (GC) | ~50% | ~20% | ↓ 30% |
| 吞吐量 | 2G | 3-4G | ↑ 50-100% |

## 🔍 性能验证

### 使用 perf top 对比

**优化前:**
```
31.79%  runtime.getempty    ← 应该显著降低
 9.16%  runtime.scanobject  ← 应该降低
 5.41%  runtime.greyobject  ← 应该降低
```

**优化后 (预期):**
```
10-15%  runtime.getempty    ← 降低 50%+
 3-5%   runtime.scanobject  ← 降低 50%+
 2-3%   runtime.greyobject  ← 降低 50%+
```

### 使用 pprof 分析

```bash
# 启用 pprof (在 server.yaml 中配置)
Pprof:
  Enable: true
  ListenAddr: ":6060"

# 查看内存分配
go tool pprof http://localhost:6060/debug/pprof/allocs

# 查看 CPU profile
go tool pprof http://localhost:6060/debug/pprof/profile?seconds=30
```

## ⚙️ 运行时优化参数

### 环境变量

```bash
# GC 触发阈值 (默认 100)
# 设置为 200 表示内存增长到 2 倍才触发 GC
export GOGC=200

# 最大 CPU 使用核心数
export GOMAXPROCS=8

# 启用 CPU profiling
export CPUPROFILE=cpu.prof

# 启用 Memory profiling
export MEMPROFILE=mem.prof
```

### 系统参数调优 (Linux)

```bash
# 增加文件描述符限制
ulimit -n 65535

# 增加 TCP 缓冲区
sysctl -w net.core.rmem_max=16777216
sysctl -w net.core.wmem_max=16777216
sysctl -w net.ipv4.tcp_rmem="4096 87380 16777216"
sysctl -w net.ipv4.tcp_wmem="4096 65536 16777216"

# 启用 TCP Fast Open
sysctl -w net.ipv4.tcp_fastopen=3
```

## 🧪 测试流程

### 1. 基准测试 (优化前)

```bash
# 收集优化前的性能数据
./perf_test.sh full 60
```

### 2. 应用优化

```bash
# 编译优化版本
go build -o ippop
```

### 3. 对比测试 (优化后)

```bash
# 重启服务
./ippop -f etc/server.yaml

# 收集优化后的性能数据
./perf_test.sh full 60

# 对比结果
./perf_test.sh compare
```

## 🐛 故障排查

### 如果性能没有提升

1. **检查 buffer 池是否正常工作**
   ```bash
   # 查看 pprof 的 allocs
   go tool pprof -alloc_space http://localhost:6060/debug/pprof/allocs
   # 应该看到 buffer 分配显著减少
   ```

2. **检查对象池是否正常工作**
   ```bash
   # 查看 heap profile
   go tool pprof http://localhost:6060/debug/pprof/heap
   # Message 对象数量应该稳定
   ```

3. **检查是否有内存泄漏**
   ```bash
   # 连续采样两次 heap
   curl http://localhost:6060/debug/pprof/heap > heap1.prof
   sleep 60
   curl http://localhost:6060/debug/pprof/heap > heap2.prof
   
   # 对比
   go tool pprof -base heap1.prof heap2.prof
   ```

### 如果出现错误

1. **编译错误**
   - 检查 Go 版本是否 >= 1.18
   - 运行 `go mod tidy`

2. **运行时错误**
   - 检查日志中是否有 panic
   - 使用 `go run -race` 检查竞态条件

## 📝 注意事项

1. **数据复制**: 在 `tcpproxy.go` 中必须复制数据，因为 buffer 会被复用
2. **对象归还**: 确保所有从池中获取的对象都被正确归还 (使用 defer)
3. **并发安全**: `sync.Pool` 是并发安全的，无需额外加锁
4. **监控 GC**: 持续监控 GC 频率和停顿时间

## 🔄 回滚方案

如果优化后出现问题：

```bash
# 使用备份版本
cp ippop.backup.YYYYMMDD_HHMMSS ippop

# 或使用 git 回滚
git checkout HEAD -- ws/tcpproxy.go ws/tunnel.go
git clean -f ws/bufferpool.go ws/messagepool.go
```

## 📞 需要帮助？

如果遇到问题，收集以下信息：

1. `perf top` 输出
2. `go tool pprof` CPU 和 heap profile
3. 错误日志
4. 系统资源使用情况 (CPU、内存、网络)

## 🎉 成功标志

优化成功的标志：

✅ `runtime.getempty` 占比从 31% 降到 10-15%  
✅ GC 相关函数总占比从 15% 降到 5-8%  
✅ 带宽可以突破 2G 限制  
✅ 连接数增加时带宽继续线性增长  
✅ CPU 使用率更加合理  

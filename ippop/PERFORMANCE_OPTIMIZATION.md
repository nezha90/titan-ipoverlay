# IPPop 性能优化方案

## 问题诊断

根据 `perf top` 分析结果，主要性能瓶颈：

```
31.79%  runtime.getempty    - 频繁的内存分配
 9.16%  runtime.scanobject  - GC 扫描对象
 5.41%  runtime.greyobject  - GC 标记对象
 5.00%  runtime.findObject  - GC 查找对象
```

**总计超过 50% 的 CPU 时间消耗在内存管理和 GC 上**，这是典型的内存分配过于频繁导致的性能问题。

## 优化方案

### 1. Buffer 池优化 (bufferpool.go)

**问题**：`tcpproxy.go:51` 每次循环都创建新的 4KB buffer
```go
buf := make([]byte, 4096)  // 每次循环都分配新内存
```

**解决方案**：使用 `sync.Pool` 复用 buffer
- 创建了三个不同大小的 buffer 池：4KB、16KB、64KB
- 根据需要的大小自动选择合适的池
- 使用完后归还到池中，减少 GC 压力

**预期效果**：减少 20-30% 的内存分配

### 2. Protobuf 消息对象池 (messagepool.go)

**问题**：每次数据传输都创建新的 protobuf 消息对象
```go
msg := &pb.Message{}  // 高频调用，每次都分配新对象
```

**解决方案**：使用 `sync.Pool` 复用 protobuf 对象
- Message 对象池
- CreateSessionReply 对象池
- DestAddr 对象池

**预期效果**：减少 15-25% 的对象分配

### 3. 关键路径优化

已优化的函数：
- `TCPProxy.proxyConn()` - 使用 buffer 池
- `Tunnel.onMessage()` - 使用消息对象池
- `Tunnel.onProxyDataFromProxy()` - 使用消息对象池
- `Tunnel.onProxyTCPConnClose()` - 使用消息对象池
- `Tunnel.onClientCreateByDomain()` - 使用消息对象池
- `Tunnel.requestCreateProxySession()` - 使用消息对象池
- `Tunnel.acceptSocks5TCPConn()` - 使用对象池

## 预期性能提升

基于优化方案，预期可以实现：

1. **内存分配减少 40-50%**
   - Buffer 复用减少 20-30%
   - 对象池减少 15-25%

2. **GC 压力降低 50-60%**
   - 更少的对象创建
   - 更少的 GC 扫描和标记

3. **吞吐量提升 30-50%**
   - 减少 CPU 在内存管理上的时间
   - 更多 CPU 时间用于实际数据传输

4. **带宽突破 2G 瓶颈**
   - 当前 2G 瓶颈主要是 CPU 被 GC 占用
   - 优化后 CPU 有更多时间处理网络 I/O

## 进一步优化建议

### 1. 调整 Go 运行时参数

在启动 ippop 时设置环境变量：

```bash
# 增加 GC 触发阈值，减少 GC 频率
export GOGC=200  # 默认 100，设置为 200 表示内存增长到 2 倍才触发 GC

# 设置最大 CPU 使用
export GOMAXPROCS=8  # 根据实际 CPU 核心数调整
```

### 2. 启用 pprof 性能分析

在 `server.yaml` 中启用 pprof：

```yaml
Pprof:
  Enable: true
  ListenAddr: ":6060"
```

然后可以实时查看性能数据：

```bash
# CPU profile
go tool pprof http://localhost:6060/debug/pprof/profile?seconds=30

# Memory profile
go tool pprof http://localhost:6060/debug/pprof/heap

# Goroutine profile
go tool pprof http://localhost:6060/debug/pprof/goroutine
```

### 3. 批量处理优化

考虑实现批量发送机制：
- 将多个小数据包合并成一个大包发送
- 减少 WebSocket 消息头的开销
- 减少系统调用次数

### 4. 零拷贝优化

考虑使用：
- `io.Copy` 代替手动 buffer 复制
- `sendfile` 系统调用（如果适用）
- `splice` 系统调用（Linux）

### 5. 连接池优化

如果有大量短连接，考虑：
- 实现连接池复用
- 使用 HTTP/2 或 QUIC 多路复用

## 性能测试方法

### 1. 编译优化版本

```bash
cd /Users/nezha/titan/titan-ipoverlay/ippop
go build -o ippop-optimized
```

### 2. 运行性能测试

```bash
# 启动优化版本
./ippop-optimized -f etc/server.yaml

# 在另一个终端运行性能监控
perf top -p $(pgrep ippop-optimized)

# 或使用 Go 自带的 pprof
go tool pprof http://localhost:6060/debug/pprof/profile?seconds=30
```

### 3. 对比测试

建议对比测试：
- 优化前后的 CPU 使用率
- 优化前后的内存分配速率
- 优化前后的 GC 频率和耗时
- 优化前后的吞吐量

### 4. 压力测试

使用工具如 `iperf3` 或自定义脚本测试：
- 单连接最大带宽
- 多连接总带宽
- 连接数与带宽的关系

## 监控指标

重点关注以下指标：

1. **CPU 使用率**
   - `runtime.getempty` 应该显著降低
   - GC 相关函数占比应该降低

2. **内存指标**
   - 堆内存分配速率
   - GC 频率和停顿时间
   - 对象分配数量

3. **网络指标**
   - 吞吐量 (Mbps)
   - 连接数
   - 延迟

## 回滚方案

如果优化后出现问题，可以：

1. 保留原始代码的备份
2. 使用 git 回滚到优化前的版本
3. 逐步应用优化，而不是一次性全部应用

## 注意事项

1. **数据复制**：在 `tcpproxy.go` 中，我们必须复制 buffer 中的数据，因为 buffer 会被复用
2. **对象归还**：确保所有从池中获取的对象都被正确归还
3. **并发安全**：`sync.Pool` 是并发安全的，无需额外加锁
4. **内存泄漏**：注意检查是否有对象没有归还到池中

## 预期结果

优化后，在相同的硬件条件下：
- **2G 带宽瓶颈应该被突破**
- **可以支持更多并发连接**
- **CPU 使用率更加合理**
- **GC 停顿时间显著减少**

如果优化后仍然无法突破 2G，可能需要考虑：
1. 网络驱动层面的优化
2. 操作系统内核参数调优
3. 硬件升级（网卡、CPU）

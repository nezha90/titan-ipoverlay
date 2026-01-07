# IPPop 性能优化 - README

## 📌 问题

单台 ippop 服务在带宽达到 2G 时无法继续扩展，即使增加连接数也无法提升总带宽。

## 🔍 根本原因

通过 `perf top` 分析发现，**超过 50% 的 CPU 被 GC 占用**，导致无法处理更多网络 I/O。

## ✅ 解决方案

使用 **sync.Pool 对象池**复用频繁分配的对象，减少内存分配和 GC 压力。

![性能对比](performance_comparison.png)

## 🚀 快速开始

### 1. 编译

```bash
cd /Users/nezha/titan/titan-ipoverlay/ippop
go build -o ippop
```

### 2. 运行

```bash
# 设置优化参数
export GOGC=200
export GOMAXPROCS=8

# 启动服务
./ippop -f etc/server.yaml
```

### 3. 验证

```bash
# 监控性能
sudo perf top -p $(pgrep ippop)

# 或使用测试脚本
./perf_test.sh full 30
```

## 📊 预期效果

| 指标 | 优化前 | 优化后 | 改善 |
|------|--------|--------|------|
| GC CPU 占用 | ~50% | ~20% | ↓ 60% |
| 内存分配 | 100% | 50-60% | ↓ 40-50% |
| 最大带宽 | 2G | 3-4G+ | ↑ 50-100% |

## 📚 文档

- **[OPTIMIZATION_SUMMARY.md](OPTIMIZATION_SUMMARY.md)** - 完整优化总结
- **[QUICK_GUIDE.md](QUICK_GUIDE.md)** - 快速参考指南
- **[PERFORMANCE_OPTIMIZATION.md](PERFORMANCE_OPTIMIZATION.md)** - 详细优化文档

## 🛠️ 优化内容

### 新增文件

- `ws/bufferpool.go` - Buffer 对象池
- `ws/messagepool.go` - Protobuf 消息对象池
- `perf_test.sh` - 性能测试脚本

### 修改文件

- `ws/tcpproxy.go` - 使用 buffer 池
- `ws/tunnel.go` - 使用消息对象池

## 🧪 测试

```bash
# 完整性能测试
./perf_test.sh full 60

# 对比测试结果
./perf_test.sh compare
```

## ⚠️ 注意事项

1. 建议先在测试环境验证
2. 使用 `perf top` 和 `pprof` 监控性能
3. 确保所有对象都正确归还到池中

## 🔄 回滚

```bash
git checkout HEAD -- ws/tcpproxy.go ws/tunnel.go
git clean -f ws/bufferpool.go ws/messagepool.go
go build -o ippop
```

## 📈 成功标志

✅ `runtime.getempty` 从 31% 降到 10-15%  
✅ GC 相关函数从 15% 降到 5-8%  
✅ 带宽可以突破 2G 限制  
✅ 连接数与带宽保持线性增长  

---

**优化完成时间**: 2026-01-07  
**优化方法**: sync.Pool 对象池  
**预期提升**: 吞吐量 50-100%

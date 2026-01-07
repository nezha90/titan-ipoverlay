#!/bin/bash

# IPPop 性能测试和对比脚本

set -e

IPPOP_DIR="/Users/nezha/titan/titan-ipoverlay/ippop"
CONFIG_FILE="$IPPOP_DIR/etc/server.yaml"
RESULTS_DIR="$IPPOP_DIR/perf_results"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

echo_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

echo_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# 创建结果目录
mkdir -p "$RESULTS_DIR"

echo_info "=== IPPop 性能测试脚本 ==="
echo_info "时间: $TIMESTAMP"
echo_info "结果目录: $RESULTS_DIR"
echo ""

# 检查是否有运行中的 ippop
check_ippop_running() {
    if pgrep -x "ippop" > /dev/null; then
        echo_warn "检测到 ippop 正在运行"
        PID=$(pgrep -x "ippop")
        echo_info "PID: $PID"
        return 0
    else
        echo_error "ippop 未运行"
        return 1
    fi
}

# 收集性能数据
collect_perf_data() {
    local duration=$1
    local output_file=$2
    
    if ! check_ippop_running; then
        echo_error "无法收集性能数据，ippop 未运行"
        return 1
    fi
    
    local pid=$(pgrep -x "ippop")
    
    echo_info "收集 ${duration}s 的性能数据..."
    echo_info "PID: $pid"
    
    # 使用 perf record 记录性能数据
    sudo perf record -F 4000 -p $pid -g -o "$output_file.perf.data" -- sleep $duration
    
    # 生成报告
    sudo perf report -i "$output_file.perf.data" --stdio > "$output_file.perf.report.txt"
    
    # 生成 top 样式的报告
    sudo perf top -p $pid --stdio -n 50 > "$output_file.perf.top.txt" &
    local perf_top_pid=$!
    sleep $duration
    kill $perf_top_pid 2>/dev/null || true
    
    echo_info "性能数据已保存到: $output_file.*"
}

# 收集 Go pprof 数据
collect_pprof_data() {
    local duration=$1
    local output_prefix=$2
    local pprof_addr=${3:-"localhost:6060"}
    
    echo_info "收集 Go pprof 数据 (${duration}s)..."
    
    # CPU profile
    echo_info "收集 CPU profile..."
    curl -s "http://$pprof_addr/debug/pprof/profile?seconds=$duration" > "$output_prefix.cpu.pprof"
    
    # Heap profile
    echo_info "收集 Heap profile..."
    curl -s "http://$pprof_addr/debug/pprof/heap" > "$output_prefix.heap.pprof"
    
    # Goroutine profile
    echo_info "收集 Goroutine profile..."
    curl -s "http://$pprof_addr/debug/pprof/goroutine" > "$output_prefix.goroutine.pprof"
    
    # Allocs profile
    echo_info "收集 Allocs profile..."
    curl -s "http://$pprof_addr/debug/pprof/allocs" > "$output_prefix.allocs.pprof"
    
    echo_info "pprof 数据已保存到: $output_prefix.*"
    
    # 生成文本报告
    echo_info "生成 pprof 文本报告..."
    go tool pprof -text "$output_prefix.cpu.pprof" > "$output_prefix.cpu.txt"
    go tool pprof -text "$output_prefix.heap.pprof" > "$output_prefix.heap.txt"
    go tool pprof -text "$output_prefix.allocs.pprof" > "$output_prefix.allocs.txt"
}

# 收集系统指标
collect_system_metrics() {
    local duration=$1
    local output_file=$2
    
    if ! check_ippop_running; then
        return 1
    fi
    
    local pid=$(pgrep -x "ippop")
    
    echo_info "收集系统指标 (${duration}s)..."
    
    {
        echo "=== 系统指标收集 ==="
        echo "时间: $(date)"
        echo "PID: $pid"
        echo ""
        
        echo "=== CPU 使用率 ==="
        top -l 1 -pid $pid -stats pid,cpu,mem,threads
        echo ""
        
        echo "=== 内存使用 ==="
        ps -p $pid -o pid,vsz,rss,pmem
        echo ""
        
        echo "=== 网络连接数 ==="
        lsof -p $pid -a -i | wc -l
        echo ""
        
        echo "=== 文件描述符 ==="
        lsof -p $pid | wc -l
        echo ""
        
        echo "=== Goroutine 数量 (如果 pprof 可用) ==="
        curl -s "http://localhost:6060/debug/pprof/goroutine?debug=1" | grep "goroutine profile:" || echo "pprof 不可用"
        echo ""
        
    } > "$output_file"
    
    echo_info "系统指标已保存到: $output_file"
}

# 编译优化版本
build_optimized() {
    echo_info "编译优化版本..."
    cd "$IPPOP_DIR"
    
    # 备份当前版本
    if [ -f "ippop" ]; then
        cp ippop "ippop.backup.$TIMESTAMP"
        echo_info "已备份当前版本到: ippop.backup.$TIMESTAMP"
    fi
    
    # 编译
    go build -o ippop -ldflags="-s -w" .
    
    echo_info "编译完成"
}

# 主菜单
show_menu() {
    echo ""
    echo "=== 性能测试菜单 ==="
    echo "1. 收集当前性能数据 (perf)"
    echo "2. 收集 Go pprof 数据"
    echo "3. 收集系统指标"
    echo "4. 完整性能测试 (perf + pprof + metrics)"
    echo "5. 编译优化版本"
    echo "6. 对比测试报告"
    echo "0. 退出"
    echo ""
}

# 对比测试报告
compare_reports() {
    echo_info "=== 性能对比报告 ==="
    
    # 查找最近的两个测试结果
    local reports=($(ls -t "$RESULTS_DIR"/*.perf.top.txt 2>/dev/null | head -2))
    
    if [ ${#reports[@]} -lt 2 ]; then
        echo_warn "需要至少两个测试结果才能对比"
        return 1
    fi
    
    echo_info "对比以下两个测试结果:"
    echo "  新: ${reports[0]}"
    echo "  旧: ${reports[1]}"
    echo ""
    
    echo "=== 新版本 Top 10 热点函数 ==="
    head -20 "${reports[0]}" | tail -10
    echo ""
    
    echo "=== 旧版本 Top 10 热点函数 ==="
    head -20 "${reports[1]}" | tail -10
    echo ""
}

# 完整性能测试
full_performance_test() {
    local duration=${1:-30}
    local output_prefix="$RESULTS_DIR/test_$TIMESTAMP"
    
    echo_info "开始完整性能测试 (持续 ${duration}s)..."
    
    # 收集 perf 数据
    collect_perf_data $duration "$output_prefix"
    
    # 收集 pprof 数据
    collect_pprof_data $duration "$output_prefix"
    
    # 收集系统指标
    collect_system_metrics $duration "$output_prefix.metrics.txt"
    
    echo_info "完整性能测试完成！"
    echo_info "结果保存在: $output_prefix.*"
}

# 主循环
main() {
    while true; do
        show_menu
        read -p "请选择操作 [0-6]: " choice
        
        case $choice in
            1)
                read -p "收集时长 (秒, 默认 30): " duration
                duration=${duration:-30}
                collect_perf_data $duration "$RESULTS_DIR/perf_$TIMESTAMP"
                ;;
            2)
                read -p "收集时长 (秒, 默认 30): " duration
                duration=${duration:-30}
                collect_pprof_data $duration "$RESULTS_DIR/pprof_$TIMESTAMP"
                ;;
            3)
                collect_system_metrics 1 "$RESULTS_DIR/metrics_$TIMESTAMP.txt"
                ;;
            4)
                read -p "测试时长 (秒, 默认 30): " duration
                duration=${duration:-30}
                full_performance_test $duration
                ;;
            5)
                build_optimized
                ;;
            6)
                compare_reports
                ;;
            0)
                echo_info "退出"
                exit 0
                ;;
            *)
                echo_error "无效选择"
                ;;
        esac
    done
}

# 如果提供了参数，直接执行对应操作
if [ $# -gt 0 ]; then
    case $1 in
        "perf")
            collect_perf_data ${2:-30} "$RESULTS_DIR/perf_$TIMESTAMP"
            ;;
        "pprof")
            collect_pprof_data ${2:-30} "$RESULTS_DIR/pprof_$TIMESTAMP"
            ;;
        "metrics")
            collect_system_metrics 1 "$RESULTS_DIR/metrics_$TIMESTAMP.txt"
            ;;
        "full")
            full_performance_test ${2:-30}
            ;;
        "build")
            build_optimized
            ;;
        "compare")
            compare_reports
            ;;
        *)
            echo_error "未知命令: $1"
            echo "用法: $0 [perf|pprof|metrics|full|build|compare] [duration]"
            exit 1
            ;;
    esac
else
    main
fi

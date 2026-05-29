#!/bin/bash
set -e

# limi-connect 启动脚本

echo "Starting limi-connect..."

# 检查配置
if [ ! -f "configs/config.yaml" ]; then
    echo "Error: configs/config.yaml not found"
    exit 1
fi

# 创建必要的目录
mkdir -p logs
mkdir -p workspaces

# 运行
go run ./cmd/limictl -c configs/config.yaml

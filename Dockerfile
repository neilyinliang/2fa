# 使用官方 Go 镜像作为构建环境
FROM golang:1.25.6-alpine AS builder

# 设置工作目录
WORKDIR /app

# 复制 go mod 文件
COPY go.mod go.sum ./

# 下载依赖
RUN go mod download

# 复制源代码
COPY . .

# 构建应用
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o 2fa .
RUN mkdir -p /app/bin && CGO_ENABLED=0 GOOS=linux go build -o /app/bin/otpauth2config ./cmd/otpauth2config

# 使用轻量级镜像作为运行环境
FROM alpine:latest

# 安装 ca-certificates（HTTPS 需要）
RUN apk --no-cache add ca-certificates tzdata

# 设置时区
ENV TZ=Asia/Shanghai

WORKDIR /root/

# 从构建阶段复制二进制文件
COPY --from=builder /app/2fa .
COPY --from=builder /app/index.html .
COPY --from=builder /app/bin /root/bin

# 暴露端口
EXPOSE 8080

# 运行应用
CMD ["./2fa"]

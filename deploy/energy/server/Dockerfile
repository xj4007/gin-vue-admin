# 能碳管理平台 server 镜像
# 构建上下文是仓库根目录：docker build -f deploy/energy/server/Dockerfile ../..

FROM golang:1.26.10-alpine AS build

WORKDIR /src
ENV GO111MODULE=on \
    CGO_ENABLED=0 \
    GOPROXY=https://goproxy.cn,direct

# 先只拷 go.mod/go.sum，依赖层可以复用缓存
COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./
# 不用 go mod tidy：go.sum 已经是完整的，build 期间不该再动依赖（离线更稳）
RUN go build -trimpath -ldflags "-s -w" -o /out/server .

FROM alpine:3.20

ENV TZ=Asia/Shanghai
RUN apk add --no-cache tzdata ca-certificates && \
    ln -sf /usr/share/zoneinfo/$TZ /etc/localtime && \
    echo $TZ > /etc/timezone

WORKDIR /app
COPY --from=build /out/server ./server
COPY --from=build /src/resource ./resource
# 兜底配置；正式部署时 docker-compose 会把宿主机的 config.docker.yaml 挂上来覆盖它
COPY deploy/energy/server/config.docker.yaml ./config.docker.yaml

RUN mkdir -p /app/uploads/file /app/log

EXPOSE 8888
ENTRYPOINT ["./server", "-c", "config.docker.yaml"]

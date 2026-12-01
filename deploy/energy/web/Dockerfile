# 能碳管理平台 web 镜像
# 构建上下文是仓库根目录：docker build -f deploy/energy/web/Dockerfile ../..

FROM node:20-slim AS build

WORKDIR /app
ENV npm_config_registry=https://registry.npmmirror.com \
    npm_config_audit=false \
    npm_config_fund=false

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build

FROM nginx:alpine

COPY deploy/energy/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 80

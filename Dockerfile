# syntax=docker/dockerfile:1

# 1. Dashboard
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. Go binary with the dashboard embedded
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /ymir ./cmd/ymir

# 3. Runtime. Ymir shells out to git and to the docker CLI, which talks to
#    the host's Docker through the mounted socket.
FROM alpine:3.22
RUN apk add --no-cache git docker-cli docker-cli-buildx ca-certificates tzdata
COPY --from=build /ymir /usr/local/bin/ymir
ENV YMIR_DATA_DIR=/data
VOLUME /data
EXPOSE 8080 8000
ENTRYPOINT ["ymir"]

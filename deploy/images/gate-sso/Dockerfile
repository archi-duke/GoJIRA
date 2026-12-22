### gate-sso — 외부 배포 전용 (deploy/external 의 compose override 에서만 쓴다. 기본 compose 에 없음)
#
# 표준 라이브러리만 쓰므로 모듈 다운로드가 없다. 폐쇄망 빌드 이미지(build-cache-go)를 그대로 쓴다.
# build context: 레포 루트.

FROM gojira/build-cache-go:latest AS builder
WORKDIR /src/tools/gate-sso
COPY tools/gate-sso/ ./
RUN GOWORK=off CGO_ENABLED=0 GOOS=linux go test ./... && \
    GOWORK=off CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/gate-sso .

FROM gojira/build-cache-alpine:latest
COPY --from=builder /out/gate-sso /usr/local/bin/gate-sso
USER nobody
# 8080 공개(Caddy 전용, 127.0.0.1 publish) / 8081 내부(shared-net 백엔드 introspect)
EXPOSE 8080 8081
ENTRYPOINT ["/usr/local/bin/gate-sso"]

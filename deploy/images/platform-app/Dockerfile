### Platform-App — React build → nginx 정적 서빙 (런타임 config)
#
# 빌드된 번들은 host-agnostic — REACT_APP_* 를 빌드시점에 inline 하지 않는다.
# nginx 컨테이너 startup 시 entrypoint.sh 가 env → /usr/share/nginx/html/env.js
# 를 생성해 window._env_ 로 노출. React (src/config.js) 가 1순위로 읽음.
# → 폐쇄망에서 .env 만 바꾸고 docker compose up -d 하면 끝 (재빌드 불요).
#
# Builder base = gojira/build-cache-node — node_modules 캐시 포함, 외부 npm 불필요.

FROM gojira/build-cache-node:latest AS builder
WORKDIR /src
RUN cp -r /cache/Platform-App/node_modules ./node_modules && \
    cp /cache/Platform-App/package.json ./package.json && \
    cp /cache/Platform-App/package-lock.json* ./ 2>/dev/null || true
COPY Platform-App/ ./
# @platform/web-ui 소스 패키지 — vite.config 이 ../packages/web-ui/src 로 alias 해석
# (/src 의 상위 = /packages). web-ui 는 현재 서드파티 의존이 없다. 의존이 생기면
# fresh clone(node_modules 없음)일 때 캐시에서 보충한다 (캐시에 없으면 건너뜀).
COPY packages/ /packages/
RUN [ -d /packages/web-ui/node_modules ] || [ ! -d /cache/packages/web-ui/node_modules ] || cp -r /cache/packages/web-ui/node_modules /packages/web-ui/node_modules
# 빌드 base — 기본 '/'(사내). 외부 배포(셸 base path)만 --build-arg VITE_BASE=/01/ (계약 01).
ARG VITE_BASE=/
RUN VITE_BASE="$VITE_BASE" npm run build

FROM nginx:alpine
COPY deploy/images/platform-app/nginx.conf /etc/nginx/conf.d/default.conf
COPY deploy/images/platform-app/entrypoint.sh /docker-entrypoint.d/40-env-js.sh
COPY --from=builder /src/build /usr/share/nginx/html
# 40-env-js.sh 는 nginx:alpine 의 docker-entrypoint.sh 가 자동으로 source/exec 함.
# (10-listen-on-ipv6-by-default.sh, 20-envsubst-on-templates.sh 와 동일 메커니즘)

# 정적 파일 권한 설정 — nginx 가 읽을 수 있도록 (644: 파일, 755: 디렉토리)
RUN chmod +x /docker-entrypoint.d/40-env-js.sh && \
    find /usr/share/nginx/html -type d -exec chmod 755 {} \; && \
    find /usr/share/nginx/html -type f -exec chmod 644 {} \;
    
EXPOSE 3000

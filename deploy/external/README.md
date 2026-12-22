# deploy/external — 외부 배포(셸 `/01`) 전용 설정

사내 배포는 이 폴더를 쓰지 않는다. 외부 값(접두, 도메인, 매핑표)은 여기에만 둔다(인프라팀 의견 규칙 1·5).

## 구조
```
브라우저 ─ https://<외부>/01/… ─ Caddy ─┬─ forward_auth → atalk auth-gate (앞단 로그인, X-Gate-User)
                                       ├─ /01/sso/* → gate-sso 공개 :8080 (+프록시 비밀, SSO 계약 2.0.0)
                                       └─ /01/*     → gateway :44300 (/01 을 떼고, 경로 규칙 그대로)
백엔드(Platform-API·GoJIRA-API·agentd·evald·RAGaaS) ─ introspect → gate-sso 내부 :8081 (도커 망, introspect 만)
```
- 셸과 백엔드는 `USE_SSO=true`로 코드 변경 없이 gate-sso를 SSO로 쓴다. mock SSO는 쓰지 않는다.
- gate 헤더를 믿는 곳은 gate-sso 한 곳뿐이다(`tools/gate-sso/README.md`).

## 파일
| 파일 | 커밋 | 내용 |
|---|---|---|
| `compose.external.yml` | O | 셸·GoJIRA-App `/01` 빌드, 셸 env.js 외부 주소, gate-sso 서비스 |
| `external.env.example` | O | `.env.external` 예시 |
| `user-map.example` | O | gate-sso 매핑표 예시 |
| `Caddyfile.snippet` | O | Caddy 담당용 조각(반영은 Caddy 담당이 사용자 확인 뒤) |
| `.env.external`, `user-map` | **X** | 실제 값(.gitignore) |

## 켜기
```
cd deploy
cp external/external.env.example external/.env.external   # 값 채우기
cp external/user-map.example external/user-map             # 실제 매핑
docker compose --env-file .env --env-file external/.env.external \
  -f docker-compose.yml -f external/compose.external.yml up -d --build
docker compose restart gateway   # 재생성된 upstream IP 캐시 갱신
```
- 이 스택은 외부 전용 모드가 된다. LAN 사용자도 `https://<외부>/01`로 들어온다. 루트 개발 모드와 동시에 돌지 않는다(A-Platform #2889).
- 다른 스택도 같이 바꿔야 한다. 각 스택의 외부 설정에서 다음을 맞춘다.
  - agent-platform(agentd·agentd-admin·evald, web·eval-web `VITE_BASE=/01/<제품>/`)
  - RAGaaS(frontend `VITE_BASE=/01/ragaas/`, RAGaaS#83, backend SSO)
  - SSO 주소는 `SSO_INTROSPECT_URL=http://gate-sso:8081`(내부 리스너, 또는 각자의 SSO 주소 설정).
- Caddy 프로세스 env에 `GATE_SSO_PROXY_SECRET`(= `.env.external`과 같은 값)을 넣는다. 없으면 로그인이 403이다.

## 되돌리기 (사내/루트 모드)
```
docker compose --env-file .env -f docker-compose.yml up -d --build platform-app gojira-app
docker compose rm -sf gate-sso && docker compose restart gateway
```

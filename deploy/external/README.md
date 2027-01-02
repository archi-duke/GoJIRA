# deploy/external — 외부 배포(루트 라우팅: /mobilave·/01·/analyst) 전용 설정

사내 배포는 이 폴더를 쓰지 않는다. 외부 값(접두, 도메인, 매핑표)은 여기에만 둔다(인프라팀 의견 규칙 1·5).

## 구조 (2026-12-22 루트 라우팅)
```
브라우저 ─ https://<외부>/{mobilave|01|analyst|gojira|ragaas} ─ Caddy ─┬─ forward_auth → atalk auth-gate (앞단 로그인, X-Gate-User)
                                                                    ├─ /sso/* → gate-sso 공개 :8080 (+프록시 비밀, SSO 계약 2.0.0)
                                                                    └─ 나머지 → gateway :44300 (경로 그대로)
백엔드(Platform-API·GoJIRA-API·agentd·evald) ─ introspect → gate-sso 내부 :8081 (도커 망, introspect 만)
```
- 이미지는 사내와 같은 **루트 빌드**다. 브라우저 주소만 셸 별칭(`REACT_APP_ROUTE_ALIASES`, 계약 01 §5)으로 바꾼다.
  - `/mobilave` = 셸 첫 화면, `/01` = ZeroOne(agent_plt), `/analyst` = 에이전트 평가(agent_eval, 예전 `/smith` 는 Caddy 가 넘김)
  - `/gojira`, `/ragaas`는 그대로다.
- 셸과 백엔드는 `USE_SSO=true`로 코드 변경 없이 gate-sso를 SSO로 쓴다. mock SSO는 쓰지 않는다.
- gate 헤더를 믿는 곳은 gate-sso 한 곳뿐이다(`tools/gate-sso/README.md`).
- RAGaaS 백엔드는 계정이 하나인 동안 SSO를 켜지 않고 auth-gate에 맡긴다(A-Platform #2990).

## 파일
| 파일 | 커밋 | 내용 |
|---|---|---|
| `compose.external.yml` | O | 셸 env.js 외부 주소·주소 별칭, gate-sso 서비스 (이미지는 루트 빌드 그대로) |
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
  -f docker-compose.yml -f external/compose.external.yml up -d
docker compose restart gateway   # 재생성된 upstream IP 캐시 갱신
```
- 평소 `docker compose up -d`도 외부 모드로 돌게 하려면 `deploy/.env` 끝에 다음을 둔다.
  - `COMPOSE_FILE=docker-compose.yml:external/compose.external.yml`
  - `.env.external`의 값 복사본. `COMPOSE_ENV_FILES`는 `.env` 안에서는 먹지 않는다(셸 env 전용).
  - 같은 키는 뒤의 값이 이긴다. 외부 값을 바꿀 때는 `.env.external`과 `.env` 두 곳을 같이 고친다.
- 이 스택은 외부 전용 모드가 된다. LAN 사용자도 `https://<외부>/mobilave`로 들어온다. 루트 개발 모드와 동시에 돌지 않는다(A-Platform #2889).
- 다른 스택도 같이 바꿔야 한다. 각 스택의 외부 설정에서 다음을 맞춘다.
  - agent-platform(agentd·agentd-admin·evald introspect). web·eval-web은 루트 빌드 그대로.
  - RAGaaS frontend는 루트 빌드 그대로. backend SSO는 계정을 늘리기 전에 켠다.
  - SSO 주소는 `SSO_INTROSPECT_URL=http://gate-sso:8081`(내부 리스너, 또는 각자의 SSO 주소 설정).
- Caddy 프로세스 env에 `GATE_SSO_PROXY_SECRET`(= `.env.external`과 같은 값)을 넣는다. 없으면 로그인이 403이다.

## 되돌리기 (사내/루트 모드)
```
# deploy/.env 끝의 외부 블록(COMPOSE_FILE·복사본)을 지운 뒤
docker compose up -d platform-app gojira-app platform-api gojira-api
docker compose -f docker-compose.yml -f external/compose.external.yml rm -sf gate-sso && docker compose restart gateway
```

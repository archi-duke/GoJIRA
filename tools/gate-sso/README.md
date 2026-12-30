# gate-sso — 외부 배포 전용 SSO 다리

셸을 외부(`https://<외부>/01`)에 열 때 쓴다. 앞단 인증 gate(atalk auth-gate, Caddy `forward_auth`)가 확인한
신원 헤더(`X-Gate-User`)를 셸 SSO 계약 2.0.0으로 바꿔 준다(`docs/platform-contract/02`, `05 §2`).

- 셸과 백엔드(Platform-API, GoJIRA-API, RAGaaS, agentd, evald)는 코드 변경 없이 `USE_SSO=true`로 이 서버를 SSO로 쓴다.
  - 브라우저 쪽은 `REACT_APP_SSO_URL`이 이 서버를 가리킨다(외부 프록시 경유, gate 뒤).
  - 백엔드 쪽은 `SSO_INTROSPECT_URL`이 이 서버를 가리킨다(도커 망 안).
- **사내 배포에는 없다.** 기본 compose에 넣지 않는다. 외부 전용 설정 `deploy/external/`에서만 띄운다.

| 엔드포인트 | 동작 |
|---|---|
| `GET /Account/ADFSLogin?client=` | gate 헤더 → 매핑표 → 1회용 code(60초) → `client?auth=1&code=` 302 |
| `GET /Account/exchange?code=` | code 한 번만 → `{sessionToken}`(8시간) |
| `GET /Account/introspect?token=` | 늘 200. 유효 `{loginid, active:"true"}` / 무효 `{loginid:"", active:"false"}` |
| `GET /Account/Logout?token=&client=` | 토큰 폐기, 허용 client면 302 |

## 리스너 둘
| 리스너 | 기본 | 누가 | 엔드포인트 |
|---|---|---|---|
| 공개 `GATE_SSO_LISTEN` | `:8080` | Caddy만(호스트 `127.0.0.1`에만 publish) | 위 네 개 + `/healthz` |
| 내부 `GATE_SSO_INTERNAL_LISTEN` | `:8081` | shared-net 백엔드 | `introspect`·`/healthz`만, 나머지 404 |

- 백엔드 `SSO_INTROSPECT_URL`은 `http://gate-sso:8081`로 둔다.
- 도커 망 안에서는 포트를 나눠도 같은 망의 컨테이너가 `gate-sso:8080`에 직접 닿을 수 있다.
  - 그래서 `ADFSLogin`은 Caddy만 아는 **프록시 비밀**(`X-Gate-Proxy-Secret` = `GATE_SSO_PROXY_SECRET`)이 맞을 때만 받는다.
  - 비밀을 모르면 `X-Gate-User`를 붙여도 403이다. Caddy는 바깥 요청의 같은 헤더를 먼저 지운다.

## 안전 규칙
- `GATE_SSO_TRUST_GATE_HEADER`는 **기본 꺼짐**이다. 꺼져 있으면 로그인은 모두 403이다.
  - 앞단 프록시가 바깥 요청의 `X-Gate-User`를 **먼저 지우고** gate 결과로 다시 채울 때만 켠다.
- mock SSO와 다르다. `?user=` 오버라이드, 관대 모드, 기본 사용자 폴백이 없다.
- 매핑표에 없는 신원은 403이다. client는 허용 목록과 정확히 같아야 하며, 쿼리는 넣지 않는다.
  - 예외: `GATE_SSO_STATE_CLIENTS`에 있는 client만 `?state=<값>` **하나**를 붙일 수 있다(로그인 위조 방지용).
    값은 `[A-Za-z0-9_-]{1,128}`이고, 다른 쿼리·fragment·인코딩(`%xx`)이 섞이면 400이다.
    콜백은 `client?state=<값>&auth=1&code=`로 돌려보낸다. ATalk 원격 웹(`<origin>/atalk/auth/sso/callback`)이 쓴다.
- code·sessionToken은 `crypto/rand` 32바이트(hex 64자)다. code는 60초, 한 번만 쓴다. 로그에는 code 앞 8자만 남기고 token은 남기지 않는다.
- 켜져 있는데 매핑표나 허용 client가 비어 있거나 프록시 비밀이 32자 미만이면 시작하지 않는다.
- 세션은 메모리에만 있다. 재기동하면 모두 다시 로그인한다.

## 설정 (env)
| 이름 | 기본 | 설명 |
|---|---|---|
| `GATE_SSO_LISTEN` | `:8080` | 공개 리스너 |
| `GATE_SSO_INTERNAL_LISTEN` | `:8081` | 내부 리스너 (공개와 같으면 시작 거부) |
| `GATE_SSO_PROXY_SECRET` | — | Caddy만 아는 비밀, 32자 이상. **커밋하지 않는다** |
| `GATE_SSO_TRUST_GATE_HEADER` | (꺼짐) | `true`일 때만 켜짐 |
| `GATE_SSO_GATE_HEADER` | `X-Gate-User` | |
| `GATE_SSO_USER_MAP_FILE` | — | 한 줄에 `gate신원 loginid`. **실제 값은 커밋하지 않는다** |
| `GATE_SSO_ALLOWED_CLIENTS` | — | 쉼표 구분, 예 `https://<외부>/01/` |
| `GATE_SSO_STATE_CLIENTS` | (없음) | `?state=`를 받아 주는 client(쉼표 구분). 허용 목록에도 자동으로 들어간다 |
| `GATE_SSO_SESSION_TTL` / `GATE_SSO_CODE_TTL` | `8h` / `60s` | |

## 시험
```
cd tools/gate-sso && GOWORK=off go test ./...
```

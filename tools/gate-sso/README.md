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

## 안전 규칙
- `GATE_SSO_TRUST_GATE_HEADER`는 **기본 꺼짐**이다. 꺼져 있으면 로그인은 모두 403이다.
  - 앞단 프록시가 바깥 요청의 `X-Gate-User`를 **먼저 지우고** gate 결과로 다시 채울 때만 켠다.
- mock SSO와 다르다. `?user=` 오버라이드, 관대 모드, 기본 사용자 폴백이 없다.
- 매핑표에 없는 신원은 403이다. client는 허용 목록과 정확히 같아야 하며, 쿼리는 넣지 않는다.
- 켜져 있는데 매핑표나 허용 client가 비어 있으면 시작하지 않는다.
- 세션은 메모리에만 있다. 재기동하면 모두 다시 로그인한다.

## 설정 (env)
| 이름 | 기본 | 설명 |
|---|---|---|
| `GATE_SSO_LISTEN` | `:8080` | |
| `GATE_SSO_TRUST_GATE_HEADER` | (꺼짐) | `true`일 때만 켜짐 |
| `GATE_SSO_GATE_HEADER` | `X-Gate-User` | |
| `GATE_SSO_USER_MAP_FILE` | — | 한 줄에 `gate신원 loginid`. **실제 값은 커밋하지 않는다** |
| `GATE_SSO_ALLOWED_CLIENTS` | — | 쉼표 구분, 예 `https://<외부>/01/` |
| `GATE_SSO_SESSION_TTL` / `GATE_SSO_CODE_TTL` | `8h` / `60s` | |

## 시험
```
cd tools/gate-sso && GOWORK=off go test ./...
```

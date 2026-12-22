# 01. MF 호스트 계약 — Module Federation 규약

> 셸(Platform-App)과 remote(제품 앱) 간 Module Federation 통합 규약.
> 빌드도구: **Vite + @module-federation/vite** (MF 2.0 런타임). remote 도 Vite 로 빌드한다.

## 1. 이름 규약

| 항목 | 규약 | 예 |
|------|------|----|
| 호스트 컨테이너 이름 | `platformApp` (고정) | — |
| remote 컨테이너 이름 | `<제품명 camelCase>App` | `gojiraApp`, `ragaasApp` (예외: ZeroOne Platform 은 product `agent_plt` 에 `agentApp`, 에이전트 평가는 `agent_eval` 에 `evalApp`) |
| remote 엔트리 파일 | `remoteEntry.js` (앱 웹루트 직하) | `http://…/ragaas/remoteEntry.js` |
| 게이트웨이 경로 | `/<제품명>/` — 프론트, `/<제품명>/api/…` — 백엔드 ([05](05-backend-contract.md) §4) | `/gojira/`, `/ragaas/`, `/agent_plt/`, `/agent_eval/` |
| 런타임 env 키 | `REACT_APP_<제품명 대문자>_APP_REMOTE` | `REACT_APP_RAGAAS_APP_REMOTE` |

> env 키의 `REACT_APP_` 접두사는 CRA 잔재지만 **런타임 env(window._env_) 조회는 접두사 무관**하므로
> 기존 배포와의 연속성을 위해 유지한다. 계약의 본질은 키 이름 전체이지 접두사가 아니다.

## 2. Remote 가 셸에 노출해야 하는 것 (exposes)

```js
// remote 의 module federation 설정
exposes: {
  './App': './src/App',            // 필수 — 마운트 진입점
  './manifest': './src/manifest',  // 선택 — 제품 메타 (브랜딩/타이틀바 메뉴, D5)
}
```

- **`./App` 은 필수**이며 default export 로 React 컴포넌트를 내보낸다.
- **`./manifest` 는 선택** — 순수 데이터 default export (컴포넌트/사이드이펙트 금지, 초경량 청크):

  ```js
  export default {
    name: 'GoJIRA',                  // 브랜디드 스코프의 타이틀바 브랜드명
    icon: 'icons/gojira-logo.svg',   // remote base 상대 경로 (public/ 자산)
    menus: [                         // 셸 타이틀바에 등록할 메뉴
      { key: 'map', label: 'Project',
        pages: ['docs', 'issues'],   // 이 메뉴를 활성으로 유지할 내부 페이지 키 (선택)
        authCode: 'X', authLevel: 4  // 권한 게이트 (선택 — 셸이 노출을 거른다)
      },
    ],
  };
  ```

  미노출/로드 실패 시 셸은 registry 폴백(단일 탭, 제품 라벨)으로 동작 — 기존 remote 무수정 호환.
  메뉴 클릭 시 셸은 `page` prop 으로 `key` 를 전달하고, remote 는 내부 라우트로 매핑한다.
- 그 외 추가 expose 는 자유이나 셸이 의존하는 것은 위 둘뿐이다.
- (이행기) GoJIRA-App 의 기존 `./GoJIRAApp` 은 Vite 이전 시 `./App` 으로 표준화한다. (완료)

### 브랜디드 스코프 (D5) — 진입 URL 이 타이틀바를 결정

| 진입 | 브랜드 (아이콘+이름) | 타이틀바 메뉴 |
|---|---|---|
| `/` | 플랫폼 (`PLATFORM_NAME` env, 임시 NETRIX) | 셸 내장 메뉴만 (Account/Notice/Repository, 권한 필터). **제품 탭 없음** — 바디 기본값은 제품 링크 카드 목록(클릭 전까지 어떤 remote 도 연결하지 않는다, D6) |
| `/<제품>` (예: `/gojira`) | 제품 manifest 의 name/icon | **그 제품의 manifest menus** (+ 마스터 USR≥15 에게는 구분선 뒤 셸 내장 메뉴) |

- 두 스코프 모두 로그인 사용자 표시/인증/공지는 셸이 동일 제공.
- 제품 스코프 안의 메뉴 전환은 URL 을 바꾸지 않는다 — URL 은 스코프 진입점. 플랫폼 스코프의
  제품 카드 클릭은 **전체 페이지 네비게이션**(`<a href="/<제품>">`)으로 그 제품 스코프에 진입한다.
  셸 내장 페이지 딥링크(`/account` 등)는 플랫폼 스코프에서 유지.
- 게이트웨이의 `/<제품>/` → `/<제품>` 302 (D4) 와 결합: 어느 주소로 와도 브랜드 있는 화면.
- **제품 연결(remote 등록/fetch)은 그 제품 스코프 진입 시점에만 일어난다** (D6). remote 등록은
  MF 런타임에 `registerRemotes`를 호출하는 순간 곧 연결(remoteEntry.js fetch)이므로, 셸은 이를
  스코프 진입 시점까지 지연한다 — **빌드타임 federation config 에 정적 `remotes` 를 선언하면 이
  지연이 무력화**되니(host bootstrap 이 스코프 무관하게 즉시 fetch) 셸 vite.config 에는 정적
  `remotes` 를 선언하지 않는다.

### 마운트 컴포넌트 계약 (props)

```ts
interface RemoteAppProps {
  /** introspect 로 확정된 사용자 loginid. 셸이 인증 완료 후에만 remote 를 마운트하므로 항상 존재 */
  user: string;
  /** 권한 맵 — GET /Account/me 응답의 authority. 예: { USR: 15, GITRP: 4 } */
  authority: Record<string, number> | null;
  /** 셸 탭 재클릭 등으로 초기 화면 복귀를 요구할 때 증가하는 카운터 */
  resetKey?: number;
  /** 셸이 선택한 현재 메뉴/페이지 키 (manifest.menus 의 key 네임스페이스).
   *  타이틀바 메뉴 클릭 시 갱신 — remote 는 이 값을 내부 라우트로 매핑한다.
   *  단일 메뉴 제품(현 GoJIRA)은 무시해도 무방 */
  page?: string;
  /** 셸이 remote 에 배정한 URL 프리픽스 (라우팅 표준 도입 시). 예: '/ragaas' */
  basePath?: string;
  /** remote 내부 페이지 전환을 셸에 알림 — 셸 탭 활성화 판정·현재 과제 추적용.
   *  ctx.projectCode: 현재 선택된 과제 코드 (없으면 ''). remote 는 페이지 전환마다 +
   *  마운트 직후(복원 상태 동기화) 호출한다 */
  onNavigate?: (page: string, ctx?: { projectCode?: string }) => void;
}
```

- **remote `./App` 은 바디 전용이다** (2026-07-07 D4). 크롬 — 타이틀바·전역 네비(플랫폼 메뉴)·
  로그인 사용자 표시 — 은 셸 단독 소유. remote 는 자기 컨텐츠 영역만 렌더한다.
  브라우저 사용자용 standalone 화면은 없다: 게이트웨이가 `/<제품>/` HTML 진입을 셸 딥링크
  `/<제품>` 으로 302 수렴시킨다. 제품 단독 실행은 dev 서버(vite) 전용.
- **onNavigate 의 page 키는 remote 자유.** 셸은 자기가 아는 키(탭 키·registry 에 등록된
  subPages)만 탭 활성 판정에 반영하고, **모르는 키는 무시한다(현재 탭 유지)** — remote 는 내부
  라우트 키를 그대로 보고해도 안전하다. ctx.projectCode 는 키와 무관하게 항상 반영된다.
- **상태 공유는 이 props 와 콜백이 전부다.** sessionStorage 를 셸↔remote 채널로 쓰지 않는다
  (기존 `gojira_page`/`gojira_project` magic string 채널은 2026-07-06 D12 로 제거 — 셸은 더 이상 읽지 않는다).
- remote 내부 전용 UI 상태(sessionStorage)는 자유이나 키에 `<제품명>_` 접두사를 붙여 네임스페이스를 분리한다.
  remote 의 새로고침 복원(자기 세션키 사용)은 내부 구현으로 허용 — 복원 후 마운트 보고(onNavigate)로 셸과 동기화.
- **셸 URL**: 셸이 탭 수준 딥링크(`/account` 등, history API)를 소유한다. remote 내부 페이지는 URL 에 반영하지
  않는다 — remote 별 딥링크가 필요해지면 `basePath` 계약으로 확장.

### 제품 키 = URL 세그먼트 = 앱 스코프 (2026-12-21 명문화)

registry 의 `product` 값 하나가 세 가지를 동시에 정한다 — 셋을 따로 정할 수 없다:

1. 셸 딥링크 경로 `/<product>` 와 게이트웨이 프리픽스 `/<product>/`, `/<product>/api/`
2. 앱 스코프 — 셸은 `/<product>` 진입 시 `GET /Account/me?app=<product>` 로 authority 를 조회한다
3. Account/Notice 데이터 분리 키 (`AuthGroup.app`, `Notice.app`, [05](05-backend-contract.md) §5.5)

제품 백엔드가 Platform-API 를 호출할 때도 같은 값(`?app=<product>`)을 써야 한다.
예: ZeroOne Platform 은 product `agent_plt` → 경로 `/agent_plt`, 그룹 `app=agent_plt`, agentd 도 `app=agent_plt`.

### 권한 게이트 판정 규칙 (2026-12-21 개정)

registry 항목에 `authCode/authLevel` 이 있으면 셸은 **그 제품 스코프**(`app=<product>`)의 authority 로 판정한다.

| 위치 | 판정에 쓰는 authority | 동작 |
|------|------------------------|------|
| 플랫폼 홈(`/`) 제품 카드 | 그 제품 스코프 (`/Account/me?app=<product>`, authCode 있는 제품만 조회) | 미달이면 카드 숨김 |
| 제품 스코프(`/<product>`) 진입 | 그 제품 스코프 | 판정 전 "권한 확인 중", 미달이면 "권한 없음" 안내 — **remote(remoteEntry/manifest)를 연결하지 않는다** |
| 제품 스코프 타이틀바 메뉴 | 그 제품 스코프 | remote `./manifest` 의 메뉴별 `authCode/authLevel` 로 필터 |

- `authCode: null` 제품(GoJIRA, RAGaaS)은 종전대로 전체 노출.
- 셸 게이트는 UX 차단이다. **제품 백엔드는 여전히 `/Account/me?app=<product>` 로 자체 인가해야 한다** (직접 API 호출 방어).
- 개정 전에는 홈 카드가 platform 스코프 authority 로 판정돼, 카드 노출용 보조 그룹(platform 스코프에 같은 코드)이 필요했다. 개정 후에는 불필요하다.

## 3. 셸이 remote 에 노출하는 것 (호스트 expose — MF 2.0 양방향)

| 모듈 | 내용 | 계약 문서 |
|------|------|-----------|
| `platformApp/auth` | 인증 런타임 (getToken/authFetch/…) | [02-auth](02-auth-contract.md) |
| `platformApp/notice` | NoticeCenter 위젯 | [03-notice](03-notice-contract.md) |

- 이 모듈들은 **셸 부트스트랩(host-init) 시점에 로드 완료**되어 있다. remote 는 자신의 어떤 코드 경로에서든
  즉시 import 할 수 있다 (lazy 초기화 대기 불필요).
- remote 는 standalone 모드에서 이 모듈이 없을 때의 폴백을 갖춰야 한다 ([02](02-auth-contract.md) §5).

## 4. shared 정책 (singleton 목록과 버전 협상)

```js
shared: {
  react:              { singleton: true },
  'react-dom':        { singleton: true },
  '@platform/web-ui': { singleton: true },   // 도입 시점부터
}
```

| 규칙 | 내용 |
|------|------|
| singleton 목록 | `react`, `react-dom`, `@platform/web-ui` — **이 3개 외에는 singleton 금지** (각 앱이 자기 버전 번들) |
| 버전 정책 | React 메이저는 플랫폼이 공지 (현재 **19.x**). remote 는 같은 메이저의 semver range 로 의존 선언 |
| strictVersion | 사용하지 않음 — MF 2.0 런타임 협상에 맡기고, 협상 실패는 콘솔 경고로 노출 |
| requiredVersion | package.json 의 range 를 그대로 사용 (수동 고정 문자열 금지 — 기존 `'^19.2.4'` 하드코딩이 유발한 이중 관리 제거) |

> **왜 3개만인가**: singleton 은 "버전이 어긋나면 앱이 안 뜨는" 계약이다. 런타임이 반드시 하나여야 하는 것
> (React 인스턴스, 모달 레지스트리를 가진 web-ui)만 올리고, 나머지(react-markdown, mermaid 등)는
> 각 remote 가 자기 번들에 갖는다. 중복 다운로드 비용 < 버전 결합 비용.

## 5. Remote URL 결정 (런타임, 재빌드 없이)

셸은 remote 를 **빌드타임에 고정하지 않는다**. 등록·URL 결정은 전부 런타임:

1. 셸 registry(`src/apps/registry`) 에 제품 엔트리 추가 — key/label/authCode/authLevel/remote 이름 (코드 변경, 셸 재빌드 1회).
2. remote URL 은 `window._env_.REACT_APP_<제품>_APP_REMOTE` 에서 읽는다. 미설정 시 dev 폴백(localhost 포트).
3. MF 런타임(`@module-federation/vite` 의 runtime API — `registerRemotes`/dynamic remote)으로 해당 URL 의
   `remoteEntry.js` 를 로드한다. 현재 CRA 구현의 promise-based dynamic remote (Platform-App/craco.config.js:13)와
   의미상 동일 — Vite 이전 시 MF 2.0 runtime API 로 대체한다.

### 자산 경로 (publicPath)

- remote 의 chunk/이미지 등 부속 자산은 **remoteEntry.js 가 로드된 origin+경로 기준으로 상대 해석**되어야 한다
  (webpack `publicPath: 'auto'` 상당 — MF 2.0 `getPublicPath` 지원). **절대경로(`/static/…`) 인라인 금지** —
  게이트웨이의 `/<app>/` 프리픽스 아래에서 깨진다.
- 게이트웨이는 remote 정적 자산에 CORS 헤더를 붙여 셸 origin 에서의 로드를 허용한다 (동일 origin 게이트웨이 경유가 기본이라
  통상 불필요하나, dev 크로스포트(3000→3001) 대비 nginx 설정 유지).

### base path (외부 배포 접두, 2026-12-22)

셸을 하위 경로 아래(예: 외부 `https://<외부>/01`)에서도 서빙할 수 있도록 **빌드 base 를 build arg 로** 받는다.

- 셸: `VITE_BASE` (기본 `/`). 외부 빌드만 `/01/`. 셸의 `BASE_PATH`(라우팅·SSO client·쿠키 path)는 이 값에서 파생 (`src/platform/basePath.js`).
- remote: `VITE_BASE` (기본 `/<제품>/`). 외부 빌드만 `/01/<제품>/`. 런타임 env 로 바꿀 수 없으므로 **환경별 이미지**를 만든다.
- 게이트웨이는 바뀌지 않는다. 외부 프록시(Caddy)가 `/01` 을 떼고 넘긴다. 게이트웨이 302(`= /<제품>/` → `/<제품>`)는 외부 프록시가 Location 에 접두를 붙인다.
- 기본값(사내)은 지금 산출물·동작과 같아야 한다. 외부용 값(`/01`, 외부 도메인)은 소스에 넣지 않는다.

### 브라우저 주소 별칭 (셸 전용, 2026-12-22)

접두 없이(루트 빌드 그대로) 브라우저 주소의 첫 조각만 다른 이름으로 쓸 때. 현재 외부 배포가 이 방식이다.

- 셸 env `REACT_APP_ROUTE_ALIASES` (기본 빈값 = 별칭 없음). 예: `home=mobilave,agent_plt=01,agent_eval=smith`
  - 왼쪽은 셸 키(`home` = 플랫폼 첫 화면, 제품 키, 플랫폼 내장 페이지), 오른쪽은 주소 첫 조각.
- 셸은 주소를 읽을 때 별칭을 키로 바꾸고(`/01` → `agent_plt`), pushState·홈 카드 링크·첫 화면 이동에서 키를 별칭으로 바꾼다(`src/platform/routeAlias.js`).
  원래 키 경로(`/agent_plt`)도 계속 열린다.
- 첫 화면 별칭이 있으면 SSO client 는 `<origin>/<별칭>/` 이다(02 §4).
- 바뀌는 것은 브라우저 주소뿐이다. 자산·API·remote 경로는 그대로이고 gateway 도 바뀌지 않는다
  (별칭 경로는 gateway `location /` = 셸 SPA 로 떨어진다). remote 는 셸 URL 경로를 읽지 않아야 한다.
- 첫 화면 카드 이름도 배포별로 덮어쓸 수 있다: 셸 env `REACT_APP_HOME_CARDS`(기본 빈값), `<product>=<제목>|<부제>|<배지>` 를 쉼표로 (`src/platform/homeCards.js`).
  배지는 아이콘이 없는 카드의 동그라미 글자(1~3자, 비우면 제목 첫 글자). 더 긴 값은 지금은 버린다 — 나중에 같은 칸에 아이콘 주소를 받을 자리.
  카드만 바뀌고, 제품 스코프 타이틀바 브랜드명(manifest `name` / `productLabel`)은 그대로다.

## 6. 로드 실패 폴백 (셸 책임)

- 셸은 remote import 를 ErrorBoundary + Suspense 로 감싼다. remote 다운 시 해당 탭만 폴백 UI("연결할 수 없습니다" + 재시도)를
  보여주고 **셸과 다른 remote 는 계속 동작**해야 한다.
- 재시도는 MF 런타임의 remote 재로드로 구현한다 (기존 구현은 ErrorBoundary state 만 리셋해 실패 컨테이너가 캐시에 남는
  결함이 있음 — P1 에서 수정).

## 7. Standalone 모드 (remote 의무)

- remote 는 셸 없이 자기 포트에서 단독 실행 가능해야 한다 (개발·장애 격리 목적).
- standalone 에서는: 인증 폴백([02](02-auth-contract.md) §5), 자체 최소 크롬(타이틀/네비) 허용, `platformApp/*` import 실패를
  안전하게 처리.

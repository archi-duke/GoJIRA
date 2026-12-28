// 셸 base path — 외부 배포(예: https://<외부>/01)처럼 셸을 하위 경로 아래에서 서빙할 때의 접두.
//
// 단일 출처는 빌드 base (vite.config `base` ← build arg VITE_BASE, 기본 '/').
// 사내 배포는 기본값 그대로라 BASE_PATH = '' 이고, 아래 함수들은 지금과 같은 값을 돌려준다
// (URL·SSO client·쿠키 path 가 바뀌지 않는다). 외부 빌드만 VITE_BASE=/01/ → BASE_PATH='/01'.
// 게이트웨이(nginx)는 바뀌지 않는다 — 외부 프록시(Caddy)가 /01 을 떼고 넘긴다.
import { ROUTE_ALIASES, canonicalShellPath } from './routeAlias.js';

const baseUrl = (import.meta.env && import.meta.env.BASE_URL) || '/';

/** '' (root) 또는 '/01' 처럼 끝 슬래시 없는 접두 */
export const BASE_PATH = normalizeBase(baseUrl);

export function normalizeBase(b) {
  const s = String(b || '/').trim();
  if (s === '' || s === '/' || s === './') return '';
  return ('/' + s.replace(/^\/+/, '')).replace(/\/+$/, '');
}

/** location.pathname 에서 base 를 뗀 셸 경로 ('/', '/agent_plt', '/account' …) */
export function stripBase(pathname, base = BASE_PATH) {
  const p = pathname || '/';
  if (!base) return p;
  if (p === base) return '/';
  return p.startsWith(base + '/') ? p.slice(base.length) : p;
}

/** 셸 경로('/account')에 base 를 붙인 브라우저 경로 */
export function withBase(path, base = BASE_PATH) {
  const p = path.startsWith('/') ? path : '/' + path;
  return base + p;
}

/**
 * SSO ADFSLogin/Logout 의 client (콜백 주소).
 * base 가 없으면 지금과 똑같이 origin 만 보낸다 (계약 02 §4, 끝 슬래시 없음).
 * base 가 있으면 origin + base + '/' — 외부 프록시의 handle_path /01/* 에 걸리도록 끝 슬래시를 붙인다.
 * 첫 화면 별칭(routeAlias 'home')이 있으면 origin + '/<별칭>/' — 로그인 뒤 셸 첫 화면으로 돌아온다.
 */
export function ssoClient(origin = window.location.origin, base = BASE_PATH, homeSeg = ROUTE_ALIASES.toAlias.home || '') {
  if (base) return `${origin}${base}/`;
  return homeSeg ? `${origin}/${homeSeg}/` : origin;
}

/** SSO_SESSION 등 셸 쿠키의 path — 심기와 지우기가 반드시 같은 값을 써야 한다 */
export const COOKIE_PATH = BASE_PATH || '/';

/** public/ 정적 파일 URL ('icons/x.svg' → '/icons/x.svg' 또는 '/01/icons/x.svg') */
export function publicUrl(rel) {
  return withBase('/' + String(rel).replace(/^\/+/, ''));
}

/**
 * 브라우저 주소를 별칭 경로로 맞출 때의 새 주소 (pathname+search+hash). 바꿀 것이 없으면 null.
 * base 바깥 경로는 건드리지 않는다. 새로 불러오지 않도록 호출 쪽은 history.replaceState 를 쓴다.
 */
export function canonicalUrl(loc = window.location, base = BASE_PATH, aliases = ROUTE_ALIASES) {
  const p = loc.pathname || '/';
  if (base && p !== base && !p.startsWith(base + '/')) return null;
  const next = withBase(canonicalShellPath(stripBase(p, base), aliases), base);
  return next === p ? null : next + (loc.search || '') + (loc.hash || '');
}

/** 지금 주소가 원래 키 경로(/agent_plt …)면 별칭 경로(/01 …)로 바꾼다 (새로 불러오지 않음) */
export function canonicalizeLocation() {
  const next = canonicalUrl();
  if (next) window.history.replaceState(window.history.state, '', next);
}

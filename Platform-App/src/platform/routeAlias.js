// 셸 브라우저 주소 별칭 — 외부 배포에서 셸 첫 화면·제품 탭을 다른 이름의 경로로 열 때 쓴다.
//
// 설정: env.js REACT_APP_ROUTE_ALIASES = "home=mobilave,agent_plt=01,agent_eval=analyst"
//   - 왼쪽은 셸 키: 'home'(플랫폼 첫 화면), 제품 키(agent_plt …), 플랫폼 내장 페이지(account …)
//   - 오른쪽은 브라우저 주소의 첫 경로 조각
// 기본은 빈값이다. 빈값이면 아래 함수들은 지금과 같은 값을 돌려준다 (사내 배포 영향 없음).
//
// 바뀌는 것은 브라우저 주소뿐이다. 자산·API·remote 경로(/agent_plt/…, /agent_eval/…)는
// gateway 그대로이고, 별칭 경로(/01, /analyst, /mobilave)는 gateway 의 location / (셸 SPA)로 떨어진다.
// 원래 키 경로(/agent_plt)도 계속 열린다.
import config from '../config.js';

const SEG = /^[A-Za-z0-9_-]+$/;

/** "home=mobilave,agent_plt=01" → { toAlias: {home:'mobilave',…}, toKey: {mobilave:'home',…} } (잘못된 항목은 버림) */
export function parseAliases(raw) {
  const toAlias = {};
  const toKey = {};
  for (const part of String(raw || '').split(',')) {
    const [k, a, ...rest] = part.split('=').map((s) => s.trim());
    if (rest.length || !k || !a || !SEG.test(k) || !SEG.test(a)) continue;
    if (toAlias[k] || toKey[a.toLowerCase()]) continue; // 첫 항목 우선
    toAlias[k] = a;
    toKey[a.toLowerCase()] = k;
  }
  return { toAlias, toKey };
}

export const ROUTE_ALIASES = parseAliases(config.ROUTE_ALIASES);

/** 브라우저 주소 첫 조각 → 셸 키. 별칭이 아니면 그대로 ('' 은 '' — 첫 화면) */
export function keyFromSeg(seg, aliases = ROUTE_ALIASES) {
  const s = seg || '';
  return aliases.toKey[s.toLowerCase()] || s;
}

/** 셸 키 → 브라우저 주소 첫 조각. 별칭이 없으면 그대로 */
export function segFromKey(key, aliases = ROUTE_ALIASES) {
  return aliases.toAlias[key] || key;
}

/** 셸 첫 화면의 브라우저 경로. 별칭이 없으면 '/' */
export function homePath(aliases = ROUTE_ALIASES) {
  return aliases.toAlias.home ? `/${aliases.toAlias.home}` : '/';
}

/** 셸 키('home', 'account', 'agent_plt' …) → 브라우저 경로 ('/', '/mobilave', '/01' …) */
export function pathFromKey(key, aliases = ROUTE_ALIASES) {
  return key === 'home' ? homePath(aliases) : `/${segFromKey(key, aliases)}`;
}

/**
 * 셸 경로(base 뗀 값)를 별칭 경로로 맞춘다 — 같은 화면이 두 주소로 보이지 않게 (사람이 보는 주소 = 별칭 하나).
 *   '/' → '/mobilave', '/agent_plt/x' → '/01/x', '/agent_eval' → '/analyst'. 별칭·별칭 없는 키는 그대로.
 * 첫 조각만 바꾸고 뒤쪽 경로는 그대로 둔다. 별칭이 비면 늘 입력 그대로 (사내 배포 영향 없음).
 */
export function canonicalShellPath(path, aliases = ROUTE_ALIASES) {
  const p = path || '/';
  const m = /^\/([^/]*)(.*)$/.exec(p);
  if (!m) return p;
  const [, seg, rest] = m;
  if (seg === '') return aliases.toAlias.home ? `/${aliases.toAlias.home}${rest}` : p;
  const alias = aliases.toAlias[seg];
  return alias ? `/${alias}${rest}` : p;
}

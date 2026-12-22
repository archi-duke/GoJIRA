// 셸 첫 화면 카드 이름 덮어쓰기 — 배포별로 카드 제목·부제를 바꿀 때 쓴다.
//
// 설정: env.js REACT_APP_HOME_CARDS = "agent_plt=Agent Platform|(ZeroOne),agent_eval=Agent 감시·평가|(Smith)"
//   - 항목은 쉼표로 나눈다: <product 키>=<제목>[|<부제>]
//   - 제목을 비우면 기본 제목을 쓴다 ("agent_plt=|(ZeroOne)" → 부제만 더함)
// 기본은 빈값이다. 빈값이면 카드는 지금처럼 registry 의 productLabel(없으면 label) 한 줄이다 (사내 영향 없음).
// 카드만 바뀐다. 제품 스코프 타이틀바 브랜드명(manifest name / productLabel)은 그대로다.
import config from '../config.js';

const KEY = /^[A-Za-z0-9_-]+$/;

/** "a=제목|부제,b=제목" → { a: {title:'제목', subtitle:'부제'}, b: {title:'제목', subtitle:''} } (잘못된 항목은 버림) */
export function parseHomeCards(raw) {
  const out = {};
  for (const part of String(raw || '').split(',')) {
    const i = part.indexOf('=');
    if (i < 0) continue;
    const key = part.slice(0, i).trim();
    const [title = '', subtitle = '', ...rest] = part.slice(i + 1).split('|').map((s) => s.trim());
    if (!KEY.test(key) || rest.length || (!title && !subtitle) || out[key]) continue;
    out[key] = { title, subtitle };
  }
  return out;
}

export const HOME_CARDS = parseHomeCards(config.HOME_CARDS);

/** registry 항목 → 카드에 쓸 { title, subtitle }. 덮어쓰기가 없으면 { 지금 이름, '' } */
export function cardText(app, cards = HOME_CARDS) {
  const base = app.productLabel || app.label || '';
  const o = cards[app.product];
  return { title: (o && o.title) || base, subtitle: (o && o.subtitle) || '' };
}

// node --test src/platform/homeCards.test.mjs — 설정이 비면 카드 이름이 지금과 같은지 고정한다.
import test from 'node:test';
import assert from 'node:assert/strict';
import { parseHomeCards, cardText, HOME_CARDS } from './homeCards.js';

const APPS = [
  { product: 'gojira', label: 'Project', productLabel: 'GoJIRA' },
  { product: 'ragaas', label: 'RAGaaS', productLabel: 'RAGaaS' },
  { product: 'agent_plt', label: 'ZeroOne Platform', productLabel: 'ZeroOne Platform' },
  { product: 'agent_eval', label: '에이전트 평가', productLabel: '에이전트 평가' },
  { product: 'x', label: 'OnlyLabel' },
];

test('설정이 비면 지금과 같다: 제목 = productLabel(없으면 label), 부제 없음', () => {
  assert.deepEqual(HOME_CARDS, {});
  for (const raw of ['', undefined, null, ' , ,']) assert.deepEqual(parseHomeCards(raw), {});
  for (const a of APPS) assert.deepEqual(cardText(a, {}), { title: a.productLabel || a.label, subtitle: '' });
});

test('외부 설정 (#3128)', () => {
  const c = parseHomeCards('agent_plt=Agent Platform|(ZeroOne),agent_eval=Agent 감시·평가|(Smith)');
  assert.deepEqual(cardText(APPS[2], c), { title: 'Agent Platform', subtitle: '(ZeroOne)' });
  assert.deepEqual(cardText(APPS[3], c), { title: 'Agent 감시·평가', subtitle: '(Smith)' });
  assert.deepEqual(cardText(APPS[0], c), { title: 'GoJIRA', subtitle: '' }); // 설정 없는 카드는 그대로
});

test('제목만 / 부제만 / 잘못된 항목', () => {
  const c = parseHomeCards('gojira=GoJIRA Pro,ragaas=|(RAG),bad,=x,y=,z=a|b|c,gojira=Dup');
  assert.deepEqual(c, { gojira: { title: 'GoJIRA Pro', subtitle: '' }, ragaas: { title: '', subtitle: '(RAG)' } });
  assert.deepEqual(cardText(APPS[1], c), { title: 'RAGaaS', subtitle: '(RAG)' });
});

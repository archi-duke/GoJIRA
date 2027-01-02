// node --test src/platform/routeAlias.test.mjs — 별칭이 비면 지금과 같은 값을 내는지 고정한다.
import test from 'node:test';
import assert from 'node:assert/strict';
import { parseAliases, keyFromSeg, segFromKey, homePath, pathFromKey, ROUTE_ALIASES } from './routeAlias.js';
import { ssoClient } from './basePath.js';

const O = 'https://example.test';
const EMPTY = parseAliases('');
const EXT = parseAliases('home=mobilave,agent_plt=01,agent_eval=analyst');

test('기본(env 없음)은 별칭 없음', () => {
  assert.deepEqual(ROUTE_ALIASES, { toAlias: {}, toKey: {} });
  for (const raw of ['', undefined, null, ' , ,']) assert.deepEqual(parseAliases(raw), EMPTY);
});

test('별칭이 비면 지금과 같다: 경로 읽기·pushState·카드 링크·SSO client', () => {
  for (const s of ['', 'agent_plt', 'agent_eval', 'gojira', 'ragaas', 'account', '01', 'mobilave']) {
    assert.equal(keyFromSeg(s, EMPTY), s);
  }
  for (const k of ['agent_plt', 'gojira', 'account']) {
    assert.equal(segFromKey(k, EMPTY), k);
    assert.equal(pathFromKey(k, EMPTY), `/${k}`);
  }
  assert.equal(homePath(EMPTY), '/');
  assert.equal(pathFromKey('home', EMPTY), '/');
  assert.equal(ssoClient(O, '', ''), O); // 계약 02 §4: origin 그대로, 끝 슬래시 없음
});

test('외부 별칭', () => {
  assert.equal(keyFromSeg('mobilave', EXT), 'home');
  assert.equal(keyFromSeg('01', EXT), 'agent_plt');
  assert.equal(keyFromSeg('analyst', EXT), 'agent_eval');
  assert.equal(keyFromSeg('Analyst', EXT), 'agent_eval'); // 대소문자 무시
  assert.equal(keyFromSeg('agent_plt', EXT), 'agent_plt'); // 원래 키 경로도 열림
  assert.equal(keyFromSeg('gojira', EXT), 'gojira');
  assert.equal(pathFromKey('home', EXT), '/mobilave');
  assert.equal(pathFromKey('agent_plt', EXT), '/01');
  assert.equal(pathFromKey('agent_eval', EXT), '/analyst');
  assert.equal(pathFromKey('gojira', EXT), '/gojira');
  assert.equal(pathFromKey('account', EXT), '/account');
  assert.equal(ssoClient(O, '', 'mobilave'), `${O}/mobilave/`);
});

test('잘못된 항목은 버림', () => {
  const a = parseAliases('home=mobilave,bad,=x,y=,a=b=c,agent_plt=../x,home=other,gojira=mobilave,ok=fine');
  assert.deepEqual(a.toAlias, { home: 'mobilave', ok: 'fine' });
});

test('주소창 별칭 하나로: canonicalShellPath / canonicalUrl', async () => {
  const { canonicalShellPath } = await import('./routeAlias.js');
  const { canonicalUrl } = await import('./basePath.js');
  // 별칭이 비면 그대로
  for (const p of ['/', '/agent_plt', '/agent_plt/x', '/account', '/01']) assert.equal(canonicalShellPath(p, EMPTY), p);
  assert.equal(canonicalUrl({ pathname: '/agent_plt/x', search: '?y=1', hash: '' }, '', EMPTY), null);
  // 외부 별칭
  assert.equal(canonicalShellPath('/', EXT), '/mobilave');
  assert.equal(canonicalShellPath('/agent_plt', EXT), '/01');
  assert.equal(canonicalShellPath('/agent_plt/', EXT), '/01/');
  assert.equal(canonicalShellPath('/agent_plt/x/y', EXT), '/01/x/y');
  assert.equal(canonicalShellPath('/agent_eval', EXT), '/analyst');
  for (const p of ['/01', '/01/x', '/analyst', '/mobilave', '/mobilave/', '/gojira', '/account', '/agent_pltx']) {
    assert.equal(canonicalShellPath(p, EXT), p);
  }
  // query·hash 유지, 바뀔 것 없으면 null
  assert.equal(canonicalUrl({ pathname: '/agent_plt/x', search: '?y=1', hash: '#h' }, '', EXT), '/01/x?y=1#h');
  assert.equal(canonicalUrl({ pathname: '/', search: '?auth=1&code=c', hash: '' }, '', EXT), '/mobilave?auth=1&code=c');
  assert.equal(canonicalUrl({ pathname: '/01', search: '', hash: '' }, '', EXT), null);
  // base 가 있으면 base 는 두고 안쪽만, base 바깥은 건드리지 않음
  assert.equal(canonicalUrl({ pathname: '/b/agent_eval', search: '', hash: '' }, '/b', EXT), '/b/analyst');
  assert.equal(canonicalUrl({ pathname: '/other/agent_eval', search: '', hash: '' }, '/b', EXT), null);
});

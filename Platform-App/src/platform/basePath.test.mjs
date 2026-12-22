// node --test src/platform/basePath.test.mjs — BASE_PATH='' 이면 지금과 같은 값을 내는지 고정한다.
import test from 'node:test';
import assert from 'node:assert/strict';
import { normalizeBase, stripBase, withBase, ssoClient, BASE_PATH, COOKIE_PATH } from './basePath.js';

const O = 'https://example.test';

test('기본 빌드(base /)는 접두 없음', () => {
  assert.equal(BASE_PATH, '');
  assert.equal(COOKIE_PATH, '/');
  for (const b of ['/', '', './', undefined]) assert.equal(normalizeBase(b), '');
});

test("BASE_PATH='' 이면 지금과 같다: 경로·SSO client·pushState", () => {
  for (const p of ['/', '/agent_plt', '/account', '/gojira']) {
    assert.equal(stripBase(p, ''), p);
    assert.equal(withBase(p, ''), p);
  }
  assert.equal(ssoClient(O, ''), O); // 계약 02 §4: origin 그대로, 끝 슬래시 없음
});

test('외부 base /01', () => {
  assert.equal(normalizeBase('/01/'), '/01');
  assert.equal(stripBase('/01', '/01'), '/');
  assert.equal(stripBase('/01/', '/01'), '/');
  assert.equal(stripBase('/01/agent_plt', '/01'), '/agent_plt');
  assert.equal(stripBase('/010/x', '/01'), '/010/x'); // 접두 경계 확인
  assert.equal(withBase('/account', '/01'), '/01/account');
  assert.equal(withBase('/', '/01'), '/01/');
  assert.equal(ssoClient(O, '/01'), `${O}/01/`);
});

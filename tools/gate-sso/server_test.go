package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const client = "https://ext.example/01/"
const secret = "0123456789abcdef0123456789abcdef-test"

func newTest(t *testing.T, trust bool) (*Server, *time.Time) {
	t.Helper()
	s, err := NewServer(Config{
		TrustGateHeader: trust,
		UserMap:         map[string]string{"Alice@Example.com": "alice.k"},
		AllowedClients:  []string{client},
		ProxySecret:     secret,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	return s, &now
}

// do 는 Caddy 를 거친 공개 리스너 요청을 흉내 낸다 (프록시 비밀이 붙음). hdr 로 덮어쓸 수 있다.
func do(s *Server, path string, hdr map[string]string) *httptest.ResponseRecorder {
	h := map[string]string{ProxySecretHeader: secret}
	for k, v := range hdr {
		h[k] = v
	}
	return serve(s.PublicHandler(), path, h)
}

func serve(handler http.Handler, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func loginPath(c string) string { return "/Account/ADFSLogin?client=" + url.QueryEscape(c) }

func codeFrom(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusFound {
		t.Fatalf("302 기대, %d %s", rec.Code, rec.Body)
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	if !strings.HasPrefix(rec.Header().Get("Location"), client+"?auth=1&code=") {
		t.Fatalf("콜백 주소가 다름: %s", loc)
	}
	return loc.Query().Get("code")
}

func exchange(s *Server, code string) (*httptest.ResponseRecorder, string) {
	rec := do(s, "/Account/exchange?code="+url.QueryEscape(code), nil)
	var d map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	return rec, d["sessionToken"]
}

func introspect(s *Server, tok string) map[string]string {
	rec := do(s, "/Account/introspect?token="+url.QueryEscape(tok), nil)
	var d map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if rec.Code != http.StatusOK {
		d["_status"] = "non-200"
	}
	return d
}

// 기본 설정(env 없음)은 신뢰 꺼짐이어야 한다.
func TestDefaultConfigTrustOff(t *testing.T) {
	cfg, err := configFromEnv(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TrustGateHeader {
		t.Fatal("기본값이 신뢰 켜짐")
	}
	for _, v := range []string{"", "1", "yes", "TRUE "} {
		c, _ := configFromEnv(func(k string) string {
			if k == "GATE_SSO_TRUST_GATE_HEADER" {
				return v
			}
			return ""
		})
		if c.TrustGateHeader != (strings.TrimSpace(strings.ToLower(v)) == "true") {
			t.Fatalf("%q 해석이 다름: %v", v, c.TrustGateHeader)
		}
	}
}

func TestTrustOffRejectsEvenWithHeader(t *testing.T) {
	s, _ := newTest(t, false)
	rec := do(s, loginPath(client), map[string]string{"X-Gate-User": "alice@example.com"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("신뢰 꺼짐인데 %d", rec.Code)
	}
}

func TestLoginRejections(t *testing.T) {
	s, _ := newTest(t, true)
	cases := []struct {
		name string
		path string
		hdr  map[string]string
		want int
	}{
		{"헤더 없음", loginPath(client), nil, http.StatusForbidden},
		{"매핑 밖", loginPath(client), map[string]string{"X-Gate-User": "mallory@example.com"}, http.StatusForbidden},
		{"허용 밖 client", loginPath("https://evil.example/"), map[string]string{"X-Gate-User": "alice@example.com"}, http.StatusBadRequest},
		{"client 경로 다름", loginPath("https://ext.example/"), map[string]string{"X-Gate-User": "alice@example.com"}, http.StatusBadRequest},
		{"client 없음", "/Account/ADFSLogin", map[string]string{"X-Gate-User": "alice@example.com"}, http.StatusBadRequest},
		{"다른 헤더 이름", loginPath(client), map[string]string{"X-User-Id": "alice.k"}, http.StatusForbidden},
	}
	for _, c := range cases {
		if rec := do(s, c.path, c.hdr); rec.Code != c.want {
			t.Errorf("%s: %d 기대, %d", c.name, c.want, rec.Code)
		}
	}
}

func TestUserOverrideIgnored(t *testing.T) {
	s, _ := newTest(t, true)
	rec := do(s, loginPath(client)+"&user=duke.kimm", map[string]string{"X-Gate-User": "alice@example.com"})
	_, tok := exchange(s, codeFrom(t, rec))
	if got := introspect(s, tok)["loginid"]; got != "alice.k" {
		t.Fatalf("?user= 가 먹힘: %s", got)
	}
}

func TestFlowAndCodeOneTime(t *testing.T) {
	s, _ := newTest(t, true)
	code := codeFrom(t, do(s, loginPath(client), map[string]string{"X-Gate-User": " ALICE@example.com "}))
	rec, tok := exchange(s, code)
	if rec.Code != http.StatusOK || tok == "" {
		t.Fatalf("exchange 실패 %d", rec.Code)
	}
	if d := introspect(s, tok); d["loginid"] != "alice.k" || d["active"] != "true" {
		t.Fatalf("introspect %v", d)
	}
	if rec, _ := exchange(s, code); rec.Code != http.StatusBadRequest {
		t.Fatalf("code 두 번 쓰임: %d", rec.Code)
	}
}

func TestExpiry(t *testing.T) {
	s, now := newTest(t, true)
	code := codeFrom(t, do(s, loginPath(client), map[string]string{"X-Gate-User": "alice@example.com"}))
	*now = now.Add(61 * time.Second)
	if rec, _ := exchange(s, code); rec.Code != http.StatusBadRequest {
		t.Fatalf("만료 code 가 통함")
	}
	code = codeFrom(t, do(s, loginPath(client), map[string]string{"X-Gate-User": "alice@example.com"}))
	_, tok := exchange(s, code)
	*now = now.Add(8*time.Hour + time.Second)
	if d := introspect(s, tok); d["active"] != "false" || d["loginid"] != "" {
		t.Fatalf("만료 토큰이 통함: %v", d)
	}
}

func TestIntrospectUnknownIsInactive(t *testing.T) {
	s, _ := newTest(t, true)
	for _, tok := range []string{"", "nope", strings.Repeat("a", 64)} {
		if d := introspect(s, tok); d["active"] != "false" || d["loginid"] != "" || d["_status"] != "" {
			t.Fatalf("모르는 토큰 %q: %v", tok, d)
		}
	}
}

func TestLogout(t *testing.T) {
	s, _ := newTest(t, true)
	_, tok := exchange(s, codeFrom(t, do(s, loginPath(client), map[string]string{"X-Gate-User": "alice@example.com"})))
	rec := do(s, "/Account/Logout?token="+tok+"&client="+url.QueryEscape("https://evil.example/"), nil)
	if rec.Code == http.StatusFound {
		t.Fatal("허용 밖 client 로 redirect")
	}
	if d := introspect(s, tok); d["active"] != "false" {
		t.Fatal("로그아웃 뒤에도 유효")
	}
}

func TestConfigValidation(t *testing.T) {
	bad := []Config{
		{TrustGateHeader: true, AllowedClients: []string{client}, ProxySecret: secret},                                        // 매핑 없음
		{TrustGateHeader: true, UserMap: map[string]string{"a": "b"}, ProxySecret: secret},                                    // client 없음
		{TrustGateHeader: true, UserMap: map[string]string{"a": "b"}, AllowedClients: []string{client}},                       // 비밀 없음
		{TrustGateHeader: true, UserMap: map[string]string{"a": "b"}, AllowedClients: []string{client}, ProxySecret: "short"}, // 비밀 짧음
		{UserMap: map[string]string{"a": "b"}, AllowedClients: []string{"https://x/01/?a=1"}},                                 // 쿼리
		{UserMap: map[string]string{"a": "b"}, AllowedClients: []string{"/01/"}},                                              // 상대 경로
		{UserMap: map[string]string{"a": "b"}, AllowedClients: []string{"javascript:alert(1)//x"}},                            // 이상한 scheme
	}
	for i, c := range bad {
		if _, err := NewServer(c); err == nil {
			t.Errorf("설정 %d 가 통과함", i)
		}
	}
	if _, err := NewServer(Config{}); err != nil {
		t.Errorf("꺼진 빈 설정은 떠야 함: %v", err)
	}
}

func TestCORSOnlyAllowedOrigin(t *testing.T) {
	s, _ := newTest(t, true)
	rec := do(s, "/Account/introspect?token=x", map[string]string{"Origin": "https://ext.example"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://ext.example" {
		t.Fatal("허용 origin 반향 안 함")
	}
	rec = do(s, "/Account/introspect?token=x", map[string]string{"Origin": "https://evil.example"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("다른 origin 반향")
	}
}

func TestUserMapFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "map")
	os.WriteFile(p, []byte("# 주석\n\nalice@example.com alice.k\n"), 0o600)
	cfg, err := configFromEnv(func(k string) string {
		return map[string]string{"GATE_SSO_USER_MAP_FILE": p}[k]
	})
	if err != nil || cfg.UserMap["alice@example.com"] != "alice.k" {
		t.Fatalf("%v %v", err, cfg.UserMap)
	}
	os.WriteFile(p, []byte("only-one-field\n"), 0o600)
	if _, err := configFromEnv(func(k string) string {
		return map[string]string{"GATE_SSO_USER_MAP_FILE": p}[k]
	}); err == nil {
		t.Fatal("잘못된 줄이 통과")
	}
}

// 내부 리스너(shared-net)는 introspect·healthz 만. 로그인·교환·로그아웃은 404.
func TestInternalListenerOnlyIntrospect(t *testing.T) {
	s, _ := newTest(t, true)
	in := s.InternalHandler()
	hdr := map[string]string{"X-Gate-User": "alice@example.com", ProxySecretHeader: secret}
	for _, p := range []string{loginPath(client), "/Account/exchange?code=x", "/Account/Logout?token=x", "/"} {
		if rec := serve(in, p, hdr); rec.Code != http.StatusNotFound {
			t.Errorf("내부 리스너 %s: 404 기대, %d", p, rec.Code)
		}
	}
	// 공개 쪽에서 받은 세션을 내부 introspect 로 확인할 수 있어야 한다
	_, tok := exchange(s, codeFrom(t, do(s, loginPath(client), map[string]string{"X-Gate-User": "alice@example.com"})))
	rec := serve(in, "/Account/introspect?token="+tok, nil)
	var d map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if rec.Code != http.StatusOK || d["loginid"] != "alice.k" {
		t.Fatalf("내부 introspect %d %v", rec.Code, d)
	}
	if rec := serve(in, "/healthz", nil); rec.Code != http.StatusOK {
		t.Fatalf("내부 healthz %d", rec.Code)
	}
}

// 공개 리스너라도 프록시 비밀이 없거나 틀리면(= Caddy 를 거치지 않은 shared-net 컨테이너) 로그인 403.
func TestLoginRequiresProxySecret(t *testing.T) {
	s, _ := newTest(t, true)
	for name, v := range map[string]string{"없음": "", "틀림": "wrong-wrong-wrong-wrong-wrong-wrong-wrong", "앞부분만": secret[:20]} {
		rec := serve(s.PublicHandler(), loginPath(client), map[string]string{"X-Gate-User": "alice@example.com", ProxySecretHeader: v})
		if rec.Code != http.StatusForbidden {
			t.Errorf("비밀 %s: 403 기대, %d", name, rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("비밀 %s: code 가 새어 나감 %s", name, loc)
		}
	}
}

func TestProxySecretFromEnv(t *testing.T) {
	cfg, _ := configFromEnv(func(k string) string {
		return map[string]string{"GATE_SSO_PROXY_SECRET": "  " + secret + "  "}[k]
	})
	if cfg.ProxySecret != secret {
		t.Fatalf("env 비밀 %q", cfg.ProxySecret)
	}
}

// ATalk 원격 웹 콜백: StateClients 에 있는 client 만 ?state=<값> 하나를 붙일 수 있다.
func TestStateClient(t *testing.T) {
	const cb = "https://ext.example/atalk/auth/sso/callback"
	s, err := NewServer(Config{
		TrustGateHeader: true,
		UserMap:         map[string]string{"alice@example.com": "alice.k"},
		AllowedClients:  []string{client},
		StateClients:    []string{cb},
		ProxySecret:     secret,
	})
	if err != nil {
		t.Fatal(err)
	}
	hdr := map[string]string{"X-Gate-User": "alice@example.com"}

	// state 있는 콜백 → '&auth=1&code=' 로 돌려보내고, code 는 exchange 된다
	rec := do(s, loginPath(cb+"?state=Ab_9-z"), hdr)
	if rec.Code != http.StatusFound {
		t.Fatalf("state client: %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, cb+"?state=Ab_9-z&auth=1&code=") {
		t.Fatalf("Location = %s", loc)
	}
	u, _ := url.Parse(loc)
	if r, tok := exchange(s, u.Query().Get("code")); r.Code != http.StatusOK || introspect(s, tok)["loginid"] != "alice.k" {
		t.Fatalf("exchange/introspect 실패: %d", r.Code)
	}

	// state 없는 콜백도 정확히 같으면 받는다 ('?auth=1')
	if rec := do(s, loginPath(cb), hdr); rec.Code != http.StatusFound || !strings.HasPrefix(rec.Header().Get("Location"), cb+"?auth=1&code=") {
		t.Fatalf("state 없는 콜백: %d %s", rec.Code, rec.Header().Get("Location"))
	}

	long := strings.Repeat("a", 129)
	for name, c := range map[string]string{
		"셸 client 에 state": client + "?state=abc",
		"다른 쿼리":            cb + "?next=/x",
		"state + 다른 쿼리":    cb + "?state=abc&x=1",
		"state 두 번":        cb + "?state=a&state=b",
		"빈 state":          cb + "?state=",
		"긴 state":          cb + "?state=" + long,
		"허용 밖 글자":          cb + "?state=a.b",
		"인코딩 우회":           cb + "?state=a%2Db",
		"fragment":         cb + "?state=abc#x",
		"경로 다름":            cb + "x?state=abc",
	} {
		if rec := do(s, loginPath(c), hdr); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d (400 이어야 함)", name, rec.Code)
		}
	}
	// 길이 경계 128 은 통과
	if rec := do(s, loginPath(cb+"?state="+long[:128]), hdr); rec.Code != http.StatusFound {
		t.Errorf("state 128자: %d", rec.Code)
	}
	// Logout 은 state client 도 정확히 같을 때만 돌려보낸다
	if rec := do(s, "/Account/Logout?client="+url.QueryEscape(cb), nil); rec.Code != http.StatusFound {
		t.Errorf("logout 콜백: %d", rec.Code)
	}
}

func TestStateClientValidation(t *testing.T) {
	_, err := NewServer(Config{StateClients: []string{"https://ext.example/cb?x=1"}})
	if err == nil {
		t.Fatal("쿼리 있는 StateClients 는 거절해야 함")
	}
}

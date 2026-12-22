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

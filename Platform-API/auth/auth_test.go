package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// 조회 전용 서비스 토큰(#4159): GET /Account/me 만 200, 나머지는 403. 공용 토큰은 그대로.
func TestReadonlyServiceToken(t *testing.T) {
	t.Setenv("USE_SSO", "true")
	t.Setenv("SERVICE_TOKEN", "full-secret")
	t.Setenv("READONLY_SERVICE_TOKENS", " ro-a , ,ro-b ")

	var gotUser string
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = UserID(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	do := func(method, path, token, user string) int {
		req := httptest.NewRequest(method, path, nil)
		if token != "" {
			req.Header.Set("X-Service-Token", token)
		}
		if user != "" {
			req.Header.Set("X-User-Id", user)
		}
		rec := httptest.NewRecorder()
		gotUser = ""
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// 허용: 두 토큰 모두, 조회 대상 사용자가 context 에 들어간다.
	for _, tok := range []string{"ro-a", "ro-b"} {
		if got := do(http.MethodGet, "/api/v1/Account/me?app=ragaas", tok, "hong"); got != 200 || gotUser != "hong" {
			t.Errorf("%s GET me = %d user=%q, want 200 hong", tok, got, gotUser)
		}
	}
	// 거절: 쓰기, 다른 GET, 비슷한 경로.
	denied := []struct{ method, path string }{
		{http.MethodPut, "/api/v1/Account/me"},
		{http.MethodPost, "/api/v1/Account/me"},
		{http.MethodDelete, "/api/v1/Account/users/x"},
		{http.MethodPut, "/api/v1/Account/authGroups/g1"},
		{http.MethodGet, "/api/v1/Account/users"},
		{http.MethodGet, "/api/v1/Account/me/gitCredentials"},
		{http.MethodGet, "/api/v1/Account/users/x/authority"},
		{http.MethodGet, "/api/v1/Notice"},
		{http.MethodGet, "/api/v1/LLM/chat"},
	}
	for _, d := range denied {
		if got := do(d.method, d.path, "ro-a", "hong"); got != http.StatusForbidden {
			t.Errorf("ro %s %s = %d, want 403", d.method, d.path, got)
		}
	}
	// 틀린 토큰은 401, 공용 토큰은 그대로(다른 경로도 통과 — 권한 검사는 핸들러 몫).
	if got := do(http.MethodGet, "/api/v1/Account/me", "wrong", "hong"); got != http.StatusUnauthorized {
		t.Errorf("wrong token = %d, want 401", got)
	}
	if got := do(http.MethodGet, "/api/v1/Account/users", "full-secret", "hong"); got != 200 {
		t.Errorf("full token GET users = %d, want 200", got)
	}
	// 조회 전용 토큰은 WebSocket 인증(AuthenticateToken)에도 통하지 않는다.
	if _, err := AuthenticateToken("ro-a", "hong"); err == nil {
		t.Errorf("ro token accepted by AuthenticateToken")
	}
}

// 미설정이면 조회 전용 경로는 꺼져 있다(공용 토큰 판정으로 넘어가 401).
func TestReadonlyServiceTokenUnset(t *testing.T) {
	t.Setenv("USE_SSO", "true")
	t.Setenv("SERVICE_TOKEN", "full-secret")
	t.Setenv("READONLY_SERVICE_TOKENS", "")
	if validReadonlyToken("") || validReadonlyToken("anything") {
		t.Fatal("unset READONLY_SERVICE_TOKENS must reject")
	}
}

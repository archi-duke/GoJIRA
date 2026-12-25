// Account 관리 API 서버 권한 검사 테스트 (Mongo 미접속 — platformAuthority 를 바꿔 끼움).
//
//	실행: MONGO_URI=x PLATFORM_GITHUB_TOKEN=x PLATFORM_GITHUB_ORG=x \
//	      GITHUB_URL=http://x/ GOJIRA_API_URL=x go test ./handlers
package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	authmw "platform-api/auth"
)

// 테스트용 사용자별 플랫폼 authority.
var guardUsers = map[string]map[string]int{
	"admin":   {"USR": 15},
	"viewer":  {"USR": 4},
	"nothing": {},
}

func stubPlatformAuthority(t *testing.T) {
	t.Helper()
	orig := platformAuthority
	platformAuthority = func(_ context.Context, knoxID string) (map[string]int, error) {
		a, ok := guardUsers[knoxID]
		if !ok {
			return nil, errors.New("user not found")
		}
		return a, nil
	}
	t.Cleanup(func() { platformAuthority = orig })
}

// 실제 main.go 와 같은 구성: auth 미들웨어(dev 모드: X-User-Id 신원) → Account 라우트 + guard.
func guardRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(authmw.Middleware)
	r.Route("/Account", func(r chi.Router) {
		r.Use(RequireAccountAdmin)
		ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
		r.Get("/me", ok)
		r.Get("/users", ok)
		r.Post("/users", ok)
		r.Put("/users/{id}", ok)
		r.Delete("/users/{id}", ok)
		r.Post("/authGroups", ok)
		r.Put("/authGroups/{id}", ok)
		r.Delete("/authGroups/{id}", ok)
		r.Post("/orgUnits", ok)
	})
	return r
}

func doGuard(t *testing.T, h http.Handler, method, path string, headers map[string]string) int {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestAccountGuardDevMode(t *testing.T) {
	t.Setenv("USE_SSO", "false")
	t.Setenv("DEV_USER", "nothing")
	stubPlatformAuthority(t)
	h := guardRouter()

	writes := []struct{ method, path string }{
		{http.MethodPost, "/Account/users"},
		{http.MethodPut, "/Account/users/u1"},
		{http.MethodDelete, "/Account/users/u1"},
		{http.MethodPost, "/Account/authGroups"},
		{http.MethodPut, "/Account/authGroups/g1"},
		{http.MethodDelete, "/Account/authGroups/g1"},
		{http.MethodPost, "/Account/orgUnits"},
	}
	cases := []struct {
		user string
		want int
	}{
		{"admin", http.StatusOK},
		{"viewer", http.StatusForbidden},  // USR=4 (조회만)
		{"nothing", http.StatusForbidden}, // 그룹 없음
		{"ghost", http.StatusForbidden},   // 미등록 사용자
	}
	for _, c := range cases {
		for _, w := range writes {
			got := doGuard(t, h, w.method, w.path, map[string]string{"X-User-Id": c.user})
			if got != c.want {
				t.Errorf("%s %s as %s = %d, want %d", w.method, w.path, c.user, got, c.want)
			}
		}
	}

	// 조회와 Account/me 는 권한과 무관하게 통과.
	for _, p := range []string{"/Account/me", "/Account/users"} {
		if got := doGuard(t, h, http.MethodGet, p, map[string]string{"X-User-Id": "nothing"}); got != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", p, got)
		}
	}
}

func TestAccountGuardServiceToken(t *testing.T) {
	t.Setenv("USE_SSO", "true")
	t.Setenv("SERVICE_TOKEN", "svc-secret")
	stubPlatformAuthority(t)
	h := guardRouter()

	svc := func(user string) map[string]string {
		m := map[string]string{"X-Service-Token": "svc-secret"}
		if user != "" {
			m["X-User-Id"] = user
		}
		return m
	}

	// 토큰 + 관리자 → 통과, 토큰 + 일반 → 403, 토큰만(신원 없음) → 403.
	if got := doGuard(t, h, http.MethodPut, "/Account/authGroups/g1", svc("admin")); got != http.StatusOK {
		t.Errorf("service token + admin = %d, want 200", got)
	}
	if got := doGuard(t, h, http.MethodPut, "/Account/authGroups/g1", svc("viewer")); got != http.StatusForbidden {
		t.Errorf("service token + viewer = %d, want 403", got)
	}
	if got := doGuard(t, h, http.MethodPut, "/Account/authGroups/g1", svc("")); got != http.StatusForbidden {
		t.Errorf("service token only = %d, want 403", got)
	}
	// 서비스 토큰 조회(Account/me)는 그대로.
	if got := doGuard(t, h, http.MethodGet, "/Account/me", svc("viewer")); got != http.StatusOK {
		t.Errorf("service token GET me = %d, want 200", got)
	}
	// 틀린 토큰은 auth 미들웨어가 401.
	bad := map[string]string{"X-Service-Token": "wrong", "X-User-Id": "admin"}
	if got := doGuard(t, h, http.MethodPut, "/Account/authGroups/g1", bad); got != http.StatusUnauthorized {
		t.Errorf("wrong token = %d, want 401", got)
	}
}

package handlers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	authmw "platform-api/auth"
	"platform-api/db"
)

// Account 관리 API 서버 권한 검사 (2026-12-26 사용자 결정, ATalk #4118).
//
// 이전에는 계정 관리 메뉴를 셸 화면에서만 숨겼다(USR>=15). 서버는 검사하지 않아서
// 세션만 있으면 누구나 API 로 권한 그룹·사용자 권한을 바꿀 수 있었다.
//
// 규칙: Account 데이터를 **바꾸는** 호출(POST/PUT/DELETE)은 호출한 사람의
// **플랫폼 스코프** authority 가 USR>=15 일 때만 허용한다. 조회(GET)와 Account/me 는
// 그대로 둔다. 예외: 조직 만들기(POST /Account/orgUnits)는 등록·활성 사용자면 된다(#4141,
// RequireRegisteredUser). 고치기·지우기는 관리자만.
//
// 서비스 토큰 + X-User-Id 로 온 호출도 auth 미들웨어가 넣은 그 사용자로 똑같이 검사한다.
// 사용자 없이 서비스 토큰만 온 호출은 신원이 비어 있으므로 거부한다(토큰만으로 통과 금지).
// dev 모드(USE_SSO!=true)도 같은 규칙이다 — 신원 출처만 다를 뿐 판정은 같다.

const (
	accountAdminCode  = "USR"
	accountAdminLevel = 15
)

// platformAuthority — knoxId 의 플랫폼 스코프 authority. 테스트에서 바꿔 끼운다.
var platformAuthority = func(ctx context.Context, knoxID string) (map[string]int, error) {
	user, err := db.FindUserByKnoxID(ctx, knoxID)
	if err != nil {
		return nil, err
	}
	return db.CalcUserAuthority(ctx, userObjectID(user), "platform")
}

// userObjectID — user 문서의 _id 를 문자열로 (ObjectID/문자열 혼재 대응).
func userObjectID(user bson.M) string {
	switch id := user["_id"].(type) {
	case bson.ObjectID:
		return id.Hex()
	case string:
		return id
	default:
		return fmt.Sprintf("%v", id)
	}
}

// RequireRegisteredUser — 등록·활성 사용자면 통과(관리 권한은 보지 않는다).
// 조직 만들기(POST /Account/orgUnits) 전용 예외 — GoJIRA 과제 만들기 창이 쓴다(#4141).
func RequireRegisteredUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		knoxID := authmw.UserID(r.Context())
		if knoxID == "" {
			respondError(w, http.StatusForbidden, "등록된 사용자만 할 수 있습니다 (사용자 신원 없음)")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		// FindUserByKnoxID 는 isActive=true 만 찾는다 — 조회되면 등록·활성.
		if _, err := platformAuthority(ctx, knoxID); err != nil {
			log.Printf("[account-guard] %s %s: %s 미등록/비활성: %v", r.Method, r.URL.Path, knoxID, err)
			respondError(w, http.StatusForbidden, "등록된 사용자만 할 수 있습니다")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAccountAdmin — 바꾸는 호출(GET/HEAD/OPTIONS 외)에 플랫폼 스코프 USR>=15 를 요구한다.
func RequireAccountAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		knoxID := authmw.UserID(r.Context())
		if knoxID == "" {
			respondError(w, http.StatusForbidden, "계정 관리 권한이 없습니다 (사용자 신원 없음)")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		auth, err := platformAuthority(ctx, knoxID)
		if err != nil {
			// 등록되지 않았거나 비활성 사용자 — 관리 권한 없음으로 본다.
			log.Printf("[account-guard] %s %s: %s 권한 조회 실패: %v", r.Method, r.URL.Path, knoxID, err)
			respondError(w, http.StatusForbidden, "계정 관리 권한이 없습니다")
			return
		}
		if auth[accountAdminCode] < accountAdminLevel {
			log.Printf("[account-guard] %s %s: %s 거부 (USR=%d)", r.Method, r.URL.Path, knoxID, auth[accountAdminCode])
			respondError(w, http.StatusForbidden, "계정 관리 권한이 없습니다 (플랫폼 USR 15 필요)")
			return
		}
		next.ServeHTTP(w, r)
	})
}

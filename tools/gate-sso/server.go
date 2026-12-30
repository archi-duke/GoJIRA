// gate-sso — 외부 배포 전용 부품. 앞단 인증 gate(atalk auth-gate, Caddy forward_auth)가 확인한
// 신원 헤더를 셸 SSO 계약 2.0.0(ADFSLogin → exchange → introspect)으로 바꿔 준다.
//
// 셸과 백엔드(Platform-API, GoJIRA-API, agentd, evald …)는 코드 변경 없이 USE_SSO=true 그대로
// 이 서버를 SSO 로 쓴다. gate 헤더를 믿는 곳은 이 서버 한 곳뿐이다.
//
// 안전 규칙
//   - 헤더 신뢰 스위치(TrustGateHeader)는 기본 false. false 면 ADFSLogin 이 항상 403.
//   - 사내 배포에는 이 서버가 없다. 이 헤더를 지워 줄 프록시가 앞에 있을 때만 켠다.
//   - mock SSO 와 달리 ?user= 오버라이드, 관대 모드, 기본 사용자 폴백이 없다.
//   - 매핑표(gate 신원 → loginid)에 없는 신원은 403. client 는 허용 목록과 정확히 같아야 한다.
//   - 리스너가 둘이다. 공개(Caddy 전용)에는 ADFSLogin·exchange·introspect·Logout,
//     내부(shared-net 의 백엔드용)에는 introspect·healthz 만 있다.
//   - 도커 안에서는 포트를 나눠도 같은 망의 컨테이너가 공개 포트에 직접 닿을 수 있다.
//     그래서 ADFSLogin 은 Caddy 만 아는 프록시 비밀(X-Gate-Proxy-Secret)이 맞을 때만 받는다.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Config struct {
	TrustGateHeader bool              // 기본 false
	GateHeader      string            // 기본 X-Gate-User
	UserMap         map[string]string // gate 신원(소문자) → loginid
	AllowedClients  []string          // ADFSLogin/Logout client 허용 목록(정확히 일치)
	// StateClients 는 ADFSLogin 에서 ?state=<값> 하나를 붙여도 되는 client (ATalk 원격 웹 콜백 등).
	// 쿼리는 state 하나뿐이고 값이 [A-Za-z0-9_-]{1,128} 일 때만 받는다. 허용 목록에도 자동으로 들어간다.
	StateClients []string
	CodeTTL      time.Duration // 기본 60s
	SessionTTL   time.Duration // 기본 8h (셸 SSO_SESSION 쿠키와 같음)
	// ProxySecret 은 앞단 프록시(Caddy)만 아는 값. ADFSLogin 요청의 X-Gate-Proxy-Secret 과 같아야 한다.
	// 헤더 신뢰가 켜져 있으면 32자 이상 필수.
	ProxySecret string
}

// ProxySecretHeader 는 Caddy 가 gate-sso 로 넘길 때만 붙이는 헤더 (바깥 요청의 같은 헤더는 Caddy 가 먼저 지운다).
const ProxySecretHeader = "X-Gate-Proxy-Secret"
const minProxySecretLen = 32

type entry struct {
	user string
	exp  time.Time
}

type Server struct {
	cfg      Config
	now      func() time.Time
	mu       sync.Mutex
	codes    map[string]entry
	sessions map[string]entry
	clients  map[string]bool
	stateOK  map[string]bool // ?state= 를 받아 주는 client
	origins  map[string]bool
}

var stateRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (c *Config) applyDefaults() {
	if c.GateHeader == "" {
		c.GateHeader = "X-Gate-User"
	}
	if c.CodeTTL <= 0 {
		c.CodeTTL = 60 * time.Second
	}
	if c.SessionTTL <= 0 {
		c.SessionTTL = 8 * time.Hour
	}
}

// Validate 는 켜진 상태에서 위험한 설정을 막는다. 스위치가 꺼져 있으면 무엇도 발급하지 않으므로 통과.
func (c Config) Validate() error {
	for _, cl := range append(append([]string{}, c.AllowedClients...), c.StateClients...) {
		u, err := url.Parse(cl)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return errors.New("허용 client 는 http(s) 절대 URL 이어야 함: " + cl)
		}
		if u.RawQuery != "" || u.Fragment != "" {
			return errors.New("허용 client 에 쿼리·fragment 를 넣지 말 것(콜백에 ?auth=1&code= 를 붙임): " + cl)
		}
	}
	if !c.TrustGateHeader {
		return nil
	}
	if len(c.UserMap) == 0 {
		return errors.New("헤더 신뢰가 켜져 있으면 매핑표가 있어야 함")
	}
	if len(c.AllowedClients) == 0 {
		return errors.New("헤더 신뢰가 켜져 있으면 허용 client 가 있어야 함")
	}
	if len(c.ProxySecret) < minProxySecretLen {
		return errors.New("헤더 신뢰가 켜져 있으면 프록시 비밀(32자 이상)이 있어야 함")
	}
	return nil
}

func NewServer(cfg Config) (*Server, error) {
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	um := make(map[string]string, len(cfg.UserMap))
	for k, v := range cfg.UserMap {
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if k != "" && v != "" {
			um[k] = v
		}
	}
	cfg.UserMap = um
	s := &Server{cfg: cfg, now: time.Now, codes: map[string]entry{}, sessions: map[string]entry{},
		clients: map[string]bool{}, stateOK: map[string]bool{}, origins: map[string]bool{}}
	for _, cl := range append(append([]string{}, cfg.AllowedClients...), cfg.StateClients...) {
		s.clients[cl] = true
		u, _ := url.Parse(cl)
		s.origins[u.Scheme+"://"+u.Host] = true
	}
	for _, cl := range cfg.StateClients {
		s.stateOK[cl] = true
	}
	return s, nil
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func healthz(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

// PublicHandler 는 공개 리스너용 (Caddy 전용, 호스트 127.0.0.1 에만 publish).
func (s *Server) PublicHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/Account/ADFSLogin", s.login)
	mux.HandleFunc("/Account/exchange", s.exchange)
	mux.HandleFunc("/Account/introspect", s.introspect)
	mux.HandleFunc("/Account/Logout", s.logout)
	mux.HandleFunc("/healthz", healthz)
	return s.cors(mux)
}

// InternalHandler 는 내부 리스너용 (shared-net 의 백엔드 introspect). 로그인·교환은 없다(404).
func (s *Server) InternalHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/Account/introspect", s.introspect)
	mux.HandleFunc("/healthz", healthz)
	return s.cors(mux)
}

// cors: 셸은 exchange·introspect 를 브라우저에서 부른다. 보통 같은 origin(외부 프록시 경유)이지만,
// 다른 origin 이면 허용 client 의 origin 만 반향한다.
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && s.origins[o] {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-User-Id")
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.TrustGateHeader {
		http.Error(w, "gate 신원 헤더 신뢰가 꺼져 있음", http.StatusForbidden)
		return
	}
	if got := r.Header.Get(ProxySecretHeader); subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.ProxySecret)) != 1 {
		log.Printf("ADFSLogin 거절: 프록시 비밀 불일치 (앞단 프록시를 거치지 않은 요청)")
		http.Error(w, "허용되지 않은 경로", http.StatusForbidden)
		return
	}
	client := r.URL.Query().Get("client")
	sep, ok := s.loginClient(client)
	if !ok {
		http.Error(w, "허용되지 않은 client", http.StatusBadRequest)
		return
	}
	// ?user= 등 다른 파라미터는 무시한다 (mock SSO 와 다른 점).
	gate := strings.ToLower(strings.TrimSpace(r.Header.Get(s.cfg.GateHeader)))
	user := s.cfg.UserMap[gate]
	if gate == "" || user == "" {
		log.Printf("ADFSLogin 거절: gate 신원 없음 또는 매핑 밖")
		http.Error(w, "이 사용자는 허용되지 않음", http.StatusForbidden)
		return
	}
	code := randomToken()
	s.mu.Lock()
	s.gcLocked()
	s.codes[code] = entry{user: user, exp: s.now().Add(s.cfg.CodeTTL)}
	s.mu.Unlock()
	log.Printf("ADFSLogin: user=%s code=%s…", user, code[:8])
	http.Redirect(w, r, client+sep+"auth=1&code="+url.QueryEscape(code), http.StatusFound)
}

// loginClient 는 ADFSLogin 의 client 를 판정하고, 콜백에 붙일 구분자('?' 또는 '&')를 돌려준다.
//   - 허용 목록과 정확히 같으면 '?'
//   - StateClients 에 있는 client + "?state=<값>" 이면 '&' (쿼리는 state 하나, 값 형식 검사, fragment 금지)
func (s *Server) loginClient(client string) (string, bool) {
	if s.clients[client] {
		return "?", true
	}
	base, rawq, found := strings.Cut(client, "?")
	if !found || !s.stateOK[base] || strings.Contains(client, "#") {
		return "", false
	}
	q, err := url.ParseQuery(rawq)
	if err != nil || len(q) != 1 || len(q["state"]) != 1 || !stateRe.MatchString(q.Get("state")) {
		return "", false
	}
	if rawq != "state="+q.Get("state") { // 인코딩 장난(%xx·+) 없이 그대로인 것만
		return "", false
	}
	return "&", true
}

func (s *Server) exchange(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	s.mu.Lock()
	e, ok := s.codes[code]
	delete(s.codes, code) // 한 번만
	if ok && s.now().Before(e.exp) {
		tok := randomToken()
		s.sessions[tok] = entry{user: e.user, exp: s.now().Add(s.cfg.SessionTTL)}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"sessionToken": tok})
		return
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_or_expired_code"})
}

// introspect 는 계약대로 늘 200 이고, 무효면 loginid="" active="false".
func (s *Server) introspect(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("token")
	s.mu.Lock()
	e, ok := s.sessions[tok]
	if ok && !s.now().Before(e.exp) {
		delete(s.sessions, tok)
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]string{"loginid": "", "active": "false"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"loginid": e.user, "active": "true"})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if tok := q.Get("token"); tok != "" {
		s.mu.Lock()
		delete(s.sessions, tok)
		s.mu.Unlock()
	}
	if client := q.Get("client"); s.clients[client] {
		http.Redirect(w, r, client, http.StatusFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "logged_out"})
}

func (s *Server) gcLocked() {
	now := s.now()
	for k, e := range s.codes {
		if !now.Before(e.exp) {
			delete(s.codes, k)
		}
	}
	for k, e := range s.sessions {
		if !now.Before(e.exp) {
			delete(s.sessions, k)
		}
	}
}

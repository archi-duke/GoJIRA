package main

import (
	"bufio"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// 설정은 모두 env 로 받는다 (외부 전용 파일 deploy/external/ 에서 넣음).
//
//	GATE_SSO_LISTEN                 공개 리스너(Caddy 전용) 기본 :8080
//	GATE_SSO_INTERNAL_LISTEN        내부 리스너(백엔드 introspect) 기본 :8081
//	GATE_SSO_PROXY_SECRET           Caddy 만 아는 비밀(32자 이상). ADFSLogin 의 X-Gate-Proxy-Secret 과 비교
//	GATE_SSO_TRUST_GATE_HEADER      "true" 일 때만 켜짐. 기본 꺼짐 → ADFSLogin 403
//	GATE_SSO_GATE_HEADER            기본 X-Gate-User
//	GATE_SSO_USER_MAP_FILE          매핑표 파일. 한 줄에 "gate신원 loginid" (# 주석, 빈 줄 허용)
//	GATE_SSO_ALLOWED_CLIENTS        쉼표로 구분한 client URL (예: https://<외부>/01/)
//	GATE_SSO_STATE_CLIENTS          ?state=<값> 을 붙여도 되는 client URL (쉼표 구분, 기본 없음. 예: ATalk 원격 웹 콜백)
//	GATE_SSO_SESSION_TTL            기본 8h
//	GATE_SSO_CODE_TTL               기본 60s
func main() {
	cfg, err := configFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("gate-sso 설정 오류: %v", err)
	}
	s, err := NewServer(cfg)
	if err != nil {
		log.Fatalf("gate-sso 설정 오류: %v", err)
	}
	addr := envOr(os.Getenv, "GATE_SSO_LISTEN", ":8080")
	internal := envOr(os.Getenv, "GATE_SSO_INTERNAL_LISTEN", ":8081")
	if addr == internal {
		log.Fatalf("gate-sso 설정 오류: 공개·내부 리스너가 같음 (%s)", addr)
	}
	if cfg.TrustGateHeader {
		log.Printf("gate-sso: %s 신뢰 켜짐 (매핑 %d명, client %d개) — 앞단 프록시가 이 헤더를 지우고 다시 채워야 함",
			s.cfg.GateHeader, len(s.cfg.UserMap), len(s.cfg.AllowedClients))
	} else {
		log.Printf("gate-sso: 헤더 신뢰 꺼짐 — 로그인은 모두 403")
	}
	log.Printf("gate-sso 공개 %s (로그인·교환·introspect), 내부 %s (introspect 만)", addr, internal)
	errc := make(chan error, 2)
	for _, l := range []struct {
		addr string
		h    http.Handler
	}{{addr, s.PublicHandler()}, {internal, s.InternalHandler()}} {
		srv := &http.Server{Addr: l.addr, Handler: l.h, ReadHeaderTimeout: 5 * time.Second}
		go func() { errc <- srv.ListenAndServe() }()
	}
	log.Fatal(<-errc)
}

func envOr(get func(string) string, k, def string) string {
	if v := strings.TrimSpace(get(k)); v != "" {
		return v
	}
	return def
}

func configFromEnv(get func(string) string) (Config, error) {
	cfg := Config{
		TrustGateHeader: strings.EqualFold(strings.TrimSpace(get("GATE_SSO_TRUST_GATE_HEADER")), "true"),
		GateHeader:      envOr(get, "GATE_SSO_GATE_HEADER", "X-Gate-User"),
		ProxySecret:     strings.TrimSpace(get("GATE_SSO_PROXY_SECRET")),
		UserMap:         map[string]string{},
	}
	for _, c := range strings.Split(get("GATE_SSO_ALLOWED_CLIENTS"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			cfg.AllowedClients = append(cfg.AllowedClients, c)
		}
	}
	for _, c := range strings.Split(get("GATE_SSO_STATE_CLIENTS"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			cfg.StateClients = append(cfg.StateClients, c)
		}
	}
	for _, k := range []struct {
		env string
		dst *time.Duration
	}{{"GATE_SSO_SESSION_TTL", &cfg.SessionTTL}, {"GATE_SSO_CODE_TTL", &cfg.CodeTTL}} {
		if v := strings.TrimSpace(get(k.env)); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil {
				return cfg, fmt.Errorf("%s: %v", k.env, err)
			}
			*k.dst = d
		}
	}
	if p := strings.TrimSpace(get("GATE_SSO_USER_MAP_FILE")); p != "" {
		f, err := os.Open(p)
		if err != nil {
			return cfg, fmt.Errorf("매핑표 열기: %v", err)
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			f := strings.Fields(line)
			if len(f) != 2 {
				return cfg, fmt.Errorf("매핑표 %d행: \"gate신원 loginid\" 두 칸이어야 함", n)
			}
			cfg.UserMap[f[0]] = f[1]
		}
		if err := sc.Err(); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

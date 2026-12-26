package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/cache"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

const (
	sessionCookie = "__Host-zek_session"
	csrfHeader    = "X-CSRF-Token" // #nosec G101 -- nombre de cabecera
	sessionPrefix = "zek_sess_"
	tokenPrefix   = "zek_st_"
)

type ctxKey int

const (
	keyIP ctxKey = iota
	keyPrincipal
	keyOrg
	keyToken
)

// principal es la persona autenticada en esta petición.
type principal struct {
	user    db.User
	session *cache.Session
	token   string // para poder rotarla
}

type orgCtx struct {
	p    *principal
	org  db.Organization
	role string
}

func ipFrom(r *http.Request) string { ip, _ := r.Context().Value(keyIP).(string); return ip }

func principalFrom(r *http.Request) *principal {
	p, _ := r.Context().Value(keyPrincipal).(*principal)
	return p
}

func orgFrom(r *http.Request) *orgCtx { o, _ := r.Context().Value(keyOrg).(*orgCtx); return o }

func tokenFrom(r *http.Request) *db.ServiceToken {
	t, _ := r.Context().Value(keyToken).(*db.ServiceToken)
	return t
}

func with(r *http.Request, k ctxKey, v any) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), k, v))
}

func userAgent(r *http.Request) string {
	ua := strings.ToValidUTF8(strings.ReplaceAll(r.UserAgent(), "\x00", ""), "")
	if len(ua) > 256 {
		ua = strings.ToValidUTF8(ua[:256], "")
	}
	return ua
}

func (s *Server) actor(r *http.Request) domain.Actor {
	a := domain.Actor{IP: ipFrom(r), UserAgent: userAgent(r)}
	if t := tokenFrom(r); t != nil {
		a.Type, a.ID, a.Name, a.Source = "token", t.ID, t.Name, "token"
	} else if p := principalFrom(r); p != nil {
		a.Type, a.ID, a.Name, a.Source = "user", p.user.ID, p.user.Username, p.session.Source
	}
	return a
}

// userActor describe a una persona que todavía no tiene sesión.
func userActor(r *http.Request, u *db.User) domain.Actor {
	return domain.Actor{Type: "user", ID: u.ID, Name: u.Username, Source: source(r), IP: ipFrom(r), UserAgent: userAgent(r)}
}

func source(r *http.Request) string {
	if r.Header.Get("X-Zek-Client") == "cli" {
		return "cli"
	}
	return "web"
}

// clientInfo resuelve la IP real. Solo cree X-Forwarded-For si la conexión
// llega de un proxy de confianza, y toma la primera dirección que no lo sea.
func (s *Server) clientInfo(next http.Handler) http.Handler {
	trusted := func(a netip.Addr) bool {
		for _, p := range s.cfg.TrustedProxies {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip, _ := netip.ParseAddr(host)
		ip = ip.Unmap()
		if trusted(ip) {
			hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
			for i := len(hops) - 1; i >= 0; i-- {
				a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
				if err != nil {
					break
				}
				ip = a.Unmap()
				if !trusted(ip) {
					break
				}
			}
		}
		next.ServeHTTP(w, with(r, keyIP, ip.WithZone("").String()))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				s.log.ErrorContext(r.Context(), "panic", "route", route(r), "stack", string(debug.Stack()))
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal", "message": "Error interno del servidor."})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// route devuelve el patrón de la ruta, nunca la URL real: /invite/:token
// lleva una credencial dentro.
func route(r *http.Request) string {
	if c := chi.RouteContext(r.Context()); c != nil {
		return c.RoutePattern()
	}
	return ""
}

// accessLog registra solo metadatos: ni cabeceras, ni cuerpos, ni URL.
func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		if p := route(r); p != "/healthz" {
			s.log.InfoContext(r.Context(), "petición", "method", r.Method, "route", p, "status", ww.Status(),
				"bytes", ww.BytesWritten(), "ms", time.Since(start).Milliseconds(), "ip", ipFrom(r))
		}
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), publickey-credentials-get=(self), publickey-credentials-create=(self)")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Embedder-Policy", "require-corp")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		// En localhost obligaría a usar HTTPS en los demás proyectos del equipo.
		if s.cfg.PublicURL.Scheme == "https" && s.cfg.PublicURL.Hostname() != "localhost" {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
		}
		next.ServeHTTP(w, r)
	})
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func mutating(r *http.Request) bool {
	return r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
}

var errCSRF = &domain.Error{Status: http.StatusForbidden, Code: "csrf", Message: "La petición no viene de Zek. Recarga la página."}

// sameOrigin rechaza cualquier petición que un navegador envíe desde otro sitio.
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	origin := s.cfg.PublicURL.Scheme + "://" + s.cfg.PublicURL.Host
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
			s.fail(w, r, errCSRF)
			return
		} else if o := r.Header.Get("Origin"); site == "" && o != "" && o != origin {
			s.fail(w, r, errCSRF)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearer(r *http.Request, prefix string) (string, bool) {
	v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "+prefix)
	return v, ok && v != ""
}

func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, viaBearer := bearer(r, sessionPrefix)
		if !viaBearer {
			c, err := r.Cookie(sessionCookie)
			if err != nil {
				s.fail(w, r, domain.ErrUnauthorized)
				return
			}
			token = c.Value
		}
		sess, err := s.cache.Session(r.Context(), token)
		if errors.Is(err, cache.ErrNotFound) || (err == nil && viaBearer != (sess.Source == "cli")) {
			err = domain.ErrUnauthorized
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !viaBearer && mutating(r) && !auth.Equal(r.Header.Get(csrfHeader), sess.CSRF) {
			s.fail(w, r, errCSRF)
			return
		}
		if err := s.limit(r, "user:"+sess.UserID.String(), 600, time.Minute); err != nil {
			s.fail(w, r, err)
			return
		}
		p := &principal{session: sess, token: token}
		err = s.store.Tx(r.Context(), database.Scope{UserID: sess.UserID}, func(q *db.Queries) (err error) {
			p.user, err = q.GetUser(r.Context(), sess.UserID)
			return err
		})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		next.ServeHTTP(w, with(r, keyPrincipal, p))
	})
}

func (s *Server) requireOrg(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := principalFrom(r)
		o := &orgCtx{p: p}
		id, err := pathID(r, "orgID")
		if err == nil {
			err = s.store.Tx(r.Context(), database.Scope{OrgID: id, UserID: p.user.ID}, func(q *db.Queries) error {
				m, err := q.GetOrgMember(r.Context(), db.GetOrgMemberParams{OrgID: id, UserID: p.user.ID})
				if err != nil {
					return err
				}
				o.role = m.Role
				o.org, err = q.GetOrg(r.Context(), id)
				return err
			})
		}
		if err == nil {
			err = policyError(&o.org, p.session, ipFrom(r))
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		next.ServeHTTP(w, with(r, keyOrg, o))
	})
}

// policyError aplica las políticas de seguridad de la organización.
func policyError(o *db.Organization, sess *cache.Session, ip string) error {
	switch {
	case !ipAllowed(ip, o.IpAllowlist):
		return &domain.Error{Status: http.StatusForbidden, Code: "ip_blocked", Message: "Tu dirección IP no está autorizada en esta organización."}
	case o.RequireMfa && !sess.MFA:
		return &domain.Error{Status: http.StatusForbidden, Code: "mfa_required", Message: "Esta organización exige verificación en dos pasos. Actívala en tu cuenta y vuelve a iniciar sesión."}
	case time.Since(sess.CreatedAt) > time.Duration(o.SessionMaxMinutes)*time.Minute:
		return &domain.Error{Status: http.StatusUnauthorized, Code: "session_expired", Message: "La sesión superó el máximo de la organización. Vuelve a iniciar sesión."}
	}
	return nil
}

func (s *Server) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, _ := bearer(r, tokenPrefix)
		parts := strings.Split(v, ".")
		if len(parts) != 2 || len(parts[0]) > 64 || len(parts[1]) > 128 {
			// Tres partes significaría que el cliente envió la wrap_key.
			s.fail(w, r, domain.ErrUnauthorized)
			return
		}
		if err := s.limit(r, "token-ip:"+ipFrom(r), 300, time.Minute); err != nil {
			s.fail(w, r, err)
			return
		}
		var t db.ServiceToken
		err := s.store.Tx(r.Context(), database.Scope{Lookup: parts[0]}, func(q *db.Queries) error {
			var err error
			t, err = q.FindToken(r.Context(), parts[0])
			if database.IsNotFound(err) || (err == nil && !auth.MatchToken(parts[1], t.AuthHash)) {
				return domain.ErrUnauthorized
			} else if err != nil {
				return err
			}
			if err := database.SetScope(r.Context(), q, database.Scope{OrgID: t.OrgID}); err != nil {
				return err
			}
			o, err := q.GetOrg(r.Context(), t.OrgID)
			if err != nil {
				return err
			}
			if !ipAllowed(ipFrom(r), t.IpAllowlist) || !ipAllowed(ipFrom(r), o.IpAllowlist) {
				return &domain.Error{Status: http.StatusForbidden, Code: "ip_blocked", Message: "Esta dirección IP no está autorizada para el token."}
			}
			// Después de autenticar: conocer el public_id no basta para agotar su cupo.
			if err := s.limit(r, "token:"+t.PublicID, 120, time.Minute); err != nil {
				return err
			}
			return q.TouchToken(r.Context(), db.TouchTokenParams{ID: t.ID, OrgID: t.OrgID})
		})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		next.ServeHTTP(w, with(r, keyToken, &t))
	})
}

func tooMany(wait time.Duration) error {
	return &domain.Error{Status: http.StatusTooManyRequests, Code: "rate_limited",
		Message: "Demasiados intentos. Espera " + wait.Round(time.Second).String() + " y vuelve a probar."}
}

func (s *Server) limit(r *http.Request, name string, n int, window time.Duration) error {
	wait, err := s.cache.Allow(r.Context(), name, n, window)
	if err != nil {
		return err
	}
	if wait > 0 {
		return tooMany(max(wait, time.Second))
	}
	return nil
}

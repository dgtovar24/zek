package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/cache"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._@+-]{2,127}$`)

var errCredentials = &domain.Error{Status: http.StatusUnauthorized, Code: "bad_credentials", Message: "El usuario o la contraseña no son correctos."}

func normalizeUsername(u string) (string, error) {
	u = strings.ToLower(strings.TrimSpace(u))
	if !usernameRe.MatchString(u) {
		return "", domain.Invalid("El usuario debe tener entre 3 y 128 caracteres: letras, números y . _ @ + -")
	}
	return u, nil
}

type kdfParams struct {
	MemoryKiB   int32 `json:"memory_kib"`
	Iterations  int32 `json:"iterations"`
	Parallelism int32 `json:"parallelism"`
}

var defaultKDF = kdfParams{65536, 3, 1}

func (k kdfParams) valid() bool {
	return k.MemoryKiB >= 65536 && k.MemoryKiB <= 1<<20 && k.Iterations >= 3 && k.Iterations <= 20 && k.Parallelism >= 1 && k.Parallelism <= 8
}

func kdfOf(u *db.User) kdfParams {
	return kdfParams{u.KdfMemoryKib, u.KdfIterations, u.KdfParallelism}
}

// credentials es lo que cambia al fijar una contraseña maestra nueva.
type credentials struct {
	ClientSalt  []byte    `json:"client_salt"`
	KDF         kdfParams `json:"kdf"`
	AuthSecret  []byte    `json:"auth_secret"`
	WrappedKeys []byte    `json:"wrapped_keys"`
}

// Las claves privadas (64 bytes) cifradas: nonce 12 + 64 + tag 16.
const wrappedKeysLen = 92

func (c *credentials) validate() error {
	if len(c.ClientSalt) != 32 || !c.KDF.valid() || len(c.AuthSecret) != 32 || len(c.WrappedKeys) != wrappedKeysLen {
		return domain.Invalid("Los parámetros criptográficos no son válidos.")
	}
	return nil
}

type registration struct {
	credentials
	Username          string `json:"username"`
	DisplayName       string `json:"display_name"`
	EncPublicKey      []byte `json:"enc_public_key"`
	SignPublicKey     []byte `json:"sign_public_key"`
	IdentitySignature []byte `json:"identity_signature"`
	RecoveryKeys      []byte `json:"recovery_keys"`
}

func (g *registration) validate() (err error) {
	if g.Username, err = normalizeUsername(g.Username); err != nil {
		return err
	}
	if err := text("Nombre", g.DisplayName, 1, 128); err != nil {
		return err
	}
	if err := g.credentials.validate(); err != nil {
		return err
	}
	if len(g.RecoveryKeys) != wrappedKeysLen || len(g.EncPublicKey) != 32 ||
		!auth.VerifyIdentity(g.Username, g.EncPublicKey, g.SignPublicKey, g.IdentitySignature) {
		return domain.Invalid("La identidad criptográfica no es válida.")
	}
	return nil
}

func (g *registration) insert(ctx context.Context, q *db.Queries, admin bool, org uuid.UUID) (*db.User, error) {
	id := uuid.Must(uuid.NewV7())
	err := q.CreateUser(ctx, db.CreateUserParams{
		ID: id, Username: g.Username, DisplayName: strings.TrimSpace(g.DisplayName), ClientSalt: g.ClientSalt,
		KdfMemoryKib: g.KDF.MemoryKiB, KdfIterations: g.KDF.Iterations, KdfParallelism: g.KDF.Parallelism,
		AuthHash: auth.HashSecret(g.AuthSecret), EncPublicKey: g.EncPublicKey, SignPublicKey: g.SignPublicKey,
		IdentitySignature: g.IdentitySignature, WrappedKeys: g.WrappedKeys, RecoveryKeys: g.RecoveryKeys,
		IsInstanceAdmin: admin, LastOrgID: &org,
	})
	if database.IsUnique(err) {
		return nil, domain.Conflict("username_taken", "Ese nombre de usuario ya existe.")
	} else if err != nil {
		return nil, err
	}
	u, err := q.GetUser(ctx, id)
	return &u, err
}

func (s *Server) status(_ http.ResponseWriter, r *http.Request) (any, error) {
	if err := s.limit(r, "public:"+ipFrom(r), 60, time.Minute); err != nil {
		return nil, err
	}
	var n int64
	err := s.store.Tx(r.Context(), database.Scope{}, func(q *db.Queries) (err error) { n, err = q.CountUsers(r.Context()); return err })
	return map[string]any{"initialized": n > 0, "api": apiVersion}, err
}

// ---------------------------------------------------------------- Bootstrap

const bootstrapTTL = 15 * time.Minute

// ErrInitialized indica que ya existe al menos un usuario.
var ErrInitialized = errors.New("Zek ya está inicializado") //nolint:staticcheck // nombre propio

// NewBootstrapToken genera el token del primer administrador y anula el previo.
func (s *Server) NewBootstrapToken(ctx context.Context) (string, error) {
	var n int64
	if err := s.store.Tx(ctx, database.Scope{}, func(q *db.Queries) (err error) { n, err = q.CountUsers(ctx); return err }); err != nil {
		return "", err
	}
	if n > 0 {
		return "", ErrInitialized
	}
	token := auth.RandomToken()
	return token, s.cache.Put(ctx, "bootstrap", "current", auth.HashToken(token), bootstrapTTL)
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := s.limit(r, "bootstrap:"+ipFrom(r), 5, 15*time.Minute); err != nil {
		return nil, err
	}
	in, err := decode[struct {
		Token   string       `json:"token"`
		OrgName string       `json:"org_name"`
		User    registration `json:"user"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := in.User.validate(); err != nil {
		return nil, err
	}
	if err := text("Organización", in.OrgName, 1, 128); err != nil {
		return nil, err
	}
	var hash string
	err = s.cache.Peek(r.Context(), "bootstrap", "current", &hash)
	if errors.Is(err, cache.ErrNotFound) || (err == nil && !auth.Equal(auth.HashToken(in.Token), hash)) {
		return nil, &domain.Error{Status: http.StatusForbidden, Code: "bad_bootstrap", Message: "El token de arranque no es válido o ha caducado. Genera otro con «zek-server bootstrap»."}
	} else if err != nil {
		return nil, err
	}
	org := uuid.Must(uuid.NewV7())
	var u *db.User
	err = s.store.Tx(r.Context(), database.Scope{OrgID: org}, func(q *db.Queries) error {
		if err := q.LockBootstrap(r.Context()); err != nil {
			return err
		}
		n, err := q.CountUsers(r.Context())
		if err != nil {
			return err
		}
		if n > 0 {
			return domain.Conflict("initialized", "Zek ya está inicializado.")
		}
		if err := q.CreateOrg(r.Context(), db.CreateOrgParams{ID: org, Name: strings.TrimSpace(in.OrgName)}); err != nil {
			return err
		}
		if u, err = in.User.insert(r.Context(), q, true, org); err != nil {
			return err
		}
		if _, err := q.AddOrgMember(r.Context(), db.AddOrgMemberParams{OrgID: org, UserID: u.ID, Role: domain.RoleAdmin}); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, org, userActor(r, u), domain.Event{Action: domain.ActOrgCreated, ResourceType: "organization", ResourceID: org.String()})
	})
	if err != nil {
		return nil, err
	}
	if err := s.cache.Take(r.Context(), "bootstrap", "current", &hash); err != nil && !errors.Is(err, cache.ErrNotFound) {
		return nil, err
	}
	return s.startSession(w, r, u, false)
}

// ------------------------------------------------------------------- Login

func (s *Server) prelogin(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Username string `json:"username"`
	}](r)
	if err != nil {
		return nil, err
	}
	name, err := normalizeUsername(in.Username)
	if err != nil {
		return nil, err
	}
	if err := s.limit(r, "prelogin:"+ipFrom(r), 60, time.Minute); err != nil {
		return nil, err
	}
	u, err := s.findUser(r.Context(), name)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return map[string]any{"client_salt": s.keys.Decoy("salt", name, 32), "kdf": defaultKDF}, nil
	}
	return map[string]any{"client_salt": u.ClientSalt, "kdf": kdfOf(u)}, nil
}

// findUser devuelve nil si no existe.
func (s *Server) findUser(ctx context.Context, name string) (*db.User, error) {
	var u db.User
	err := s.store.Tx(ctx, database.Scope{}, func(q *db.Queries) (err error) { u, err = q.GetUserByUsername(ctx, name); return err })
	if database.IsNotFound(err) {
		return nil, nil
	}
	return &u, err
}

type mfaTicket struct {
	UserID uuid.UUID `json:"user_id"`
	Source string    `json:"source"`
}

// failFloor es lo mínimo que tarda en llegar un fallo de credenciales. Auditar
// el intento cuesta unos milisegundos que solo ocurren si la cuenta existe, y
// sin este suelo se notarían al medir muchas respuestas.
const failFloor = 250 * time.Millisecond

func pad(r *http.Request, start time.Time) {
	select {
	case <-time.After(time.Until(start.Add(failFloor))):
	case <-r.Context().Done():
	}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) (any, error) {
	start := time.Now()
	in, err := decode[struct {
		Username   string `json:"username"`
		AuthSecret []byte `json:"auth_secret"`
	}](r)
	if err != nil {
		return nil, err
	}
	name, err := normalizeUsername(in.Username)
	if err != nil {
		return nil, err
	}
	block := name + "|" + ipFrom(r)
	if wait, err := s.cache.Blocked(r.Context(), block); err != nil {
		return nil, err
	} else if wait > 0 {
		return nil, tooMany(wait)
	}
	if err := s.limit(r, "login-ip:"+ipFrom(r), 20, time.Minute); err != nil {
		return nil, err
	}
	if err := s.limit(r, "login-user:"+name, 10, time.Minute); err != nil {
		return nil, err
	}
	u, err := s.findUser(r.Context(), name)
	if err != nil {
		return nil, err
	}
	hash := ""
	if u != nil {
		hash = u.AuthHash
	}
	if !auth.VerifySecret(in.AuthSecret, hash) {
		if err := s.cache.Fail(r.Context(), block); err != nil {
			return nil, err
		}
		if u != nil {
			if err := s.auditUser(r, u, domain.Event{Action: domain.ActLoginFailed, Metadata: map[string]any{"reason": "password"}}); err != nil {
				return nil, err
			}
		}
		pad(r, start)
		return nil, errCredentials
	}
	if err := s.cache.Clear(r.Context(), block); err != nil {
		return nil, err
	}
	methods, err := s.mfaMethods(r.Context(), u)
	if err != nil {
		return nil, err
	}
	if len(methods) > 0 {
		ticket := auth.RandomToken()
		err := s.cache.Put(r.Context(), "mfa", auth.HashToken(ticket), mfaTicket{u.ID, source(r)}, 5*time.Minute)
		return map[string]any{"mfa_required": true, "methods": methods, "ticket": ticket}, err
	}
	return s.startSession(w, r, u, false)
}

func (s *Server) mfaMethods(ctx context.Context, u *db.User) ([]string, error) {
	var methods []string
	if u.TotpEnabledAt != nil {
		methods = append(methods, "totp")
	}
	err := s.store.Tx(ctx, database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		c, err := q.ListCredentials(ctx, u.ID)
		if len(c) > 0 {
			methods = append(methods, "passkey")
		}
		return err
	})
	return methods, err
}

// auditUser registra un evento de cuenta en cada organización de la persona.
func (s *Server) auditUser(r *http.Request, u *db.User, e domain.Event) error {
	return s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error { return s.auditUserTx(r, q, u, e) })
}

func (s *Server) auditUserTx(r *http.Request, q *db.Queries, u *db.User, e domain.Event) error {
	if err := database.SetScope(r.Context(), q, database.Scope{UserID: u.ID}); err != nil {
		return err
	}
	orgs, err := q.ListMyOrgs(r.Context(), u.ID)
	if err != nil {
		return err
	}
	e.ResourceType, e.ResourceID = "user", u.ID.String()
	a := userActor(r, u)
	if p := principalFrom(r); p != nil {
		a = s.actor(r)
	}
	for _, o := range orgs {
		if err := database.SetScope(r.Context(), q, database.Scope{OrgID: o.ID, UserID: u.ID}); err != nil {
			return err
		}
		if err := domain.Record(r.Context(), q, o.ID, a, e); err != nil {
			return err
		}
	}
	return nil
}

// startSession crea una sesión nueva. Se llama tras el login, tras el MFA y
// tras cambiar la contraseña, así que el identificador siempre se regenera.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u *db.User, mfa bool) (any, error) {
	maxAge := s.cfg.SessionMax
	err := s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		orgs, err := q.ListMyOrgs(r.Context(), u.ID)
		for i, o := range orgs {
			d := time.Duration(o.SessionMaxMinutes) * time.Minute
			if i == 0 || d < maxAge {
				maxAge = d
			}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	sess := &cache.Session{UserID: u.ID, MFA: mfa, Source: source(r), IP: ipFrom(r), UserAgent: userAgent(r), CreatedAt: now, LastSeen: now, ExpiresAt: now.Add(maxAge)}
	if sess.Source == "web" {
		sess.Idle = s.cfg.SessionIdle
	}
	// Una sesión anterior del mismo navegador deja de valer.
	if old, err := r.Cookie(sessionCookie); err == nil && sess.Source == "web" {
		if prev, err := s.cache.Session(r.Context(), old.Value); err == nil {
			_ = s.cache.RevokeSession(r.Context(), prev.UserID, prev.ID)
		}
	}
	token, err := s.cache.CreateSession(r.Context(), sess)
	if err != nil {
		return nil, err
	}
	if err := s.auditUser(r, u, domain.Event{Action: domain.ActLogin, Metadata: map[string]any{"mfa": mfa}}); err != nil {
		return nil, err
	}
	if sess.Source == "cli" {
		return map[string]any{"token": sessionPrefix + token, "expires_at": sess.ExpiresAt}, nil
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: sess.ExpiresAt})
	return map[string]any{"csrf": sess.CSRF}, nil
}

func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) (any, error) {
	p := principalFrom(r)
	clearCookie(w)
	if err := s.cache.RevokeSession(r.Context(), p.user.ID, p.session.ID); err != nil && !errors.Is(err, cache.ErrNotFound) {
		return nil, err
	}
	return nil, s.auditUser(r, &p.user, domain.Event{Action: domain.ActLogout})
}

// --------------------------------------------------------------------- MFA

var errMFA = &domain.Error{Status: http.StatusUnauthorized, Code: "bad_code", Message: "El código no es correcto o ya se usó."}
var errTicket = &domain.Error{Status: http.StatusUnauthorized, Code: "mfa_expired", Message: "El inicio de sesión caducó. Empieza de nuevo."}

func (s *Server) ticketUser(r *http.Request, ticket string) (*db.User, error) {
	var t mfaTicket
	err := s.cache.Peek(r.Context(), "mfa", auth.HashToken(ticket), &t)
	if errors.Is(err, cache.ErrNotFound) || (err == nil && t.Source != source(r)) {
		return nil, errTicket
	} else if err != nil {
		return nil, err
	}
	var u db.User
	err = s.store.Tx(r.Context(), database.Scope{}, func(q *db.Queries) (err error) { u, err = q.GetUser(r.Context(), t.UserID); return err })
	return &u, err
}

func (s *Server) consumeTicket(r *http.Request, ticket string) error {
	var t mfaTicket
	err := s.cache.Take(r.Context(), "mfa", auth.HashToken(ticket), &t)
	if errors.Is(err, cache.ErrNotFound) {
		return errTicket
	}
	return err
}

func (s *Server) mfaTOTP(w http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Ticket string `json:"ticket"`
		Code   string `json:"code"`
	}](r)
	if err != nil {
		return nil, err
	}
	u, err := s.ticketUser(r, in.Ticket)
	if err != nil {
		return nil, err
	}
	if err := s.limit(r, "mfa-ip:"+ipFrom(r), 20, 15*time.Minute); err != nil {
		return nil, err
	}
	if err := s.checkSecondFactor(r, u, in.Code); err != nil {
		return nil, err
	}
	if err := s.consumeTicket(r, in.Ticket); err != nil {
		return nil, err
	}
	return s.startSession(w, r, u, true)
}

// checkSecondFactor acepta un código TOTP o uno de respaldo, cada uno una vez.
func (s *Server) checkSecondFactor(r *http.Request, u *db.User, code string) error {
	if err := s.limit(r, "mfa:"+u.ID.String(), 5, 5*time.Minute); err != nil {
		return err
	}
	if u.TotpEnabledAt == nil {
		return errMFA
	}
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	ok := false
	if len(code) == 6 {
		secret, err := s.keys.OpenTOTP(u.TotpSecret, u.ID.String())
		if err != nil {
			return err
		}
		if step, match := auth.MatchTOTP(secret, code, time.Now()); match {
			if ok, err = s.useStep(r, u.ID, step); err != nil {
				return err
			}
		}
	} else {
		err := s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
			n, err := q.UseBackupCode(r.Context(), db.UseBackupCodeParams{UserID: u.ID, CodeHash: auth.HashBackupCode(code)})
			ok = n == 1
			return err
		})
		if err != nil {
			return err
		}
	}
	if !ok {
		if err := s.auditUser(r, u, domain.Event{Action: domain.ActLoginFailed, Metadata: map[string]any{"reason": "mfa"}}); err != nil {
			return err
		}
		return errMFA
	}
	return nil
}

func (s *Server) useStep(r *http.Request, user uuid.UUID, step int64) (bool, error) {
	b, _ := json.Marshal(step)
	return s.cache.Once(r.Context(), "totp", user.String()+":"+string(b), 90*time.Second)
}

// ------------------------------------------------------------ Recuperación

type recoverState struct {
	UserID    uuid.UUID `json:"user_id"`
	Challenge []byte    `json:"challenge"`
}

func (s *Server) recoverBegin(_ http.ResponseWriter, r *http.Request) (any, error) {
	if err := s.limit(r, "recover:"+ipFrom(r), 5, 15*time.Minute); err != nil {
		return nil, err
	}
	in, err := decode[struct {
		Username string `json:"username"`
	}](r)
	if err != nil {
		return nil, err
	}
	name, err := normalizeUsername(in.Username)
	if err != nil {
		return nil, err
	}
	u, err := s.findUser(r.Context(), name)
	if err != nil {
		return nil, err
	}
	st := recoverState{Challenge: auth.RandomBytes(32)}
	blob := s.keys.Decoy("recovery", name, wrappedKeysLen)
	if u != nil {
		st.UserID, blob = u.ID, u.RecoveryKeys
	}
	id := auth.RandomToken()
	err = s.cache.Put(r.Context(), "recover", auth.HashToken(id), st, 10*time.Minute)
	return map[string]any{"id": id, "challenge": st.Challenge, "recovery_keys": blob}, err
}

func (s *Server) recoverFinish(_ http.ResponseWriter, r *http.Request) (any, error) {
	start := time.Now()
	if err := s.limit(r, "recover-finish:"+ipFrom(r), 5, 15*time.Minute); err != nil {
		return nil, err
	}
	in, err := decode[struct {
		credentials
		ID           string `json:"id"`
		RecoveryKeys []byte `json:"recovery_keys"`
		Signature    []byte `json:"signature"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if len(in.RecoveryKeys) != wrappedKeysLen {
		return nil, domain.Invalid("El kit de recuperación nuevo no es válido.")
	}
	bad := &domain.Error{Status: http.StatusForbidden, Code: "bad_recovery", Message: "No se pudo verificar la recuperación. Revisa el usuario y la clave."}
	var st recoverState
	if err := s.cache.Take(r.Context(), "recover", auth.HashToken(in.ID), &st); errors.Is(err, cache.ErrNotFound) {
		return nil, bad
	} else if err != nil {
		return nil, err
	}
	if st.UserID == uuid.Nil {
		pad(r, start)
		return nil, bad
	}
	var u db.User
	err = s.store.Tx(r.Context(), database.Scope{UserID: st.UserID}, func(q *db.Queries) (err error) {
		u, err = q.GetUser(r.Context(), st.UserID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !auth.VerifyRecovery(u.SignPublicKey, in.Signature, st.Challenge, in.ClientSalt, in.AuthSecret, in.WrappedKeys, in.RecoveryKeys) {
		if err := s.auditUser(r, &u, domain.Event{Action: domain.ActRecoveryFailed}); err != nil {
			return nil, err
		}
		pad(r, start)
		return nil, bad
	}
	err = s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		if err := saveCredentials(r.Context(), q, u.ID, &in.credentials); err != nil {
			return err
		}
		if err := q.UpdateRecovery(r.Context(), db.UpdateRecoveryParams{RecoveryKeys: in.RecoveryKeys, ID: u.ID}); err != nil {
			return err
		}
		return s.auditUserTx(r, q, &u, domain.Event{Action: domain.ActAccountRecovered})
	})
	if err != nil {
		return nil, err
	}
	return nil, s.cache.RevokeAll(r.Context(), u.ID, uuid.Nil)
}

func saveCredentials(ctx context.Context, q *db.Queries, id uuid.UUID, c *credentials) error {
	return q.UpdateCredentials(ctx, db.UpdateCredentialsParams{
		ClientSalt: c.ClientSalt, KdfMemoryKib: c.KDF.MemoryKiB, KdfIterations: c.KDF.Iterations, KdfParallelism: c.KDF.Parallelism,
		AuthHash: auth.HashSecret(c.AuthSecret), WrappedKeys: c.WrappedKeys, ID: id,
	})
}

// ------------------------------------------------------------ Invitaciones

var errInvite = &domain.Error{Status: http.StatusNotFound, Code: "bad_invitation", Message: "La invitación no es válida, ya se usó o ha caducado."}

// withInvitation abre una transacción en la organización que invita.
func (s *Server) withInvitation(r *http.Request, token string, user uuid.UUID, fn func(q *db.Queries, i *db.Invitation) error) error {
	// Quien acierta no se frena; quien falla, enseguida y cada vez más.
	block := "invite|" + ipFrom(r)
	if wait, err := s.cache.Blocked(r.Context(), block); err != nil {
		return err
	} else if wait > 0 {
		return tooMany(wait)
	}
	if err := s.limit(r, "invite:"+ipFrom(r), 60, 15*time.Minute); err != nil {
		return err
	}
	hash := auth.HashToken(token)
	err := s.store.Tx(r.Context(), database.Scope{UserID: user, Lookup: hash}, func(q *db.Queries) error {
		i, err := q.FindInvitation(r.Context(), hash)
		if database.IsNotFound(err) {
			return errInvite
		} else if err != nil {
			return err
		}
		if err := database.SetScope(r.Context(), q, database.Scope{OrgID: i.OrgID, UserID: user}); err != nil {
			return err
		}
		return fn(q, &i)
	})
	if errors.Is(err, errInvite) {
		s.log.WarnContext(r.Context(), "invitación no válida", "ip", ipFrom(r))
		if err := s.cache.Fail(r.Context(), block); err != nil {
			return err
		}
	}
	return err
}

func (s *Server) inviteLookup(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Token string `json:"token"`
	}](r)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	err = s.withInvitation(r, in.Token, uuid.Nil, func(q *db.Queries, i *db.Invitation) error {
		o, err := q.GetOrg(r.Context(), i.OrgID)
		if err != nil {
			return err
		}
		out["org_name"], out["username"], out["expires_at"], out["project_role"] = o.Name, i.Username, i.ExpiresAt, i.ProjectRole
		if i.ProjectID != nil {
			p, err := q.GetProject(r.Context(), db.GetProjectParams{OrgID: i.OrgID, ID: *i.ProjectID})
			if err != nil {
				return err
			}
			out["project_name"] = p.Name
		}
		if i.InvitedBy != nil {
			u, err := q.GetUser(r.Context(), *i.InvitedBy)
			if err != nil {
				return err
			}
			out["invited_by"] = u.DisplayName
			// Quien acepta la compara con la huella que viajó en el enlace.
			out["inviter"] = map[string]any{"id": u.ID, "username": u.Username, "enc_public_key": u.EncPublicKey, "sign_public_key": u.SignPublicKey}
		}
		_, err = q.GetUserByUsername(r.Context(), i.Username)
		out["account_exists"] = err == nil
		if database.IsNotFound(err) {
			err = nil
		}
		return err
	})
	return out, err
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Token string       `json:"token"`
		User  registration `json:"user"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := in.User.validate(); err != nil {
		return nil, err
	}
	var u *db.User
	err = s.withInvitation(r, in.Token, uuid.Nil, func(q *db.Queries, i *db.Invitation) error {
		if i.Username != in.User.Username {
			return domain.Invalid("La invitación es para otro nombre de usuario.")
		}
		var err error
		if u, err = in.User.insert(r.Context(), q, false, i.OrgID); err != nil {
			return err
		}
		return s.applyInvitation(r, q, i, u)
	})
	if err != nil {
		return nil, err
	}
	return s.startSession(w, r, u, false)
}

func (s *Server) acceptInvitation(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Token string `json:"token"`
	}](r)
	if err != nil {
		return nil, err
	}
	u := &principalFrom(r).user
	var org uuid.UUID
	err = s.withInvitation(r, in.Token, u.ID, func(q *db.Queries, i *db.Invitation) error {
		if i.Username != u.Username {
			return domain.Invalid("La invitación es para otro nombre de usuario.")
		}
		org = i.OrgID
		if err := q.SetLastOrg(r.Context(), db.SetLastOrgParams{OrgID: &org, ID: u.ID}); err != nil {
			return err
		}
		return s.applyInvitation(r, q, i, u)
	})
	return map[string]any{"org_id": org}, err
}

func (s *Server) applyInvitation(r *http.Request, q *db.Queries, i *db.Invitation, u *db.User) error {
	ctx := r.Context()
	if n, err := q.AcceptInvitation(ctx, i.ID); err != nil {
		return err
	} else if n != 1 {
		return errInvite
	}
	if _, err := q.AddOrgMember(ctx, db.AddOrgMemberParams{OrgID: i.OrgID, UserID: u.ID, Role: i.OrgRole}); err != nil {
		return err
	}
	if i.ProjectID != nil {
		var grants []domain.EnvGrant
		if err := json.Unmarshal(i.EnvAccess, &grants); err != nil {
			return err
		}
		n, err := q.AddProjectMember(ctx, db.AddProjectMemberParams{OrgID: i.OrgID, ProjectID: *i.ProjectID, UserID: u.ID, Role: *i.ProjectRole})
		if err != nil {
			return err
		}
		if n == 1 { // si ya era miembro, conserva sus permisos actuales
			if err := domain.SetGrants(ctx, q, i.OrgID, *i.ProjectID, u.ID, *i.ProjectRole, grants); err != nil {
				return err
			}
		}
	}
	return domain.Record(ctx, q, i.OrgID, userActor(r, u), domain.Event{
		Action: domain.ActInviteAccepted, ResourceType: "user", ResourceID: u.ID.String(), ProjectID: i.ProjectID,
		Metadata: map[string]any{"invitation_id": i.ID, "username": u.Username},
	})
}

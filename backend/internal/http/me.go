package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/cache"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

func (s *Server) me(_ http.ResponseWriter, r *http.Request) (any, error) {
	p := principalFrom(r)
	u := &p.user
	var orgs []map[string]any
	var codes int64
	var creds []db.WebauthnCredential
	err := s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		list, err := q.ListMyOrgs(r.Context(), u.ID)
		if err != nil {
			return err
		}
		orgs = []map[string]any{}
		for _, o := range list {
			org := db.Organization{ID: o.ID, RequireMfa: o.RequireMfa, SessionMaxMinutes: o.SessionMaxMinutes, IpAllowlist: o.IpAllowlist}
			var blocked *string
			var de *domain.Error
			if errors.As(policyError(&org, p.session, ipFrom(r)), &de) {
				blocked = &de.Code
			}
			orgs = append(orgs, map[string]any{"id": o.ID, "name": o.Name, "role": o.Role, "blocked": blocked})
		}
		if codes, err = q.CountBackupCodes(r.Context(), u.ID); err != nil {
			return err
		}
		creds, err = q.ListCredentials(r.Context(), u.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": u.ID, "username": u.Username, "display_name": u.DisplayName, "created_at": u.CreatedAt,
		"enc_public_key": u.EncPublicKey, "sign_public_key": u.SignPublicKey, "identity_signature": u.IdentitySignature,
		"client_salt": u.ClientSalt, "kdf": kdfOf(u), "wrapped_keys": u.WrappedKeys,
		"recovery_created_at": u.RecoveryCreatedAt, "is_instance_admin": u.IsInstanceAdmin,
		"totp_enabled": u.TotpEnabledAt != nil, "backup_codes_left": codes, "passkeys": len(creds),
		"auto_lock_minutes": u.AutoLockMinutes, "clipboard_seconds": u.ClipboardSeconds, "last_org_id": u.LastOrgID,
		"orgs": orgs, "csrf": p.session.CSRF,
		"session": map[string]any{"id": p.session.ID, "mfa": p.session.MFA, "expires_at": p.session.ExpiresAt},
	}, nil
}

func (s *Server) updateMe(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		DisplayName      *string    `json:"display_name"`
		AutoLockMinutes  *int32     `json:"auto_lock_minutes"`
		ClipboardSeconds *int32     `json:"clipboard_seconds"`
		LastOrgID        *uuid.UUID `json:"last_org_id"`
	}](r)
	if err != nil {
		return nil, err
	}
	u := principalFrom(r).user
	if in.DisplayName != nil {
		if err := text("Nombre", *in.DisplayName, 1, 128); err != nil {
			return nil, err
		}
		u.DisplayName = strings.TrimSpace(*in.DisplayName)
	}
	if v := in.AutoLockMinutes; v != nil {
		if *v != 5 && *v != 15 && *v != 30 && *v != 60 {
			return nil, domain.Invalid("Tiempo de bloqueo no válido.")
		}
		u.AutoLockMinutes = *v
	}
	if v := in.ClipboardSeconds; v != nil {
		if *v != 15 && *v != 30 && *v != 60 {
			return nil, domain.Invalid("Tiempo de portapapeles no válido.")
		}
		u.ClipboardSeconds = *v
	}
	return nil, s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		if in.LastOrgID != nil {
			if err := q.SetLastOrg(r.Context(), db.SetLastOrgParams{OrgID: in.LastOrgID, ID: u.ID}); err != nil {
				return err
			}
		}
		return q.UpdateProfile(r.Context(), db.UpdateProfileParams{DisplayName: u.DisplayName, AutoLockMinutes: u.AutoLockMinutes, ClipboardSeconds: u.ClipboardSeconds, ID: u.ID})
	})
}

// reauth exige volver a demostrar la contraseña maestra en acciones sensibles.
func (s *Server) reauth(r *http.Request, secret []byte) error {
	u := &principalFrom(r).user
	if err := s.limit(r, "reauth:"+u.ID.String(), 10, 5*time.Minute); err != nil {
		return err
	}
	if !auth.VerifySecret(secret, u.AuthHash) {
		return &domain.Error{Status: http.StatusForbidden, Code: "bad_password", Message: "La contraseña maestra no es correcta."}
	}
	return nil
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		credentials
		CurrentAuthSecret []byte `json:"current_auth_secret"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if err := s.reauth(r, in.CurrentAuthSecret); err != nil {
		return nil, err
	}
	p := principalFrom(r)
	err = s.store.Tx(r.Context(), database.Scope{UserID: p.user.ID}, func(q *db.Queries) error {
		if err := saveCredentials(r.Context(), q, p.user.ID, &in.credentials); err != nil {
			return err
		}
		return s.auditUserTx(r, q, &p.user, domain.Event{Action: domain.ActPasswordChanged})
	})
	if err != nil {
		return nil, err
	}
	if err := s.cache.RevokeAll(r.Context(), p.user.ID, uuid.Nil); err != nil {
		return nil, err
	}
	return s.startSession(w, r, &p.user, p.session.MFA)
}

func (s *Server) regenerateRecovery(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		AuthSecret   []byte `json:"auth_secret"`
		RecoveryKeys []byte `json:"recovery_keys"`
	}](r)
	if err != nil {
		return nil, err
	}
	if len(in.RecoveryKeys) != wrappedKeysLen {
		return nil, domain.Invalid("El kit de recuperación no es válido.")
	}
	if err := s.reauth(r, in.AuthSecret); err != nil {
		return nil, err
	}
	u := &principalFrom(r).user
	return nil, s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		if err := q.UpdateRecovery(r.Context(), db.UpdateRecoveryParams{RecoveryKeys: in.RecoveryKeys, ID: u.ID}); err != nil {
			return err
		}
		return s.auditUserTx(r, q, u, domain.Event{Action: domain.ActRecoveryKit})
	})
}

// -------------------------------------------------------------------- TOTP

func (s *Server) totpBegin(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		AuthSecret []byte `json:"auth_secret"`
	}](r)
	if err != nil {
		return nil, err
	}
	// Con una sesión robada, activar un segundo factor dejaría fuera a su dueño.
	if err := s.reauth(r, in.AuthSecret); err != nil {
		return nil, err
	}
	u := &principalFrom(r).user
	if u.TotpEnabledAt != nil {
		return nil, domain.Conflict("totp_enabled", "La app autenticadora ya está activada.")
	}
	secret, uri, err := auth.NewTOTP("Zek", u.Username)
	if err != nil {
		return nil, err
	}
	sealed, err := s.keys.SealTOTP(secret, u.ID.String())
	if err != nil {
		return nil, err
	}
	err = s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		return q.SetTOTPSecret(r.Context(), db.SetTOTPSecretParams{TotpSecret: sealed, ID: u.ID})
	})
	return map[string]any{"secret": secret, "uri": uri}, err
}

func (s *Server) totpEnable(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Code string `json:"code"`
	}](r)
	if err != nil {
		return nil, err
	}
	p := principalFrom(r)
	u := &p.user
	if err := s.limit(r, "totp-enable:"+u.ID.String(), 10, 5*time.Minute); err != nil {
		return nil, err
	}
	if u.TotpEnabledAt != nil || u.TotpSecret == nil {
		return nil, domain.Conflict("totp_state", "Vuelve a empezar la activación.")
	}
	secret, err := s.keys.OpenTOTP(u.TotpSecret, u.ID.String())
	if err != nil {
		return nil, err
	}
	step, ok := auth.MatchTOTP(secret, strings.TrimSpace(in.Code), time.Now())
	if ok {
		if ok, err = s.useStep(r, u.ID, step); err != nil {
			return nil, err
		}
	}
	if !ok {
		return nil, errMFA
	}
	codes, hashes := auth.NewBackupCodes()
	err = s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		if err := q.EnableTOTP(r.Context(), u.ID); err != nil {
			return err
		}
		if err := q.DeleteBackupCodes(r.Context(), u.ID); err != nil {
			return err
		}
		for _, h := range hashes {
			if err := q.AddBackupCode(r.Context(), db.AddBackupCodeParams{UserID: u.ID, CodeHash: h}); err != nil {
				return err
			}
		}
		return s.auditUserTx(r, q, u, domain.Event{Action: domain.ActMFAEnabled, Metadata: map[string]any{"method": "totp"}})
	})
	if err != nil {
		return nil, err
	}
	// Acaba de demostrar el segundo factor: la sesión actual ya cuenta como MFA.
	if err := s.cache.MarkMFA(r.Context(), p.token); err != nil {
		return nil, err
	}
	return map[string]any{"backup_codes": codes}, nil
}

func (s *Server) totpDisable(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		AuthSecret []byte `json:"auth_secret"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := s.reauth(r, in.AuthSecret); err != nil {
		return nil, err
	}
	u := &principalFrom(r).user
	return nil, s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		if err := q.ClearTOTP(r.Context(), u.ID); err != nil {
			return err
		}
		if err := q.DeleteBackupCodes(r.Context(), u.ID); err != nil {
			return err
		}
		return s.auditUserTx(r, q, u, domain.Event{Action: domain.ActMFADisabled, Metadata: map[string]any{"method": "totp"}})
	})
}

// ---------------------------------------------------------------- Passkeys

type waUser struct {
	u     *db.User
	creds []webauthn.Credential
}

func (w *waUser) WebAuthnID() []byte                         { return w.u.ID[:] }
func (w *waUser) WebAuthnName() string                       { return w.u.Username }
func (w *waUser) WebAuthnDisplayName() string                { return w.u.DisplayName }
func (w *waUser) WebAuthnCredentials() []webauthn.Credential { return w.creds }

func (s *Server) waLoad(r *http.Request, u *db.User) (*waUser, []db.WebauthnCredential, error) {
	var rows []db.WebauthnCredential
	err := s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) (err error) {
		rows, err = q.ListCredentials(r.Context(), u.ID)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	w := &waUser{u: u}
	for _, row := range rows {
		var c webauthn.Credential
		if err := json.Unmarshal(row.Credential, &c); err != nil {
			return nil, nil, err
		}
		w.creds = append(w.creds, c)
	}
	return w, rows, nil
}

func (s *Server) waSave(r *http.Request, options any, data *webauthn.SessionData) (any, error) {
	id := auth.RandomToken()
	err := s.cache.Put(r.Context(), "webauthn", auth.HashToken(id), data, 5*time.Minute)
	return map[string]any{"id": id, "options": options}, err
}

type waFinish struct {
	ID       string          `json:"id"`
	Ticket   string          `json:"ticket,omitempty"`
	Name     string          `json:"name,omitempty"`
	Response json.RawMessage `json:"response"`
}

var errPasskey = &domain.Error{Status: http.StatusUnauthorized, Code: "bad_passkey", Message: "No se pudo verificar la passkey."}

func (s *Server) waSession(r *http.Request, id string) (*webauthn.SessionData, error) {
	var data webauthn.SessionData
	err := s.cache.Take(r.Context(), "webauthn", auth.HashToken(id), &data)
	if errors.Is(err, cache.ErrNotFound) {
		return nil, errPasskey
	}
	return &data, err
}

func (s *Server) passkeyRegisterBegin(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		AuthSecret []byte `json:"auth_secret"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := s.reauth(r, in.AuthSecret); err != nil {
		return nil, err
	}
	wu, _, err := s.waLoad(r, &principalFrom(r).user)
	if err != nil {
		return nil, err
	}
	var exclude []protocol.CredentialDescriptor
	for _, c := range wu.creds {
		exclude = append(exclude, c.Descriptor())
	}
	opts, data, err := s.wa.BeginRegistration(wu,
		webauthn.WithExclusions(exclude),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired,
		}))
	if err != nil {
		return nil, err
	}
	return s.waSave(r, opts.Response, data)
}

func (s *Server) passkeyRegisterFinish(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[waFinish](r)
	if err != nil {
		return nil, err
	}
	if err := text("Nombre", in.Name, 1, 64); err != nil {
		return nil, err
	}
	data, err := s.waSession(r, in.ID)
	if err != nil {
		return nil, err
	}
	p := principalFrom(r)
	parsed, err := protocol.ParseCredentialCreationResponseBytes(in.Response)
	if err != nil {
		return nil, errPasskey
	}
	cred, err := s.wa.CreateCredential(&waUser{u: &p.user}, *data, parsed)
	if err != nil {
		return nil, errPasskey
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}
	id := uuid.Must(uuid.NewV7())
	err = s.store.Tx(r.Context(), database.Scope{UserID: p.user.ID}, func(q *db.Queries) error {
		err := q.CreateCredential(r.Context(), db.CreateCredentialParams{ID: id, UserID: p.user.ID, CredentialID: cred.ID, Name: strings.TrimSpace(in.Name), Credential: raw})
		if database.IsUnique(err) {
			return domain.Conflict("passkey_exists", "Esa passkey ya está registrada.")
		} else if err != nil {
			return err
		}
		return s.auditUserTx(r, q, &p.user, domain.Event{Action: domain.ActMFAEnabled, Metadata: map[string]any{"method": "passkey", "name": in.Name}})
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id}, s.cache.MarkMFA(r.Context(), p.token)
}

func (s *Server) listPasskeys(_ http.ResponseWriter, r *http.Request) (any, error) {
	_, rows, err := s.waLoad(r, &principalFrom(r).user)
	out := []map[string]any{}
	for _, c := range rows {
		out = append(out, map[string]any{"id": c.ID, "credential_id": c.CredentialID, "name": c.Name, "created_at": c.CreatedAt, "last_used_at": c.LastUsedAt, "prf_keys": c.PrfKeys})
	}
	return out, err
}

func (s *Server) setPasskeyKeys(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r, "passkeyID")
	if err != nil {
		return nil, err
	}
	in, err := decode[struct {
		PRFKeys []byte `json:"prf_keys"`
	}](r)
	if err != nil {
		return nil, err
	}
	if len(in.PRFKeys) != wrappedKeysLen {
		return nil, domain.Invalid("Las claves cifradas no son válidas.")
	}
	u := &principalFrom(r).user
	return nil, s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		n, err := q.SetCredentialKeys(r.Context(), db.SetCredentialKeysParams{PrfKeys: in.PRFKeys, ID: id, UserID: u.ID})
		if err == nil && n == 0 {
			err = domain.ErrNotFound
		}
		return err
	})
}

func (s *Server) deletePasskey(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r, "passkeyID")
	if err != nil {
		return nil, err
	}
	in, err := decode[struct {
		AuthSecret []byte `json:"auth_secret"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := s.reauth(r, in.AuthSecret); err != nil {
		return nil, err
	}
	u := &principalFrom(r).user
	return nil, s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		n, err := q.DeleteCredential(r.Context(), db.DeleteCredentialParams{ID: id, UserID: u.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return s.auditUserTx(r, q, u, domain.Event{Action: domain.ActMFADisabled, Metadata: map[string]any{"method": "passkey"}})
	})
}

func (s *Server) passkeyBegin(_ http.ResponseWriter, r *http.Request) (any, error) {
	if err := s.limit(r, "passkey:"+ipFrom(r), 20, time.Minute); err != nil {
		return nil, err
	}
	opts, data, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, err
	}
	return s.waSave(r, opts.Response, data)
}

func (s *Server) passkeyFinish(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := s.limit(r, "passkey-finish:"+ipFrom(r), 20, time.Minute); err != nil {
		return nil, err
	}
	in, err := decode[waFinish](r)
	if err != nil {
		return nil, err
	}
	data, err := s.waSession(r, in.ID)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(in.Response)
	if err != nil {
		return nil, errPasskey
	}
	var wu *waUser
	var rows []db.WebauthnCredential
	_, cred, err := s.wa.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
		id, err := uuid.FromBytes(handle)
		if err != nil {
			return nil, err
		}
		var u db.User
		if err := s.store.Tx(r.Context(), database.Scope{UserID: id}, func(q *db.Queries) (err error) { u, err = q.GetUser(r.Context(), id); return err }); err != nil {
			return nil, err
		}
		wu, rows, err = s.waLoad(r, &u)
		return wu, err
	}, *data, parsed)
	if err != nil {
		return nil, errPasskey
	}
	return s.finishPasskey(w, r, wu, rows, cred)
}

func (s *Server) mfaPasskeyBegin(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Ticket string `json:"ticket"`
	}](r)
	if err != nil {
		return nil, err
	}
	u, err := s.ticketUser(r, in.Ticket)
	if err != nil {
		return nil, err
	}
	if err := s.limit(r, "mfa-passkey:"+u.ID.String(), 10, 5*time.Minute); err != nil {
		return nil, err
	}
	wu, _, err := s.waLoad(r, u)
	if err != nil {
		return nil, err
	}
	opts, data, err := s.wa.BeginLogin(wu, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, errPasskey
	}
	return s.waSave(r, opts.Response, data)
}

func (s *Server) mfaPasskeyFinish(w http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[waFinish](r)
	if err != nil {
		return nil, err
	}
	u, err := s.ticketUser(r, in.Ticket)
	if err != nil {
		return nil, err
	}
	data, err := s.waSession(r, in.ID)
	if err != nil {
		return nil, err
	}
	wu, rows, err := s.waLoad(r, u)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(in.Response)
	if err != nil {
		return nil, errPasskey
	}
	cred, err := s.wa.ValidateLogin(wu, *data, parsed)
	if err != nil {
		return nil, errPasskey
	}
	if err := s.consumeTicket(r, in.Ticket); err != nil {
		return nil, err
	}
	return s.finishPasskey(w, r, wu, rows, cred)
}

func (s *Server) finishPasskey(w http.ResponseWriter, r *http.Request, wu *waUser, rows []db.WebauthnCredential, cred *webauthn.Credential) (any, error) {
	if cred.Authenticator.CloneWarning {
		return nil, errPasskey // el contador retrocedió: posible autenticador clonado
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}
	err = s.store.Tx(r.Context(), database.Scope{UserID: wu.u.ID}, func(q *db.Queries) error {
		return q.TouchCredential(r.Context(), db.TouchCredentialParams{Credential: raw, CredentialID: cred.ID})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.startSession(w, r, wu.u, true)
	if m, ok := out.(map[string]any); ok {
		for _, c := range rows {
			if string(c.CredentialID) == string(cred.ID) {
				m["prf_keys"] = c.PrfKeys
			}
		}
	}
	return out, err
}

// ---------------------------------------------------------------- Sesiones

func (s *Server) listSessions(_ http.ResponseWriter, r *http.Request) (any, error) {
	p := principalFrom(r)
	list, err := s.cache.Sessions(r.Context(), p.user.ID)
	sort.Slice(list, func(i, j int) bool { return list[i].LastSeen.After(list[j].LastSeen) })
	out := []map[string]any{}
	for _, x := range list {
		out = append(out, map[string]any{"id": x.ID, "source": x.Source, "ip": x.IP, "user_agent": x.UserAgent, "mfa": x.MFA,
			"created_at": x.CreatedAt, "last_seen": x.LastSeen, "expires_at": x.ExpiresAt, "current": x.ID == p.session.ID})
	}
	return out, err
}

func (s *Server) revokeSession(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r, "sessionID")
	if err != nil {
		return nil, err
	}
	u := &principalFrom(r).user
	if err := s.cache.RevokeSession(r.Context(), u.ID, id); errors.Is(err, cache.ErrNotFound) {
		return nil, domain.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return nil, s.auditUser(r, u, domain.Event{Action: domain.ActSessionRevoked, Metadata: map[string]any{"session_id": id}})
}

func (s *Server) revokeOtherSessions(_ http.ResponseWriter, r *http.Request) (any, error) {
	p := principalFrom(r)
	if err := s.cache.RevokeAll(r.Context(), p.user.ID, p.session.ID); err != nil {
		return nil, err
	}
	return nil, s.auditUser(r, &p.user, domain.Event{Action: domain.ActSessionRevoked, Metadata: map[string]any{"scope": "others"}})
}

// ---------------------------------------------------------- Huellas fijadas

type pin struct {
	SubjectID  uuid.UUID `json:"subject_id"`
	PublicKeys []byte    `json:"public_keys"` // X25519 || Ed25519
	Verified   bool      `json:"verified"`
	Signature  []byte    `json:"signature"`
}

func (s *Server) listPins(_ http.ResponseWriter, r *http.Request) (any, error) {
	u := &principalFrom(r).user
	out := []pin{}
	err := s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		rows, err := q.ListPins(r.Context(), u.ID)
		for _, p := range rows {
			out = append(out, pin{p.SubjectID, p.PublicKeys, p.Verified, p.Signature})
		}
		return err
	})
	return out, err
}

func (s *Server) putPins(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Pins []pin `json:"pins"`
	}](r)
	if err != nil {
		return nil, err
	}
	u := &principalFrom(r).user
	return nil, s.store.Tx(r.Context(), database.Scope{UserID: u.ID}, func(q *db.Queries) error {
		for _, p := range in.Pins {
			flag := []byte{0}
			if p.Verified {
				flag[0] = 1
			}
			if len(p.PublicKeys) != 64 || !auth.Verify(u.SignPublicKey, p.Signature, []byte("zek-v1-pin\x00"), u.ID[:], p.SubjectID[:], p.PublicKeys, flag) {
				return domain.Invalid("La firma de la huella no es válida.")
			}
			n, err := q.UpsertPin(r.Context(), db.UpsertPinParams{OwnerID: u.ID, SubjectID: p.SubjectID, PublicKeys: p.PublicKeys, Verified: p.Verified, Signature: p.Signature})
			if err != nil {
				return err
			}
			if n == 0 {
				return domain.Conflict("key_changed", "La clave pública de esa persona no coincide con la que fijaste.")
			}
		}
		return nil
	})
}

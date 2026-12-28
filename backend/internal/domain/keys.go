package domain

import (
	"context"
	"encoding/binary"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
)

// Wrap es una EnvironmentKey envuelta para una persona.
type Wrap struct {
	EnvironmentID uuid.UUID `json:"environment_id"`
	UserID        uuid.UUID `json:"user_id"`
	EphemeralKey  []byte    `json:"ephemeral_key"`
	Ciphertext    []byte    `json:"ciphertext"`
	Signature     []byte    `json:"signature"`
}

// RecoveryWrap es la copia de la clave para la recuperación por quórum.
type RecoveryWrap struct {
	RecoveryID   uuid.UUID `json:"recovery_id"`
	EphemeralKey []byte    `json:"ephemeral_key"`
	Ciphertext   []byte    `json:"ciphertext"`
}

// ReencryptedSecret es una versión cifrada con la clave nueva.
type ReencryptedSecret struct {
	ID         uuid.UUID `json:"id"`
	Version    int32     `json:"version"`
	Ciphertext []byte    `json:"ciphertext"`
}

// Rotation es el resultado completo de rotar un entorno en el cliente.
type Rotation struct {
	EnvironmentID uuid.UUID           `json:"environment_id"`
	KeyVersion    int32               `json:"key_version"`
	Secrets       []ReencryptedSecret `json:"secrets"`
	Wraps         []Wrap              `json:"wraps"`
	Recovery      *RecoveryWrap       `json:"recovery_wrap"`
	Tokens        []TokenLink         `json:"tokens"`
	RevokeTokens  []uuid.UUID         `json:"revoke_tokens"`
}

// TokenLink lleva un Service Token de la clave anterior a la nueva.
type TokenLink struct {
	ID           uuid.UUID `json:"id"`
	EphemeralKey []byte    `json:"ephemeral_key"`
	Ciphertext   []byte    `json:"ciphertext"`
}

// TokenKeyMessage es lo que firma quien crea un token para responder de su
// clave pública: sin esa firma, el servidor podría poner la suya.
func TokenKeyMessage(org, project, env uuid.UUID, public []byte, publicID string) []byte {
	b := []byte("zek-v1-token-key\x00")
	for _, id := range []uuid.UUID{org, project, env} {
		b = append(b, id[:]...)
	}
	return append(append(b, public...), publicID...)
}

// WrapAAD es el contexto autenticado de una clave envuelta.
func WrapAAD(org, project, env, user uuid.UUID, version int32) []byte {
	b := []byte("zek-v1-env-wrap\x00")
	for _, id := range []uuid.UUID{org, project, env, user} {
		b = append(b, id[:]...)
	}
	return binary.BigEndian.AppendUint32(b, uint32(version)) // #nosec G115 -- siempre positivo
}

// StoreWrap valida la firma del emisor y guarda la clave envuelta. El servidor
// no puede comprobar el contenido, pero sí que la firma corresponde a quien la
// sube y a la clave pública del destinatario.
func StoreWrap(ctx context.Context, q *db.Queries, org, project uuid.UUID, version int32, signer uuid.UUID, w Wrap) error {
	if len(w.EphemeralKey) != 32 || len(w.Ciphertext) != 60 || len(w.Signature) != 64 {
		return Invalid("La clave envuelta no tiene el formato esperado.")
	}
	from, err := q.GetSigner(ctx, signer)
	if err != nil {
		return err
	}
	to, err := q.GetSigner(ctx, w.UserID)
	if database.IsNotFound(err) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if !auth.Verify(from.SignPublicKey, w.Signature, WrapAAD(org, project, w.EnvironmentID, w.UserID, version), to.EncPublicKey, w.EphemeralKey, w.Ciphertext) {
		return Invalid("La firma de la clave envuelta no es válida.")
	}
	return q.InsertWrap(ctx, db.InsertWrapParams{
		OrgID: org, ProjectID: project, EnvironmentID: w.EnvironmentID, UserID: w.UserID, KeyVersion: version,
		EphemeralKey: w.EphemeralKey, Ciphertext: w.Ciphertext, WrappedBy: signer, Signature: w.Signature,
	})
}

// StoreRecoveryWrap guarda la copia para el quórum si el cliente la envía.
func StoreRecoveryWrap(ctx context.Context, q *db.Queries, org, project, env uuid.UUID, version int32, w *RecoveryWrap) error {
	if w == nil {
		return nil
	}
	r, err := q.GetRecovery(ctx, org)
	if database.IsNotFound(err) || (err == nil && r.ID != w.RecoveryID) {
		return ErrStale
	} else if err != nil {
		return err
	}
	if len(w.EphemeralKey) != 32 || len(w.Ciphertext) != 60 {
		return Invalid("La copia de recuperación no tiene el formato esperado.")
	}
	return q.UpsertRecoveryWrap(ctx, db.UpsertRecoveryWrapParams{
		OrgID: org, RecoveryID: w.RecoveryID, ProjectID: project, EnvironmentID: env, KeyVersion: version,
		EphemeralKey: w.EphemeralKey, Ciphertext: w.Ciphertext,
	})
}

// Rotate sustituye la clave de un entorno de forma atómica: exige que vengan
// re-cifradas todas las versiones de todos los secretos y envuelta la clave
// para exactamente quienes la conservan. Cada Service Token vivo debe venir con
// su enlace o en la lista de los que se anulan; los que creó alguien que pierde
// el acceso se anulan siempre. Devuelve los nombres de los anulados.
func Rotate(ctx context.Context, q *db.Queries, a *Access, r Rotation, removed ...uuid.UUID) ([]string, error) {
	env, err := q.LockEnvironment(ctx, db.LockEnvironmentParams{OrgID: a.OrgID, ProjectID: a.ProjectID, ID: r.EnvironmentID})
	if database.IsNotFound(err) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if _, err := a.RequireRead(ctx, q, env.ID); err != nil {
		return nil, err
	}
	if r.KeyVersion != env.KeyVersion+1 {
		return nil, ErrStale
	}
	holders, err := q.ListEnvWrapUsers(ctx, db.ListEnvWrapUsersParams{OrgID: a.OrgID, EnvironmentID: env.ID})
	if err != nil {
		return nil, err
	}
	want := map[uuid.UUID]bool{}
	for _, h := range holders {
		want[h] = true
	}
	for _, u := range removed {
		delete(want, u)
	}
	for _, w := range r.Wraps {
		if w.EnvironmentID != env.ID || !want[w.UserID] {
			return nil, ErrStale
		}
		delete(want, w.UserID)
	}
	if len(want) != 0 {
		return nil, ErrStale
	}

	total, err := q.CountEnvVersions(ctx, db.CountEnvVersionsParams{OrgID: a.OrgID, EnvironmentID: env.ID})
	if err != nil {
		return nil, err
	}
	if total != int64(len(r.Secrets)) {
		return nil, ErrStale
	}
	for _, s := range r.Secrets {
		if err := CheckCiphertext(s.Ciphertext); err != nil {
			return nil, err
		}
		// Exige key_version = anterior, así que un duplicado cuenta como fallo.
		n, err := q.ReencryptVersion(ctx, db.ReencryptVersionParams{
			KeyVersion: r.KeyVersion, Ciphertext: s.Ciphertext, EnvironmentID: env.ID, OrgID: a.OrgID, SecretID: s.ID, Version: s.Version,
		})
		if err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, ErrStale
		}
	}

	if err := q.DeleteWraps(ctx, db.DeleteWrapsParams{OrgID: a.OrgID, EnvironmentID: env.ID}); err != nil {
		return nil, err
	}
	for _, w := range r.Wraps {
		if err := StoreWrap(ctx, q, a.OrgID, a.ProjectID, r.KeyVersion, a.UserID, w); err != nil {
			return nil, err
		}
	}
	if err := q.DeleteEnvRecoveryWrap(ctx, db.DeleteEnvRecoveryWrapParams{OrgID: a.OrgID, EnvironmentID: env.ID}); err != nil {
		return nil, err
	}
	if err := StoreRecoveryWrap(ctx, q, a.OrgID, a.ProjectID, env.ID, r.KeyVersion, r.Recovery); err != nil {
		return nil, err
	}
	if err := q.SetKeyVersion(ctx, db.SetKeyVersionParams{KeyVersion: r.KeyVersion, OrgID: a.OrgID, ID: env.ID}); err != nil {
		return nil, err
	}
	return rotateTokens(ctx, q, a, r, removed)
}

func rotateTokens(ctx context.Context, q *db.Queries, a *Access, r Rotation, removed []uuid.UUID) ([]string, error) {
	revoked := []string{}
	for _, u := range removed {
		names, err := q.RevokeTokensOf(ctx, db.RevokeTokensOfParams{OrgID: a.OrgID, UserID: u, EnvironmentID: &r.EnvironmentID})
		if err != nil {
			return nil, err
		}
		revoked = append(revoked, names...)
	}
	names, err := q.RevokeTokens(ctx, db.RevokeTokensParams{OrgID: a.OrgID, EnvironmentID: r.EnvironmentID, Ids: r.RevokeTokens})
	if err != nil {
		return nil, err
	}
	revoked = append(revoked, names...)

	links := map[uuid.UUID]TokenLink{}
	for _, l := range r.Tokens {
		if len(l.EphemeralKey) != 32 || len(l.Ciphertext) != 60 {
			return nil, Invalid("El enlace de un Service Token no tiene el formato esperado.")
		}
		links[l.ID] = l
	}
	alive, err := q.ListRotatableTokens(ctx, db.ListRotatableTokensParams{OrgID: a.OrgID, EnvironmentID: r.EnvironmentID})
	if err != nil {
		return nil, err
	}
	for _, t := range alive {
		l, ok := links[t.ID]
		if !ok || t.EncPublicKey == nil {
			return nil, ErrStale // se creó mientras tanto: nadie debe quedarse sin token sin saberlo
		}
		if err := q.AddTokenLink(ctx, db.AddTokenLinkParams{OrgID: a.OrgID, TokenID: t.ID, KeyVersion: r.KeyVersion, EphemeralKey: l.EphemeralKey, Ciphertext: l.Ciphertext}); err != nil {
			return nil, err
		}
	}
	return revoked, nil
}

// CheckCiphertext valida nonce (12) + tag (16) y el tamaño máximo.
func CheckCiphertext(b []byte) error {
	if len(b) < 28 || len(b) > 256*1024 {
		return Invalid("Un secreto cifrado debe ocupar entre 28 bytes y 256 KiB.")
	}
	return nil
}

package domain

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
)

// Acciones registradas en la auditoría.
const (
	ActOrgCreated         = "ORG_CREATED"
	ActOrgUpdated         = "ORG_UPDATED"
	ActOrgDeleted         = "ORG_DELETED"
	ActOrgMemberRole      = "ORG_MEMBER_ROLE_CHANGED"
	ActOrgMemberRemoved   = "ORG_MEMBER_REMOVED"
	ActLogin              = "LOGIN"
	ActLoginFailed        = "LOGIN_FAILED"
	ActLogout             = "LOGOUT"
	ActSessionRevoked     = "SESSION_REVOKED"
	ActAccountRecovered   = "ACCOUNT_RECOVERED"
	ActRecoveryFailed     = "RECOVERY_FAILED"
	ActPasswordChanged    = "PASSWORD_CHANGED"
	ActRecoveryKit        = "RECOVERY_KIT_REGENERATED"
	ActMFAEnabled         = "MFA_ENABLED"
	ActMFADisabled        = "MFA_DISABLED"
	ActProjectCreated     = "PROJECT_CREATED"
	ActProjectUpdated     = "PROJECT_UPDATED"
	ActProjectDeleted     = "PROJECT_DELETED"
	ActEnvCreated         = "ENVIRONMENT_CREATED"
	ActEnvUpdated         = "ENVIRONMENT_UPDATED"
	ActEnvDeleted         = "ENVIRONMENT_DELETED"
	ActSecretRead         = "SECRET_READ"
	ActSecretCreated      = "SECRET_CREATED"
	ActSecretUpdated      = "SECRET_UPDATED"
	ActSecretDeleted      = "SECRET_DELETED"
	ActSecretRestored     = "SECRET_RESTORED"
	ActSecretPurged       = "SECRET_PURGED"
	ActPersonalUpdated    = "PERSONAL_VALUES_UPDATED"
	ActChangeProposed     = "CHANGE_PROPOSED"
	ActChangeApproved     = "CHANGE_APPROVED"
	ActChangeRejected     = "CHANGE_REJECTED"
	ActChangeWithdrawn    = "CHANGE_WITHDRAWN"
	ActInviteCreated      = "INVITATION_CREATED"
	ActInviteRevoked      = "INVITATION_REVOKED"
	ActInviteAccepted     = "INVITATION_ACCEPTED"
	ActMemberAdded        = "MEMBER_ADDED"
	ActMemberUpdated      = "MEMBER_UPDATED"
	ActMemberApproved     = "MEMBER_KEY_APPROVED"
	ActMemberRevoked      = "MEMBER_REVOKED"
	ActKeyRotated         = "KEY_ROTATED"
	ActTokenCreated       = "TOKEN_CREATED"
	ActTokenRevoked       = "TOKEN_REVOKED"
	ActAuditExported      = "AUDIT_EXPORTED"
	ActQuorumCreated      = "QUORUM_CREATED"
	ActQuorumDeleted      = "QUORUM_DELETED"
	ActQuorumExtended     = "QUORUM_COVERAGE_EXTENDED"
	ActQuorumRequested    = "QUORUM_RECOVERY_REQUESTED"
	ActQuorumApproved     = "QUORUM_RECOVERY_APPROVED"
	ActQuorumClosed       = "QUORUM_RECOVERY_CLOSED"
	ActQuorumMaterialRead = "QUORUM_MATERIAL_READ"
)

// Actor identifica a quien hace la petición.
type Actor struct {
	Type      string // user, token o system
	ID        uuid.UUID
	Name      string
	Source    string // web, cli, token o system
	IP        string
	UserAgent string
}

// Event es una entrada de auditoría todavía sin encadenar.
type Event struct {
	Action        string
	ResourceType  string
	ResourceID    string
	ProjectID     *uuid.UUID
	EnvironmentID *uuid.UUID
	Metadata      map[string]any
}

// GenesisHash es el H_0 de la cadena de cada organización.
func GenesisHash(org uuid.UUID) []byte {
	h := sha256.Sum256(append([]byte("zek-v1-audit-genesis\x00"), org[:]...))
	return h[:]
}

// chainHash calcula H_i. Cada campo va precedido de su longitud, de modo que
// mover un byte de un campo a otro también cambia el hash.
func chainHash(l *db.AuditLog) []byte {
	h := sha256.New()
	put := func(b []byte) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(b)))
		h.Write(n[:])
		h.Write(b)
	}
	id := func(u *uuid.UUID) []byte {
		if u == nil {
			return nil
		}
		return u[:]
	}
	var seq [8]byte
	binary.BigEndian.PutUint64(seq[:], uint64(l.Seq)) // #nosec G115 -- seq siempre es positivo
	put(l.PrevHash)
	put(seq[:])
	put(l.ID[:])
	put(l.OrgID[:])
	put([]byte(l.CreatedAt.UTC().Format(time.RFC3339Nano)))
	put([]byte(l.ActorType))
	put(id(l.ActorID))
	put([]byte(l.ActorName))
	put([]byte(l.Action))
	put([]byte(l.ResourceType))
	put([]byte(l.ResourceID))
	put(id(l.ProjectID))
	put(id(l.EnvironmentID))
	put([]byte(l.Ip))
	put([]byte(l.Source))
	put([]byte(l.UserAgent))
	put(l.Metadata)
	return h.Sum(nil)
}

// Record añade un evento a la cadena de la organización dentro de la misma
// transacción que el cambio: o quedan los dos, o ninguno. Debe ser lo último
// que se bloquee, porque serializa las escrituras de la organización.
func Record(ctx context.Context, q *db.Queries, org uuid.UUID, a Actor, e Event) error {
	head, err := q.LockAuditHead(ctx, org)
	if database.IsNotFound(err) {
		if err = q.InitAuditHead(ctx, db.InitAuditHeadParams{OrgID: org, Hash: GenesisHash(org)}); err == nil {
			head, err = q.LockAuditHead(ctx, org)
		}
	}
	if err != nil {
		return err
	}
	if e.Metadata == nil {
		e.Metadata = map[string]any{}
	}
	meta, err := json.Marshal(e.Metadata)
	if err != nil {
		return err
	}
	l := &db.AuditLog{
		ID: uuid.Must(uuid.NewV7()), OrgID: org, Seq: head.Seq + 1,
		CreatedAt: time.Now().UTC().Truncate(time.Microsecond), // precisión de PostgreSQL
		ActorType: a.Type, ActorName: a.Name, Action: e.Action,
		ResourceType: e.ResourceType, ResourceID: e.ResourceID, ProjectID: e.ProjectID, EnvironmentID: e.EnvironmentID,
		Ip: a.IP, Source: a.Source, UserAgent: a.UserAgent, Metadata: meta, PrevHash: head.Hash,
	}
	if a.ID != uuid.Nil {
		l.ActorID = &a.ID
	}
	l.Hash = chainHash(l)
	if err := q.InsertAudit(ctx, db.InsertAuditParams(*l)); err != nil {
		return err
	}
	return q.AdvanceAuditHead(ctx, db.AdvanceAuditHeadParams{OrgID: org, Seq: l.Seq, Hash: l.Hash})
}

// ChainReport resume la verificación de una cadena.
type ChainReport struct {
	OrgID   uuid.UUID
	Entries int64
	Head    []byte
	Problem string // vacío si la cadena es íntegra
}

// VerifyChain recorre toda la cadena de una organización. Necesita una foto
// fija (Store.Snapshot): si no, una entrada nueva parecería una manipulación.
func VerifyChain(ctx context.Context, q *db.Queries, org uuid.UUID) (*ChainReport, error) {
	r := &ChainReport{OrgID: org, Head: GenesisHash(org)}
	for {
		rows, err := q.AuditChain(ctx, db.AuditChainParams{OrgID: org, AfterSeq: r.Entries})
		if err != nil {
			return nil, err
		}
		for i := range rows {
			l := &rows[i]
			switch {
			case l.Seq != r.Entries+1:
				r.Problem = fmt.Sprintf("falta la entrada %d", r.Entries+1)
			case subtle.ConstantTimeCompare(l.PrevHash, r.Head) != 1:
				r.Problem = fmt.Sprintf("la entrada %d no enlaza con la anterior", l.Seq)
			case subtle.ConstantTimeCompare(l.Hash, chainHash(l)) != 1:
				r.Problem = fmt.Sprintf("la entrada %d fue modificada", l.Seq)
			}
			if r.Problem != "" {
				return r, nil
			}
			r.Entries, r.Head = l.Seq, l.Hash
		}
		if len(rows) == 0 {
			break
		}
	}
	head, err := q.GetAuditHead(ctx, org)
	if database.IsNotFound(err) {
		r.Problem = "falta la cabecera de la cadena"
	} else if err != nil {
		return nil, err
	} else if head.Seq != r.Entries || subtle.ConstantTimeCompare(head.Hash, r.Head) != 1 {
		r.Problem = fmt.Sprintf("la cabecera dice %d entradas y hay %d: se borró el final", head.Seq, r.Entries)
	}
	return r, nil
}

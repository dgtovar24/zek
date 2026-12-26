package http

import (
	"encoding/binary"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

// Recuperación corporativa por quórum. La clave privada de recuperación se
// genera en el navegador, se divide con Shamir y desaparece: el servidor solo
// guarda fragmentos cifrados para cada custodio.

type sealedShare struct {
	CustodianID  uuid.UUID `json:"custodian_id"`
	EphemeralKey []byte    `json:"ephemeral_key"`
	Ciphertext   []byte    `json:"ciphertext"`
}

type quorumWrap struct {
	domain.RecoveryWrap
	ProjectID     uuid.UUID `json:"project_id"`
	EnvironmentID uuid.UUID `json:"environment_id"`
	KeyVersion    int32     `json:"key_version"`
}

func (s *Server) getQuorum(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := map[string]any{"enabled": false}
	err := s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		rec, err := q.GetRecovery(r.Context(), o.org.ID)
		if database.IsNotFound(err) {
			return nil
		} else if err != nil {
			return err
		}
		by, err := q.GetSigner(r.Context(), rec.CreatedBy)
		if err != nil {
			return err
		}
		cust, err := q.ListCustodians(r.Context(), o.org.ID)
		if err != nil {
			return err
		}
		custodians := []map[string]any{}
		mine := false
		for _, c := range cust {
			custodians = append(custodians, map[string]any{"user_id": c.CustodianID, "username": c.Username, "display_name": c.DisplayName})
			mine = mine || c.CustodianID == o.p.user.ID
		}
		reqs, err := q.ListRecoveryRequests(r.Context(), db.ListRecoveryRequestsParams{UserID: o.p.user.ID, OrgID: o.org.ID})
		if err != nil {
			return err
		}
		requests := []map[string]any{}
		for _, x := range reqs {
			requests = append(requests, map[string]any{"id": x.ID, "user_id": x.RequestedBy, "username": x.Username, "display_name": x.DisplayName, "reason": x.Reason, "created_at": x.CreatedAt,
				"approvals": x.Approvals, "approved_by_me": x.ApprovedByMe, "enc_public_key": x.EncPublicKey, "sign_public_key": x.SignPublicKey, "identity_signature": x.IdentitySignature})
		}
		gaps, err := q.ListUncoveredEnvironments(r.Context(), db.ListUncoveredEnvironmentsParams{UserID: o.p.user.ID, OrgID: o.org.ID})
		if err != nil {
			return err
		}
		uncovered := []map[string]any{}
		for _, e := range gaps {
			uncovered = append(uncovered, map[string]any{"environment_id": e.ID, "project_id": e.ProjectID, "key_version": e.KeyVersion})
		}
		out = map[string]any{"enabled": true, "id": rec.ID, "public_key": rec.PublicKey, "threshold": rec.Threshold, "shares": rec.Shares, "signature": rec.Signature, "created_at": rec.CreatedAt,
			"created_by": map[string]any{"id": by.ID, "username": by.Username, "enc_public_key": by.EncPublicKey, "sign_public_key": by.SignPublicKey},
			"custodians": custodians, "is_custodian": mine, "requests": requests, "uncovered": uncovered}
		return nil
	})
	return out, err
}

func (s *Server) createQuorum(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		ID        uuid.UUID     `json:"id"`
		PublicKey []byte        `json:"public_key"`
		Threshold int32         `json:"threshold"`
		Signature []byte        `json:"signature"`
		Shares    []sealedShare `json:"shares"`
		Wraps     []quorumWrap  `json:"wraps"`
	}](r)
	if err != nil {
		return nil, err
	}
	n := int32(len(in.Shares)) // #nosec G115 -- limitado por el tamaño del cuerpo
	if err := newID(in.ID); err != nil {
		return nil, err
	}
	if len(in.PublicKey) != 32 || in.Threshold < 2 || n < in.Threshold || n > 10 {
		return nil, domain.Invalid("Se necesitan entre 2 y 10 custodios y un umbral que no los supere.")
	}
	return nil, s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := o.requireAdmin(); err != nil {
			return err
		}
		if !auth.Verify(o.p.user.SignPublicKey, in.Signature, []byte("zek-v1-org-recovery\x00"), o.org.ID[:], in.ID[:], in.PublicKey, binary.BigEndian.AppendUint32(nil, uint32(in.Threshold))) { // #nosec G115
			return domain.Invalid("La firma de la clave de recuperación no es válida.")
		}
		err := q.CreateRecovery(r.Context(), db.CreateRecoveryParams{OrgID: o.org.ID, ID: in.ID, PublicKey: in.PublicKey, Threshold: in.Threshold, Shares: n, CreatedBy: o.p.user.ID, Signature: in.Signature})
		if database.IsUnique(err) {
			return domain.Conflict("exists", "La recuperación por quórum ya está activa.")
		} else if err != nil {
			return err
		}
		ids := []uuid.UUID{}
		for _, x := range in.Shares {
			if err := checkShare(x.EphemeralKey, x.Ciphertext); err != nil {
				return err
			}
			if _, err := q.GetOrgMember(r.Context(), db.GetOrgMemberParams{OrgID: o.org.ID, UserID: x.CustodianID}); err != nil {
				return err
			}
			if err := q.AddRecoveryShare(r.Context(), db.AddRecoveryShareParams{OrgID: o.org.ID, RecoveryID: in.ID, CustodianID: x.CustodianID, EphemeralKey: x.EphemeralKey, Ciphertext: x.Ciphertext}); err != nil {
				return uniqueID(err)
			}
			ids = append(ids, x.CustodianID)
		}
		if err := storeQuorumWraps(r, q, o, in.Wraps); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActQuorumCreated, ResourceType: "recovery", ResourceID: in.ID.String(), Metadata: map[string]any{"threshold": in.Threshold, "custodians": ids}})
	})
}

func checkShare(eph, ct []byte) error {
	if len(eph) != 32 || len(ct) < 28 || len(ct) > 256 {
		return domain.Invalid("El fragmento no tiene el formato esperado.")
	}
	return nil
}

func storeQuorumWraps(r *http.Request, q *db.Queries, o *orgCtx, wraps []quorumWrap) error {
	for _, w := range wraps {
		a, err := domain.ProjectAccess(r.Context(), q, o.org.ID, w.ProjectID, o.p.user.ID, o.role)
		if err != nil {
			return err
		}
		e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: o.org.ID, ProjectID: w.ProjectID, ID: w.EnvironmentID})
		if err != nil {
			return err
		}
		if _, err := a.RequireRead(r.Context(), q, e.ID); err != nil {
			return err
		}
		if e.KeyVersion != w.KeyVersion {
			return domain.ErrStale
		}
		if err := domain.StoreRecoveryWrap(r.Context(), q, o.org.ID, w.ProjectID, w.EnvironmentID, w.KeyVersion, &w.RecoveryWrap); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) addQuorumWraps(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Wraps []quorumWrap `json:"wraps"`
	}](r)
	if err != nil {
		return nil, err
	}
	return nil, s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := storeQuorumWraps(r, q, o, in.Wraps); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActQuorumExtended, ResourceType: "organization", ResourceID: o.org.ID.String(), Metadata: map[string]any{"environments": len(in.Wraps)}})
	})
}

func (s *Server) deleteQuorum(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		AuthSecret []byte `json:"auth_secret"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := orgFrom(r).requireAdmin(); err != nil {
		return nil, err
	}
	if err := s.reauth(r, in.AuthSecret); err != nil {
		return nil, err
	}
	return nil, s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		n, err := q.DeleteRecovery(r.Context(), o.org.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActQuorumDeleted, ResourceType: "organization", ResourceID: o.org.ID.String()})
	})
}

func (s *Server) myQuorumShare(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out map[string]any
	err := s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		x, err := q.GetMyShare(r.Context(), db.GetMyShareParams{OrgID: o.org.ID, CustodianID: o.p.user.ID})
		out = map[string]any{"recovery_id": x.RecoveryID, "ephemeral_key": x.EphemeralKey, "ciphertext": x.Ciphertext}
		return err
	})
	return out, err
}

func (s *Server) createQuorumRequest(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Reason string `json:"reason"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := text("Motivo", in.Reason, 1, 512); err != nil {
		return nil, err
	}
	id := uuid.Must(uuid.NewV7())
	err = s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := o.requireAdmin(); err != nil {
			return err
		}
		rec, err := q.GetRecovery(r.Context(), o.org.ID)
		if err != nil {
			return err
		}
		if err := q.CreateRecoveryRequest(r.Context(), db.CreateRecoveryRequestParams{ID: id, OrgID: o.org.ID, RecoveryID: rec.ID, RequestedBy: o.p.user.ID, Reason: strings.TrimSpace(in.Reason)}); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActQuorumRequested, ResourceType: "recovery_request", ResourceID: id.String(), Metadata: map[string]any{"reason": in.Reason}})
	})
	return map[string]any{"id": id}, err
}

func (s *Server) requestTx(r *http.Request, fn func(q *db.Queries, o *orgCtx, req *db.OrgRecoveryRequest) error) error {
	id, err := pathID(r, "requestID")
	if err != nil {
		return err
	}
	return s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		req, err := q.GetRecoveryRequest(r.Context(), db.GetRecoveryRequestParams{OrgID: o.org.ID, ID: id})
		if err != nil {
			return err
		}
		return fn(q, o, &req)
	})
}

func (s *Server) approveQuorumRequest(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		EphemeralKey []byte `json:"ephemeral_key"`
		Ciphertext   []byte `json:"ciphertext"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := checkShare(in.EphemeralKey, in.Ciphertext); err != nil {
		return nil, err
	}
	return nil, s.requestTx(r, func(q *db.Queries, o *orgCtx, req *db.OrgRecoveryRequest) error {
		if _, err := q.GetMyShare(r.Context(), db.GetMyShareParams{OrgID: o.org.ID, CustodianID: o.p.user.ID}); err != nil {
			return err
		}
		n, err := q.AddRecoveryApproval(r.Context(), db.AddRecoveryApprovalParams{OrgID: o.org.ID, RequestID: req.ID, CustodianID: o.p.user.ID, EphemeralKey: in.EphemeralKey, Ciphertext: in.Ciphertext})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.Conflict("already_approved", "Ya entregaste tu fragmento.")
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActQuorumApproved, ResourceType: "recovery_request", ResourceID: req.ID.String()})
	})
}

func (s *Server) quorumMaterial(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out map[string]any
	err := s.requestTx(r, func(q *db.Queries, o *orgCtx, req *db.OrgRecoveryRequest) error {
		if req.RequestedBy != o.p.user.ID {
			return domain.ErrForbidden
		}
		rec, err := q.GetRecovery(r.Context(), o.org.ID)
		if err != nil {
			return err
		}
		approvals, err := q.ListRecoveryApprovals(r.Context(), db.ListRecoveryApprovalsParams{OrgID: o.org.ID, RequestID: req.ID})
		if err != nil {
			return err
		}
		if len(approvals) < int(rec.Threshold) {
			return domain.Conflict("no_quorum", "Todavía faltan custodios por aprobar.")
		}
		wraps, err := q.ListRecoveryWraps(r.Context(), o.org.ID)
		if err != nil {
			return err
		}
		shares, keys := []map[string]any{}, []map[string]any{}
		for _, a := range approvals {
			shares = append(shares, map[string]any{"custodian_id": a.CustodianID, "ephemeral_key": a.EphemeralKey, "ciphertext": a.Ciphertext})
		}
		for _, w := range wraps {
			keys = append(keys, map[string]any{"project_id": w.ProjectID, "project_name": w.ProjectName, "environment_id": w.EnvironmentID, "environment_name": w.EnvironmentName,
				"key_version": w.KeyVersion, "ephemeral_key": w.EphemeralKey, "ciphertext": w.Ciphertext})
		}
		out = map[string]any{"recovery_id": rec.ID, "public_key": rec.PublicKey, "shares": shares, "wraps": keys}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActQuorumMaterialRead, ResourceType: "recovery_request", ResourceID: req.ID.String(), Metadata: map[string]any{"environments": len(keys)}})
	})
	return out, err
}

// completeQuorumRequest da a quien recuperó acceso normal a los entornos: lo
// añade como administrador de cada proyecto y guarda sus claves envueltas.
func (s *Server) completeQuorumRequest(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Wraps []struct {
			domain.Wrap
			ProjectID  uuid.UUID `json:"project_id"`
			KeyVersion int32     `json:"key_version"`
		} `json:"wraps"`
	}](r)
	if err != nil {
		return nil, err
	}
	return nil, s.requestTx(r, func(q *db.Queries, o *orgCtx, req *db.OrgRecoveryRequest) error {
		if req.RequestedBy != o.p.user.ID {
			return domain.ErrForbidden
		}
		if err := o.requireAdmin(); err != nil {
			return err
		}
		rec, err := q.GetRecovery(r.Context(), o.org.ID)
		if err != nil {
			return err
		}
		approvals, err := q.ListRecoveryApprovals(r.Context(), db.ListRecoveryApprovalsParams{OrgID: o.org.ID, RequestID: req.ID})
		if err != nil {
			return err
		}
		if len(approvals) < int(rec.Threshold) {
			return domain.ErrForbidden
		}
		for _, w := range in.Wraps {
			if w.UserID != o.p.user.ID {
				return domain.ErrForbidden
			}
			if _, err := q.AddProjectMember(r.Context(), db.AddProjectMemberParams{OrgID: o.org.ID, ProjectID: w.ProjectID, UserID: o.p.user.ID, Role: domain.RoleAdmin}); err != nil {
				return err
			}
			if _, err := q.SetProjectRole(r.Context(), db.SetProjectRoleParams{Role: domain.RoleAdmin, OrgID: o.org.ID, ProjectID: w.ProjectID, UserID: o.p.user.ID}); err != nil {
				return err
			}
			e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: o.org.ID, ProjectID: w.ProjectID, ID: w.EnvironmentID})
			if err != nil {
				return err
			}
			if e.KeyVersion != w.KeyVersion {
				return domain.ErrStale
			}
			if err := domain.StoreWrap(r.Context(), q, o.org.ID, w.ProjectID, w.KeyVersion, o.p.user.ID, w.Wrap); err != nil {
				return err
			}
		}
		return s.closeRequest(r, q, o, req, "completed")
	})
}

func (s *Server) closeRequest(r *http.Request, q *db.Queries, o *orgCtx, req *db.OrgRecoveryRequest, reason string) error {
	if _, err := q.CloseRecoveryRequest(r.Context(), db.CloseRecoveryRequestParams{OrgID: o.org.ID, ID: req.ID}); err != nil {
		return err
	}
	return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActQuorumClosed, ResourceType: "recovery_request", ResourceID: req.ID.String(), Metadata: map[string]any{"result": reason}})
}

func (s *Server) closeQuorumRequest(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, s.requestTx(r, func(q *db.Queries, o *orgCtx, req *db.OrgRecoveryRequest) error {
		if req.RequestedBy != o.p.user.ID {
			if err := o.requireAdmin(); err != nil {
				return err
			}
		}
		return s.closeRequest(r, q, o, req, "cancelled")
	})
}

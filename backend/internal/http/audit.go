package http

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

func auditFilter(q url.Values) (db.ListAuditParams, error) {
	p := db.ListAuditParams{RowLimit: 50}
	bad := domain.Invalid("Filtro no válido.")
	for name, dst := range map[string]**uuid.UUID{"project_id": &p.ProjectID, "environment_id": &p.EnvironmentID, "actor_id": &p.ActorID} {
		if v := q.Get(name); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				return p, bad
			}
			*dst = &id
		}
	}
	for name, dst := range map[string]**time.Time{"since": &p.Since, "until": &p.Until} {
		if v := q.Get(name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return p, bad
			}
			*dst = &t
		}
	}
	if v := q.Get("action"); v != "" {
		p.Action = &v
	}
	if v := q.Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return p, bad
		}
		p.BeforeSeq = &n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 1 || n > 200 {
			return p, bad
		}
		p.RowLimit = int32(n)
	}
	return p, nil
}

func auditJSON(l *db.AuditLog) map[string]any {
	return map[string]any{"id": l.ID, "seq": l.Seq, "created_at": l.CreatedAt, "actor_type": l.ActorType, "actor_id": l.ActorID, "actor_name": l.ActorName,
		"action": l.Action, "resource_type": l.ResourceType, "resource_id": l.ResourceID, "project_id": l.ProjectID, "environment_id": l.EnvironmentID,
		"ip": l.Ip, "source": l.Source, "user_agent": l.UserAgent, "metadata": json.RawMessage(l.Metadata), "prev_hash": l.PrevHash, "hash": l.Hash}
}

func (s *Server) listAudit(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := auditFilter(r.URL.Query())
	if err != nil {
		return nil, err
	}
	want := int(p.RowLimit)
	p.RowLimit++ // uno de más para saber si hay página siguiente
	events, actors := []map[string]any{}, []map[string]any{}
	more := false
	err = s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := inviteAccess(r, q, o, p.ProjectID); err != nil {
			return err
		}
		p.OrgID = o.org.ID
		rows, err := q.ListAudit(r.Context(), p)
		if err != nil {
			return err
		}
		if more = len(rows) > want; more {
			rows = rows[:want]
		}
		for i := range rows {
			events = append(events, auditJSON(&rows[i]))
		}
		list, err := q.ListAuditActors(r.Context(), db.ListAuditActorsParams{OrgID: o.org.ID, ProjectID: p.ProjectID})
		for _, a := range list {
			actors = append(actors, map[string]any{"id": a.ActorID, "type": a.ActorType, "name": a.ActorName})
		}
		return err
	})
	return map[string]any{"events": events, "actors": actors, "has_more": more}, err
}

const exportMax = 100_000

var errExport = domain.Invalid("Son más de 100 000 eventos. Acota las fechas y exporta por partes.")

func (s *Server) exportAudit(w http.ResponseWriter, r *http.Request) {
	p, err := auditFilter(r.URL.Query())
	format := r.URL.Query().Get("format")
	if err == nil && format != "csv" && format != "json" {
		err = domain.Invalid("Formato no válido.")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p.RowLimit = 1000
	var rows []db.AuditLog
	err = s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := inviteAccess(r, q, o, p.ProjectID); err != nil {
			return err
		}
		p.OrgID = o.org.ID
		for {
			page, err := q.ListAudit(r.Context(), p)
			if err != nil {
				return err
			}
			if rows = append(rows, page...); len(rows) > exportMax {
				return errExport
			}
			if len(page) < int(p.RowLimit) {
				break
			}
			p.BeforeSeq = &page[len(page)-1].Seq
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActAuditExported, ResourceType: "audit", ResourceID: o.org.ID.String(), ProjectID: p.ProjectID, Metadata: map[string]any{"format": format, "count": len(rows)}})
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="zek-auditoria-`+time.Now().UTC().Format("20060102-150405")+"."+format+`"`)
	if format == "json" {
		out := make([]map[string]any, 0, len(rows))
		for i := range rows {
			out = append(out, auditJSON(&rows[i]))
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	c := csv.NewWriter(w)
	_ = c.Write([]string{"seq", "fecha", "tipo_actor", "actor", "accion", "tipo_recurso", "recurso", "proyecto", "entorno", "ip", "origen", "user_agent", "metadatos"})
	id := func(u *uuid.UUID) string {
		if u == nil {
			return ""
		}
		return u.String()
	}
	for _, l := range rows {
		_ = c.Write([]string{strconv.FormatInt(l.Seq, 10), l.CreatedAt.UTC().Format(time.RFC3339Nano), l.ActorType, csvSafe(l.ActorName), l.Action, l.ResourceType, csvSafe(l.ResourceID),
			id(l.ProjectID), id(l.EnvironmentID), l.Ip, l.Source, csvSafe(l.UserAgent), csvSafe(string(l.Metadata))})
	}
	c.Flush()
}

// csvSafe evita que una hoja de cálculo interprete el texto como fórmula.
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

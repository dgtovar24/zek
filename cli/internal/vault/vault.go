// Package vault abre entornos y guarda secretos. Es el espejo de
// frontend/src/api/vault.ts: aquí se comprueba todo lo que entrega el servidor
// antes de usar una clave.
package vault

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/crypto"
	"github.com/dgtovar24/zek/cli/internal/refs"
)

// Trust es la respuesta de la persona ante una huella que ve por primera vez.
type Trust int

// Respuestas posibles.
const (
	Reject Trust = iota
	Seen
	Verified
)

// KeyChangedError indica que la clave de alguien no es la que se fijó.
type KeyChangedError struct{ Username string }

func (e *KeyChangedError) Error() string {
	return fmt.Sprintf("la clave pública de %s ha cambiado. Puede que alguien haya manipulado el servidor: no se ha usado ninguna clave", e.Username)
}

// Vault es la bóveda de una persona, ya abierta.
type Vault struct {
	Me    client.Me
	api   *client.Client
	id    *crypto.Identity
	pins  map[uuid.UUID][]byte
	Ask   func(username, fingerprint string) (Trust, error)
	Guard Guard
}

// Guard recuerda la versión más alta vista de cada clave y secreto. Devuelve
// error si el servidor retrocede a una anterior.
type Guard interface {
	Check(versions map[uuid.UUID]uint32) error
}

// Unlock pide la cuenta al servidor y descifra las claves privadas.
func Unlock(ctx context.Context, api *client.Client, masterKey []byte, username string) (*Vault, error) {
	v := &Vault{api: api}
	if err := api.Do(ctx, http.MethodGet, "/me", nil, &v.Me); err != nil {
		return nil, err
	}
	if v.Me.Username != username {
		return nil, crypto.ErrIntegrity
	}
	id, err := crypto.OpenIdentity(masterKey, v.Me.WrappedKeys, username)
	if err != nil {
		return nil, fmt.Errorf("no se pueden abrir tus claves. Si cambiaste la contraseña, vuelve a iniciar sesión (%w)", err)
	}
	if own := id.Public(); !bytes.Equal(own.Enc, v.Me.EncPublicKey) || !bytes.Equal(own.Sign, v.Me.SignPublicKey) {
		return nil, &KeyChangedError{username}
	}
	v.id = id
	return v, nil
}

// Fingerprint es la huella propia.
func (v *Vault) Fingerprint() string { return crypto.Fingerprint(v.id.Public(), v.Me.Username) }

func (v *Vault) loadPins(ctx context.Context) error {
	if v.pins != nil {
		return nil
	}
	var list []client.Pin
	if err := v.api.Do(ctx, http.MethodGet, "/me/pins", nil, &list); err != nil {
		return err
	}
	pins := map[uuid.UUID][]byte{}
	own := v.id.Public().Sign
	for _, p := range list {
		if len(p.PublicKeys) != 64 || !crypto.Verify(own, crypto.PinMessage(v.Me.ID, p.SubjectID, crypto.PublicKeys{Enc: p.PublicKeys[:32], Sign: p.PublicKeys[32:]}, p.Verified), p.Signature) {
			return errors.New("alguien alteró tu lista de huellas verificadas")
		}
		pins[p.SubjectID] = p.PublicKeys
	}
	v.pins = pins
	return nil
}

// ensureTrusted compara la clave de quien firma con la que se fijó la primera
// vez. Nadie entra en la lista de confianza sin que la persona lo confirme.
func (v *Vault) ensureTrusted(ctx context.Context, s client.Signer) error {
	keys := crypto.PublicKeys{Enc: s.EncPublicKey, Sign: s.SignPublicKey}
	both := slices.Concat(keys.Enc, keys.Sign)
	changed := &KeyChangedError{client.Clean(s.Username)}
	if s.ID == v.Me.ID {
		if own := v.id.Public(); !bytes.Equal(both, slices.Concat(own.Enc, own.Sign)) {
			return changed
		}
		return nil
	}
	if err := v.loadPins(ctx); err != nil {
		return err
	}
	if pinned, ok := v.pins[s.ID]; ok {
		if !bytes.Equal(pinned, both) {
			return changed
		}
		return nil
	}
	if len(keys.Enc) != crypto.KeySize || len(keys.Sign) != crypto.KeySize {
		return crypto.ErrIntegrity
	}
	answer, err := v.Ask(s.Username, crypto.Fingerprint(keys, s.Username))
	if err != nil {
		return err
	}
	if answer == Reject {
		return fmt.Errorf("no has confirmado la huella de %s: no se ha usado ninguna clave", client.Clean(s.Username))
	}
	pin := client.Pin{SubjectID: s.ID, PublicKeys: both, Verified: answer == Verified}
	pin.Signature = v.id.Sign(crypto.PinMessage(v.Me.ID, s.ID, keys, pin.Verified))
	if err := v.api.Do(ctx, http.MethodPut, "/me/pins", map[string]any{"pins": []client.Pin{pin}}, nil); err != nil {
		return err
	}
	v.pins[s.ID] = both
	return nil
}

// Projects lista los proyectos de una organización.
func (v *Vault) Projects(ctx context.Context, org uuid.UUID) (out []client.ProjectSummary, err error) {
	return out, v.api.Do(ctx, http.MethodGet, fmt.Sprintf("/orgs/%s/projects", org), nil, &out)
}

// Project devuelve un proyecto con sus entornos.
func (v *Vault) Project(ctx context.Context, org, project uuid.UUID) (*client.Project, error) {
	p := new(client.Project)
	return p, v.api.Do(ctx, http.MethodGet, fmt.Sprintf("/orgs/%s/projects/%s", org, project), nil, p)
}

// Env es un entorno abierto. Close borra su clave de la memoria.
type Env struct {
	Project, Slug string
	Protected     bool
	Approval      bool // otra persona tiene que aprobar los cambios
	CanWrite      bool
	Secrets       []Secret          // en orden alfabético
	Personal      map[string]string // solo tras LoadPersonal
	ref           crypto.EnvRef
	key           []byte
	api           *client.Client
	path          string
	owner         *Vault // nil con un Service Token
	personal      uint32 // versión de los valores personales
}

// Secret es un secreto descifrado.
type Secret struct {
	crypto.Secret
	ID        uuid.UUID
	Version   uint32
	Author    string
	UpdatedAt time.Time
}

// Close borra la clave del entorno.
func (e *Env) Close() { clear(e.key) }

// Open descifra un entorno con la identidad de la persona.
func (v *Vault) Open(ctx context.Context, org uuid.UUID, p *client.Project, slug string) (*Env, error) {
	i := slices.IndexFunc(p.Environments, func(e client.Environment) bool { return e.Slug == slug })
	if i < 0 {
		names := make([]string, len(p.Environments))
		for i, e := range p.Environments {
			names[i] = client.Clean(e.Slug)
		}
		return nil, fmt.Errorf("el entorno «%s» no existe en %s o no tienes acceso. Disponibles: %v", slug, client.Clean(p.Name), names)
	}
	info := p.Environments[i]
	path := fmt.Sprintf("/orgs/%s/projects/%s/environments/%s", org, p.ID, info.ID)
	var in client.Secrets
	if err := v.api.Do(ctx, http.MethodGet, path+"/secrets", nil, &in); err != nil {
		return nil, err
	}
	if in.Wrap.KeyVersion != in.KeyVersion {
		return nil, crypto.ErrIntegrity
	}
	if err := v.ensureTrusted(ctx, in.Wrap.Signer); err != nil {
		return nil, err
	}
	ref := crypto.EnvRef{Org: org, Project: p.ID, Env: info.ID, KeyVersion: in.KeyVersion}
	key, err := v.id.UnwrapEnvKey(&crypto.Envelope{EphemeralKey: in.Wrap.EphemeralKey, Ciphertext: in.Wrap.Ciphertext}, in.Wrap.Signature, in.Wrap.Signer.SignPublicKey, ref, v.Me.ID)
	if err != nil {
		return nil, err
	}
	e := &Env{Project: client.Clean(p.Name), Slug: info.Slug, Protected: info.Protected, Approval: info.Approval, CanWrite: info.CanWrite, ref: ref, key: key, api: v.api, path: path, owner: v}
	if err := e.open(in.Secrets); err != nil {
		e.Close()
		return nil, err
	}
	if v.Guard != nil {
		seen := map[uuid.UUID]uint32{info.ID: in.KeyVersion}
		for _, s := range in.Secrets {
			seen[s.ID] = s.Version
		}
		if err := v.Guard.Check(seen); err != nil {
			e.Close()
			return nil, err
		}
	}
	return e, nil
}

// OpenToken descifra el entorno de un Service Token. La wrap_key no sale de
// aquí: api solo lleva la parte del token que se envía.
func OpenToken(ctx context.Context, api *client.Client, t *crypto.Token) (*Env, error) {
	var in client.TokenEnvironment
	if err := api.Do(ctx, http.MethodGet, "/token/environment", nil, &in); err != nil {
		return nil, err
	}
	ref := crypto.EnvRef{Org: in.OrgID, Project: in.ProjectID, Env: in.EnvironmentID, KeyVersion: in.WrapVersion}
	key, err := t.OpenEnvKey(in.WrappedKey, ref)
	if err != nil {
		return nil, err
	}
	// Cada rotación dejó un enlace que solo se abre con la clave anterior.
	for _, l := range in.KeyLinks {
		ref.KeyVersion++
		if l.KeyVersion != ref.KeyVersion {
			return nil, crypto.ErrIntegrity
		}
		next, err := t.OpenLink(&crypto.Envelope{EphemeralKey: l.EphemeralKey, Ciphertext: l.Ciphertext}, key, ref)
		clear(key)
		if err != nil {
			return nil, err
		}
		key = next
	}
	if ref.KeyVersion != in.KeyVersion || len(key) != crypto.KeySize {
		return nil, crypto.ErrIntegrity
	}
	e := &Env{Project: client.Clean(in.ProjectName), Slug: in.Slug, Protected: in.Protected, Approval: in.Approval, CanWrite: in.CanWrite, ref: ref, key: key, api: api, path: "/token"}
	if err := e.open(in.Secrets); err != nil {
		e.Close()
		return nil, err
	}
	return e, nil
}

func (e *Env) open(in []client.Secret) error {
	bad := 0
	for _, s := range in {
		d, err := e.ref.OpenSecret(e.key, s.Ciphertext, s.ID, s.Version)
		if err != nil {
			bad++
			continue
		}
		e.Secrets = append(e.Secrets, Secret{Secret: *d, ID: s.ID, Version: s.Version, Author: client.Clean(s.Author), UpdatedAt: s.UpdatedAt})
	}
	if bad > 0 {
		return fmt.Errorf("%d de %d secretos de «%s» no superan la comprobación de integridad. Ábrelo en la web para ver cuáles", bad, len(in), e.Slug)
	}
	// Si dos personas crearon a la vez la misma clave, gana la última creada.
	slices.SortFunc(e.Secrets, func(a, b Secret) int {
		return cmp.Or(cmp.Compare(a.Key, b.Key), bytes.Compare(a.ID[:], b.ID[:]))
	})
	return nil
}

// Find busca un secreto por su nombre.
func (e *Env) Find(key string) *Secret {
	for i := len(e.Secrets) - 1; i >= 0; i-- {
		if e.Secrets[i].Key == key {
			return &e.Secrets[i]
		}
	}
	return nil
}

// Change es un valor nuevo para una clave, o su borrado si Delete es cierto.
type Change struct {
	Key, Value string
	RenewAt    *string // nil no la cambia
	Delete     bool
}

// Plan resume lo que haría Apply.
type Plan struct {
	Create, Update, Delete, Restore []string
	batch                           client.Batch
}

// Empty indica que no hay nada que cambiar.
func (p *Plan) Empty() bool { return p.Count() == 0 }

// Count es cuántos secretos cambian.
func (p *Plan) Count() int {
	return len(p.Create) + len(p.Update) + len(p.Delete) + len(p.Restore)
}

// Plan cifra los cambios. Conserva etiquetas y comentario de lo que ya existe y
// omite lo que no cambia.
func (e *Env) Plan(changes []Change) (*Plan, error) {
	p := &Plan{batch: client.Batch{KeyVersion: e.ref.KeyVersion, Create: []client.Sealed{}, Update: []client.Sealed{}, Delete: []uuid.UUID{}}}
	for _, c := range changes {
		now := e.Find(c.Key)
		switch {
		case c.Delete && now == nil:
			return nil, fmt.Errorf("«%s» no existe en %s", c.Key, e.Slug)
		case c.Delete:
			for _, s := range e.Secrets {
				if s.Key == c.Key {
					p.batch.Delete = append(p.batch.Delete, s.ID)
				}
			}
			p.Delete = append(p.Delete, c.Key)
		case now == nil:
			id, err := uuid.NewV7()
			if err != nil {
				return nil, err
			}
			s := crypto.Secret{Key: c.Key, Value: c.Value}
			if c.RenewAt != nil {
				s.RenewAt = *c.RenewAt
			}
			ct, err := e.ref.SealSecret(e.key, id, 1, s)
			if err != nil {
				return nil, err
			}
			p.batch.Create = append(p.batch.Create, client.Sealed{ID: id, Ciphertext: ct})
			p.Create = append(p.Create, c.Key)
		case now.Value != c.Value || c.RenewAt != nil && now.RenewAt != *c.RenewAt:
			next := now.Secret
			next.Value = c.Value
			if c.RenewAt != nil {
				next.RenewAt = *c.RenewAt
			}
			ct, err := e.ref.SealSecret(e.key, now.ID, now.Version+1, next)
			if err != nil {
				return nil, err
			}
			p.batch.Update = append(p.batch.Update, client.Sealed{ID: now.ID, Version: now.Version + 1, Ciphertext: ct})
			p.Update = append(p.Update, c.Key)
		}
	}
	return p, nil
}

// Apply envía el plan en una sola operación atómica. confirm es el nombre del
// entorno si está protegido.
func (e *Env) Apply(ctx context.Context, p *Plan, confirm string) error {
	p.batch.Confirm = confirm
	return e.api.Do(ctx, http.MethodPost, e.path+"/secrets", &p.batch, nil)
}

// CanPropose indica si se pueden enviar propuestas: hace falta ser una persona.
func (e *Env) CanPropose() bool { return e.owner != nil }

// Propose envía el plan para que lo apruebe otra persona.
func (e *Env) Propose(ctx context.Context, p *Plan, note string) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	in := client.Proposal{ID: id, Batch: &p.batch}
	if note != "" {
		in.Note = e.ref.SealNote(e.key, id, note)
	}
	return e.api.Do(ctx, http.MethodPost, e.path+"/changes", &in, nil)
}

// ErrOnlyPeople indica que la operación no está disponible con un Service Token.
var ErrOnlyPeople = errors.New("un Service Token no puede hacer esto: inicia sesión con zek login")

// Trashed es un secreto borrado que aún se puede restaurar.
type Trashed struct {
	Secret
	DeletedAt, PurgeAt time.Time
	DeletedBy          string
}

// Trash abre la papelera del entorno, con lo último que se borró primero.
func (e *Env) Trash(ctx context.Context) ([]Trashed, error) {
	if e.owner == nil {
		return nil, ErrOnlyPeople
	}
	var in []client.Trashed
	if err := e.api.Do(ctx, http.MethodGet, e.path+"/trash", nil, &in); err != nil {
		return nil, err
	}
	out := make([]Trashed, len(in))
	for i, s := range in {
		d, err := e.ref.OpenSecret(e.key, s.Ciphertext, s.ID, s.Version)
		if err != nil {
			return nil, err
		}
		out[i] = Trashed{Secret{Secret: *d, ID: s.ID, Version: s.Version}, s.DeletedAt, s.PurgeAt, client.Clean(s.DeletedBy)}
	}
	slices.SortStableFunc(out, func(a, b Trashed) int { return b.DeletedAt.Compare(a.DeletedAt) })
	return out, nil
}

// PlanRestore prepara la vuelta de unos secretos de la papelera. Si un nombre
// se borró varias veces, vuelve el último.
func (e *Env) PlanRestore(trash []Trashed, keys []string) (*Plan, error) {
	p := &Plan{batch: client.Batch{KeyVersion: e.ref.KeyVersion, Create: []client.Sealed{}, Update: []client.Sealed{}, Delete: []uuid.UUID{}}}
	for _, k := range keys {
		if e.Find(k) != nil {
			return nil, fmt.Errorf("«%s» ya existe en %s: bórralo antes de restaurar el anterior", k, e.Slug)
		}
		i := slices.IndexFunc(trash, func(t Trashed) bool { return t.Key == k })
		if i < 0 {
			return nil, fmt.Errorf("«%s» no está en la papelera de %s", k, e.Slug)
		}
		p.Restore = append(p.Restore, k)
		p.batch.Restore = append(p.batch.Restore, trash[i].ID)
	}
	return p, nil
}

// ------------------------------------------------------- Valores personales

// LoadPersonal descarga los valores personales. Con un Service Token no hay.
func (e *Env) LoadPersonal(ctx context.Context) error {
	if e.owner == nil {
		return nil
	}
	var in client.Personal
	if err := e.api.Do(ctx, http.MethodGet, e.path+"/personal", nil, &in); err != nil {
		return err
	}
	e.Personal, e.personal = map[string]string{}, in.Version
	if in.Version > 0 {
		values, err := e.owner.id.OpenPersonal(&crypto.Envelope{EphemeralKey: in.EphemeralKey, Ciphertext: in.Ciphertext}, in.Signature, e.ref, e.owner.Me.ID, in.Version)
		if err != nil {
			return fmt.Errorf("tus valores personales de «%s»: %w", e.Slug, err)
		}
		for k, v := range values {
			e.Personal[k] = v
		}
	}
	if e.owner.Guard == nil {
		return nil
	}
	// También con versión 0: así el servidor no puede hacerlos desaparecer.
	id := uuid.NewSHA1(e.ref.Env, append([]byte("personal"), e.owner.Me.ID[:]...))
	return e.owner.Guard.Check(map[uuid.UUID]uint32{id: in.Version})
}

// SavePersonal guarda e.Personal. Hay que haber llamado antes a LoadPersonal.
func (e *Env) SavePersonal(ctx context.Context) error {
	if e.owner == nil {
		return ErrOnlyPeople
	}
	version := e.personal + 1
	sealed, sig, err := e.owner.id.SealPersonal(e.Personal, e.ref, e.owner.Me.ID, version)
	if err != nil {
		return err
	}
	in := client.Personal{Version: version, EphemeralKey: sealed.EphemeralKey, Ciphertext: sealed.Ciphertext, Signature: sig}
	if err := e.api.Do(ctx, http.MethodPut, e.path+"/personal", &in, nil); err != nil {
		return err
	}
	e.personal = version
	return nil
}

// Raw son los valores tal como se guardaron, con los personales por encima si se
// han cargado.
func (e *Env) Raw() map[string]string {
	out := make(map[string]string, len(e.Secrets)+len(e.Personal))
	for _, s := range e.Secrets { // ordenados: si hay repetidos, gana el último
		out[s.Key] = s.Value
	}
	for k, v := range e.Personal {
		out[k] = v
	}
	return out
}

// Values son los valores listos para usar, con las referencias resueltas.
func (e *Env) Values() (map[string]string, error) { return refs.All(e.Raw()) }

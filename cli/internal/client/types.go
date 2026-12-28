package client

import (
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/cli/internal/crypto"
)

// Prelogin son los parámetros para derivar las claves de una cuenta.
type Prelogin struct {
	ClientSalt []byte     `json:"client_salt"`
	KDF        crypto.KDF `json:"kdf"`
}

// Login es la respuesta al inicio de sesión, con o sin segundo factor pendiente.
type Login struct {
	Token       string    `json:"token"`
	ExpiresAt   time.Time `json:"expires_at"`
	MFARequired bool      `json:"mfa_required"`
	Methods     []string  `json:"methods"`
	Ticket      string    `json:"ticket"`
}

// Me es la cuenta con la sesión abierta.
type Me struct {
	ID            uuid.UUID `json:"id"`
	Username      string    `json:"username"`
	EncPublicKey  []byte    `json:"enc_public_key"`
	SignPublicKey []byte    `json:"sign_public_key"`
	WrappedKeys   []byte    `json:"wrapped_keys"`
	Orgs          []struct {
		ID      uuid.UUID `json:"id"`
		Name    string    `json:"name"`
		Blocked string    `json:"blocked"`
	} `json:"orgs"`
	Session struct {
		ExpiresAt time.Time `json:"expires_at"`
	} `json:"session"`
}

// Pin es una huella fijada y firmada por su dueño.
type Pin struct {
	SubjectID  uuid.UUID `json:"subject_id"`
	PublicKeys []byte    `json:"public_keys"`
	Verified   bool      `json:"verified"`
	Signature  []byte    `json:"signature"`
}

// ProjectSummary es un proyecto en la lista de la organización.
type ProjectSummary struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// Project es un proyecto con sus entornos.
type Project struct {
	ID           uuid.UUID     `json:"id"`
	Name         string        `json:"name"`
	Environments []Environment `json:"environments"`
}

// Environment es un entorno visible para la persona.
type Environment struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Protected bool      `json:"protected"`
	Approval  bool      `json:"require_approval"`
	HasKey    bool      `json:"has_key"`
	CanWrite  bool      `json:"can_write"`
}

// Signer es quien envolvió una clave.
type Signer struct {
	ID            uuid.UUID `json:"id"`
	Username      string    `json:"username"`
	EncPublicKey  []byte    `json:"enc_public_key"`
	SignPublicKey []byte    `json:"sign_public_key"`
}

// Wrap es la EnvironmentKey envuelta para la persona.
type Wrap struct {
	KeyVersion   uint32 `json:"key_version"`
	EphemeralKey []byte `json:"ephemeral_key"`
	Ciphertext   []byte `json:"ciphertext"`
	Signature    []byte `json:"signature"`
	Signer       Signer `json:"signer"`
}

// Secret es un secreto cifrado.
type Secret struct {
	ID         uuid.UUID `json:"id"`
	Version    uint32    `json:"version"`
	Ciphertext []byte    `json:"ciphertext"`
	Author     string    `json:"author"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Secrets es el contenido cifrado de un entorno.
type Secrets struct {
	KeyVersion uint32   `json:"key_version"`
	Wrap       Wrap     `json:"wrap"`
	Secrets    []Secret `json:"secrets"`
}

// Trashed es un secreto de la papelera.
type Trashed struct {
	ID         uuid.UUID `json:"id"`
	Version    uint32    `json:"version"`
	Ciphertext []byte    `json:"ciphertext"`
	DeletedAt  time.Time `json:"deleted_at"`
	DeletedBy  string    `json:"deleted_by"`
	PurgeAt    time.Time `json:"purge_at"`
}

// Personal son los valores personales, cifrados para su dueño. La versión 0
// indica que no hay.
type Personal struct {
	Version      uint32 `json:"version"`
	EphemeralKey []byte `json:"ephemeral_key"`
	Ciphertext   []byte `json:"ciphertext"`
	Signature    []byte `json:"signature"`
}

// Proposal es un cambio que espera la aprobación de otra persona.
type Proposal struct {
	ID    uuid.UUID `json:"id"`
	Note  []byte    `json:"note,omitempty"`
	Batch *Batch    `json:"batch"`
}

// KeyLink lleva un Service Token de una versión de la clave a la siguiente.
type KeyLink struct {
	KeyVersion   uint32 `json:"key_version"`
	EphemeralKey []byte `json:"ephemeral_key"`
	Ciphertext   []byte `json:"ciphertext"`
}

// TokenEnvironment es lo mismo, visto con un Service Token.
type TokenEnvironment struct {
	OrgID         uuid.UUID `json:"org_id"`
	ProjectID     uuid.UUID `json:"project_id"`
	ProjectName   string    `json:"project_name"`
	EnvironmentID uuid.UUID `json:"environment_id"`
	Slug          string    `json:"environment_slug"`
	Protected     bool      `json:"protected"`
	Approval      bool      `json:"require_approval"`
	CanWrite      bool      `json:"can_write"`
	KeyVersion    uint32    `json:"key_version"`
	WrappedKey    []byte    `json:"wrapped_key"`
	WrapVersion   uint32    `json:"wrap_key_version"` // la de cuando se creó el token
	KeyLinks      []KeyLink `json:"key_links"`        // una por rotación posterior
	Secrets       []Secret  `json:"secrets"`
}

// Batch es un conjunto atómico de cambios, ya cifrados.
type Batch struct {
	KeyVersion uint32      `json:"key_version"`
	Confirm    string      `json:"confirm"`
	Create     []Sealed    `json:"create"`
	Update     []Sealed    `json:"update"`
	Delete     []uuid.UUID `json:"delete"`
	Restore    []uuid.UUID `json:"restore,omitempty"` // de la papelera
}

// Sealed es una versión cifrada de un secreto.
type Sealed struct {
	ID         uuid.UUID `json:"id"`
	Version    uint32    `json:"version,omitempty"`
	Ciphertext []byte    `json:"ciphertext"`
}

// Package crypto es el motor criptográfico de la CLI. Debe producir y aceptar
// exactamente los mismos bytes que frontend/src/crypto: los vectores de
// docs/crypto-vectors/v1.json lo comprueban en ambos lados.
//
// Solo usa primitivas de la biblioteca estándar y golang.org/x/crypto.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

// KeySize es el tamaño de todas las claves simétricas.
const KeySize = 32

const nonceSize = 12

// ErrIntegrity indica que un bloque no supera la autenticación: clave
// equivocada o datos manipulados por el servidor.
var ErrIntegrity = errors.New("fallo de integridad: los datos no son auténticos o la clave no corresponde")

// KDF son los parámetros de Argon2id de una cuenta.
type KDF struct {
	MemoryKiB   uint32 `json:"memory_kib"`
	Iterations  uint32 `json:"iterations"`
	Parallelism uint8  `json:"parallelism"`
}

// Validate impide que un servidor malicioso rebaje el coste para atacar el
// AuthSecret con un diccionario, o lo dispare para bloquear el equipo.
func (k KDF) Validate() error {
	if k.MemoryKiB < 64*1024 || k.MemoryKiB > 1024*1024 || k.Iterations < 3 || k.Iterations > 20 || k.Parallelism < 1 || k.Parallelism > 8 {
		return errors.New("el servidor propone parámetros de Argon2id inseguros")
	}
	return nil
}

// DerivePassword obtiene la MasterKey y el AuthSecret. La MasterKey nunca sale
// del dispositivo.
func DerivePassword(password string, salt []byte, k KDF) (masterKey, authSecret []byte, err error) {
	if err := k.Validate(); err != nil {
		return nil, nil, err
	}
	pw := norm.NFKC.Bytes([]byte(password))
	defer clear(pw)
	seed := argon2.IDKey(pw, salt, k.Iterations, k.MemoryKiB, k.Parallelism, KeySize)
	defer clear(seed)
	return Derive(seed, nil, "zek-v1-master-enc"), Derive(seed, nil, "zek-v1-server-auth"), nil
}

// Derive aplica HKDF-SHA-256 con separación de dominios.
func Derive(ikm, salt []byte, info string) []byte {
	k, err := hkdf.Key(sha256.New, ikm, salt, info, KeySize)
	if err != nil {
		panic(err) // solo si la longitud pedida fuese imposible
	}
	return k
}

func aead(key []byte) cipher.AEAD {
	b, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // la clave siempre mide 32 bytes
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		panic(err)
	}
	return g
}

// Random devuelve n bytes de un CSPRNG.
func Random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // desde Go 1.24 nunca falla
	return b
}

// Seal cifra con AES-256-GCM y un nonce aleatorio: nonce || cifrado || tag.
func Seal(key, plaintext, aad []byte) []byte { return sealWith(key, Random(nonceSize), plaintext, aad) }

func sealWith(key, nonce, plaintext, aad []byte) []byte {
	return aead(key).Seal(append([]byte{}, nonce...), nonce, plaintext, aad)
}

// Open descifra y autentica.
func Open(key, sealed, aad []byte) ([]byte, error) {
	if len(key) != KeySize || len(sealed) < nonceSize+16 {
		return nil, ErrIntegrity
	}
	b, err := aead(key).Open(nil, sealed[:nonceSize], sealed[nonceSize:], aad)
	if err != nil {
		return nil, ErrIntegrity
	}
	return b, nil
}

// Context construye un AAD o mensaje a firmar: dominio, byte 0 y campos.
func Context(domain string, fields ...[]byte) []byte {
	b := append([]byte(domain), 0)
	for _, f := range fields {
		b = append(b, f...)
	}
	return b
}

func u32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

// ---------------------------------------------------------------- Identidad

// Identity es el par de claves de una persona, en claro y solo en memoria.
type Identity struct {
	enc  *ecdh.PrivateKey
	sign ed25519.PrivateKey
}

// PublicKeys son las claves públicas de una persona.
type PublicKeys struct{ Enc, Sign []byte }

// NewIdentity genera un par X25519 + Ed25519.
func NewIdentity() *Identity {
	id, err := parseIdentity(Random(64))
	if err != nil {
		panic(err)
	}
	return id
}

func parseIdentity(raw []byte) (*Identity, error) {
	if len(raw) != 64 {
		return nil, ErrIntegrity
	}
	k, err := ecdh.X25519().NewPrivateKey(raw[:32])
	if err != nil {
		return nil, err
	}
	return &Identity{k, ed25519.NewKeyFromSeed(raw[32:])}, nil
}

// Public devuelve las claves públicas, calculadas a partir de las privadas.
func (id *Identity) Public() PublicKeys {
	return PublicKeys{id.enc.PublicKey().Bytes(), id.sign.Public().(ed25519.PublicKey)}
}

// OpenIdentity descifra las claves privadas con la MasterKey.
func OpenIdentity(masterKey, wrapped []byte, username string) (*Identity, error) {
	raw, err := Open(masterKey, wrapped, Context("zek-v1-user-keys", []byte(username)))
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	return parseIdentity(raw)
}

// SealIdentity cifra las claves privadas con la MasterKey.
func (id *Identity) SealIdentity(masterKey []byte, username string) []byte {
	raw := append(id.enc.Bytes(), id.sign.Seed()...)
	defer clear(raw)
	return Seal(masterKey, raw, Context("zek-v1-user-keys", []byte(username)))
}

// Sign firma un mensaje con Ed25519.
func (id *Identity) Sign(msg []byte) []byte { return ed25519.Sign(id.sign, msg) }

// Verify comprueba una firma Ed25519.
func Verify(pub, msg, sig []byte) bool {
	return len(pub) == ed25519.PublicKeySize && len(sig) == ed25519.SignatureSize && ed25519.Verify(pub, msg, sig)
}

// IdentityMessage es el certificado autofirmado de una cuenta.
func IdentityMessage(p PublicKeys, username string) []byte {
	return Context("zek-v1-identity", p.Enc, p.Sign, []byte(username))
}

// Fingerprint es la huella legible: seis grupos de cinco dígitos.
func Fingerprint(p PublicKeys, username string) string {
	h := sha256.New()
	h.Write(p.Enc)
	h.Write(p.Sign)
	h.Write([]byte(username))
	sum := h.Sum(nil)
	groups := make([]string, 6)
	for i := range groups {
		b := append([]byte{0, 0, 0}, sum[i*5:i*5+5]...)
		groups[i] = fmt.Sprintf("%05d", binary.BigEndian.Uint64(b)%100000)
	}
	return strings.Join(groups, " ")
}

// PinMessage es lo que firma cada persona al fijar la huella de otra.
func PinMessage(owner, subject uuid.UUID, p PublicKeys, verified bool) []byte {
	flag := []byte{0}
	if verified {
		flag[0] = 1
	}
	return Context("zek-v1-pin", owner[:], subject[:], p.Enc, p.Sign, flag)
}

// ----------------------------------------------- Sobres para una clave pública

// Envelope es un bloque cifrado para el dueño de una clave X25519.
type Envelope struct {
	EphemeralKey []byte `json:"ephemeral_key"`
	Ciphertext   []byte `json:"ciphertext"`
}

func envelopeKey(priv *ecdh.PrivateKey, peer, eph, recipient []byte, info string) ([]byte, error) {
	pub, err := ecdh.X25519().NewPublicKey(peer)
	if err != nil {
		return nil, ErrIntegrity
	}
	shared, err := priv.ECDH(pub) // rechaza puntos de orden bajo
	if err != nil {
		return nil, ErrIntegrity
	}
	defer clear(shared)
	return Derive(shared, append(append([]byte{}, eph...), recipient...), info), nil
}

// SealTo cifra para una clave pública con un par efímero (ECIES).
func SealTo(recipient, plaintext []byte, info string, aad []byte) (*Envelope, error) {
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return sealTo(eph, Random(nonceSize), recipient, plaintext, info, aad)
}

func sealTo(eph *ecdh.PrivateKey, nonce, recipient, plaintext []byte, info string, aad []byte) (*Envelope, error) {
	pub := eph.PublicKey().Bytes()
	k, err := envelopeKey(eph, recipient, pub, recipient, info)
	if err != nil {
		return nil, err
	}
	defer clear(k)
	return &Envelope{pub, sealWith(k, nonce, plaintext, aad)}, nil
}

// OpenEnvelope descifra un sobre dirigido a esta identidad.
func (id *Identity) OpenEnvelope(e *Envelope, info string, aad []byte) ([]byte, error) {
	k, err := envelopeKey(id.enc, e.EphemeralKey, e.EphemeralKey, id.enc.PublicKey().Bytes(), info)
	if err != nil {
		return nil, err
	}
	defer clear(k)
	return Open(k, e.Ciphertext, aad)
}

// -------------------------------------------------------- Claves de entorno

// EnvRef identifica un entorno y su versión de clave.
type EnvRef struct {
	Org, Project, Env uuid.UUID
	KeyVersion        uint32
}

const infoKeyWrap = "zek-v1-key-wrap"

func (r EnvRef) wrapAAD(user uuid.UUID) []byte {
	return Context("zek-v1-env-wrap", r.Org[:], r.Project[:], r.Env[:], user[:], u32(r.KeyVersion))
}

func (r EnvRef) wrapMessage(user uuid.UUID, recipient []byte, e *Envelope) []byte {
	return append(r.wrapAAD(user), append(append(append([]byte{}, recipient...), e.EphemeralKey...), e.Ciphertext...)...)
}

// WrapEnvKey envuelve la EnvironmentKey para una persona y firma el resultado.
func (id *Identity) WrapEnvKey(envKey []byte, r EnvRef, user uuid.UUID, recipient []byte) (*Envelope, []byte, error) {
	e, err := SealTo(recipient, envKey, infoKeyWrap, r.wrapAAD(user))
	if err != nil {
		return nil, nil, err
	}
	return e, id.Sign(r.wrapMessage(user, recipient, e)), nil
}

// UnwrapEnvKey comprueba quién firmó el sobre y recupera la EnvironmentKey.
func (id *Identity) UnwrapEnvKey(e *Envelope, sig, signer []byte, r EnvRef, user uuid.UUID) ([]byte, error) {
	if !Verify(signer, r.wrapMessage(user, id.enc.PublicKey().Bytes(), e), sig) {
		return nil, ErrIntegrity
	}
	k, err := id.OpenEnvelope(e, infoKeyWrap, r.wrapAAD(user))
	if err == nil && len(k) != KeySize {
		err = ErrIntegrity
	}
	return k, err
}

// ----------------------------------------------------------------- Secretos

// Secret es el contenido de un secreto. El servidor no ve ninguno de los campos.
type Secret struct {
	Key     string   `json:"key"`
	Value   string   `json:"value"`
	Tags    []string `json:"tags"`
	Comment string   `json:"comment"`
	RenewAt string   `json:"renew_at,omitempty"` // AAAA-MM-DD, o vacío
}

func (r EnvRef) secretAAD(id uuid.UUID, version uint32) []byte {
	return Context("zek-v1-secret", r.Org[:], r.Project[:], r.Env[:], id[:], u32(version), u32(r.KeyVersion))
}

// SealSecret cifra un secreto ligado a su sitio y a su versión.
func (r EnvRef) SealSecret(envKey []byte, id uuid.UUID, version uint32, s Secret) ([]byte, error) {
	if s.Tags == nil {
		s.Tags = []string{}
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	defer clear(b)
	return Seal(envKey, b, r.secretAAD(id, version)), nil
}

// OpenSecret descifra un secreto. Falla si el servidor lo cambió de entorno o
// de versión.
func (r EnvRef) OpenSecret(envKey, sealed []byte, id uuid.UUID, version uint32) (*Secret, error) {
	b, err := Open(envKey, sealed, r.secretAAD(id, version))
	if err != nil {
		return nil, err
	}
	defer clear(b)
	s := new(Secret)
	if err := json.Unmarshal(b, s); err != nil {
		return nil, ErrIntegrity
	}
	return s, nil
}

// ----------------------------------------------------------- Service Tokens

// Token es un Service Token completo. WrapKey nunca se envía al servidor.
type Token struct {
	PublicID   string
	AuthSecret string
	WrapKey    []byte
}

// ParseToken interpreta zek_st_<public_id>.<auth_secret>.<wrap_key>.
func ParseToken(s string) (*Token, error) {
	bad := errors.New("ZEK_TOKEN no tiene el formato zek_st_<id>.<secreto>.<clave>")
	v, ok := strings.CutPrefix(strings.TrimSpace(s), "zek_st_")
	parts := strings.Split(v, ".")
	if !ok || len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return nil, bad
	}
	k, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(k) != KeySize {
		return nil, bad
	}
	return &Token{parts[0], parts[1], k}, nil
}

// Bearer es la parte del token que sí viaja al servidor.
func (t *Token) Bearer() string { return "zek_st_" + t.PublicID + "." + t.AuthSecret }

func (r EnvRef) tokenAAD(publicID string) []byte {
	return Context("zek-v1-token-wrap", r.Org[:], r.Project[:], r.Env[:], u32(r.KeyVersion), []byte(publicID))
}

// OpenEnvKey recupera la EnvironmentKey con la wrap_key del token.
func (t *Token) OpenEnvKey(wrapped []byte, r EnvRef) ([]byte, error) {
	return Open(t.WrapKey, wrapped, r.tokenAAD(t.PublicID))
}

// SealEnvKey envuelve la EnvironmentKey para un token.
func (t *Token) SealEnvKey(envKey []byte, r EnvRef) []byte {
	return Seal(t.WrapKey, envKey, r.tokenAAD(t.PublicID))
}

// identity es el par X25519 del token. Sale de wrap_key, así que el token no
// cambia de forma y el servidor sigue sin poder calcularlo.
func (t *Token) identity() *ecdh.PrivateKey {
	raw := Derive(t.WrapKey, nil, "zek-v1-token-x25519")
	defer clear(raw)
	k, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		panic(err) // siempre mide 32 bytes
	}
	return k
}

// PublicKey es la clave que el servidor guarda para poder rotar sin el token.
func (t *Token) PublicKey() []byte { return t.identity().PublicKey().Bytes() }

// TokenKeyMessage es lo que firma quien crea el token para responder de su
// clave pública.
func (r EnvRef) TokenKeyMessage(public []byte, publicID string) []byte {
	return Context("zek-v1-token-key", r.Org[:], r.Project[:], r.Env[:], public, []byte(publicID))
}

const infoTokenLink = "zek-v1-token-link" // #nosec G101 -- es un dominio, no una credencial

func (r EnvRef) linkAAD(publicID string) []byte {
	return Context(infoTokenLink, r.Org[:], r.Project[:], r.Env[:], u32(r.KeyVersion), []byte(publicID))
}

// linkKey exige las dos cosas: el par del token y la clave de entorno anterior.
// Con la primera sola, un servidor podría colar una clave suya; con la segunda
// sola, quien perdió el acceso seguiría leyendo.
func linkKey(priv *ecdh.PrivateKey, peer, eph, recipient, oldKey []byte) ([]byte, error) {
	pub, err := ecdh.X25519().NewPublicKey(peer)
	if err != nil {
		return nil, ErrIntegrity
	}
	shared, err := priv.ECDH(pub)
	if err != nil {
		return nil, ErrIntegrity
	}
	ikm := append(shared, oldKey...)
	defer clear(ikm)
	defer clear(shared)
	return Derive(ikm, append(append([]byte{}, eph...), recipient...), infoTokenLink), nil
}

// SealTokenLink lleva un token de oldKey a newKey al rotar. r es el entorno con
// la versión nueva.
func SealTokenLink(recipient, oldKey, newKey []byte, r EnvRef, publicID string) (*Envelope, error) {
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return sealTokenLink(eph, Random(nonceSize), recipient, oldKey, newKey, r, publicID)
}

func sealTokenLink(eph *ecdh.PrivateKey, nonce, recipient, oldKey, newKey []byte, r EnvRef, publicID string) (*Envelope, error) {
	pub := eph.PublicKey().Bytes()
	k, err := linkKey(eph, recipient, pub, recipient, oldKey)
	if err != nil {
		return nil, err
	}
	defer clear(k)
	return &Envelope{pub, sealWith(k, nonce, newKey, r.linkAAD(publicID))}, nil
}

// OpenLink abre un enlace con la clave de entorno de la versión anterior.
func (t *Token) OpenLink(e *Envelope, oldKey []byte, r EnvRef) ([]byte, error) {
	id := t.identity()
	k, err := linkKey(id, e.EphemeralKey, e.EphemeralKey, id.PublicKey().Bytes(), oldKey)
	if err != nil {
		return nil, err
	}
	defer clear(k)
	return Open(k, e.Ciphertext, r.linkAAD(t.PublicID))
}

// ------------------------------------------------------- Valores personales

const infoPersonal = "zek-v1-personal"

type personal struct {
	Values map[string]string `json:"values"`
}

func (r EnvRef) personalAAD(user uuid.UUID, version uint32) []byte {
	return Context(infoPersonal, r.Org[:], r.Project[:], r.Env[:], user[:], u32(version))
}

// SealPersonal cifra los valores personales para la propia persona. Va firmado
// porque el servidor conoce su clave pública y podría fabricar un sobre.
func (id *Identity) SealPersonal(values map[string]string, r EnvRef, user uuid.UUID, version uint32) (*Envelope, []byte, error) {
	b, err := json.Marshal(personal{values})
	if err != nil {
		return nil, nil, err
	}
	defer clear(b)
	aad := r.personalAAD(user, version)
	e, err := SealTo(id.enc.PublicKey().Bytes(), b, infoPersonal, aad)
	if err != nil {
		return nil, nil, err
	}
	return e, id.Sign(append(append(aad, e.EphemeralKey...), e.Ciphertext...)), nil
}

// OpenPersonal comprueba la firma propia y descifra los valores personales.
func (id *Identity) OpenPersonal(e *Envelope, sig []byte, r EnvRef, user uuid.UUID, version uint32) (map[string]string, error) {
	aad := r.personalAAD(user, version)
	if !Verify(id.Public().Sign, append(append(append([]byte{}, aad...), e.EphemeralKey...), e.Ciphertext...), sig) {
		return nil, ErrIntegrity
	}
	b, err := id.OpenEnvelope(e, infoPersonal, aad)
	if err != nil {
		return nil, err
	}
	defer clear(b)
	var p personal
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, ErrIntegrity
	}
	return p.Values, nil
}

// SealNote cifra el motivo de una propuesta de cambio con la clave del entorno.
func (r EnvRef) SealNote(envKey []byte, change uuid.UUID, note string) []byte {
	return Seal(envKey, []byte(note), Context("zek-v1-change-note", r.Org[:], r.Project[:], r.Env[:], change[:], u32(r.KeyVersion)))
}

// ------------------------------------------------------------ Recovery Kit

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func recoveryChecksum(key []byte) string {
	h := sha256.Sum256(Context("zek-v1-recovery-checksum", key))
	return b32.EncodeToString(h[:])[:4]
}

// FormatRecoveryKey escribe la RecoveryKey como ZEK-RK-XXXX-…, con suma de control.
func FormatRecoveryKey(key []byte) string {
	s := b32.EncodeToString(key) + recoveryChecksum(key)
	out := "ZEK-RK"
	for i := 0; i < len(s); i += 4 {
		out += "-" + s[i:i+4]
	}
	return out
}

// ParseRecoveryKey lee una RecoveryKey y detecta errores al copiarla.
func ParseRecoveryKey(s string) ([]byte, error) {
	s = strings.ToUpper(strings.NewReplacer("-", "", " ", "", "\n", "", "\r", "").Replace(s))
	s = strings.TrimPrefix(s, "ZEKRK")
	if len(s) == 56 {
		// Se compara el texto entero: el último carácter lleva bits de relleno que
		// el decodificador ignora.
		if key, err := b32.DecodeString(s[:52]); err == nil && subtle.ConstantTimeCompare([]byte(b32.EncodeToString(key)+recoveryChecksum(key)), []byte(s)) == 1 {
			return key, nil
		}
	}
	return nil, errors.New("la clave de recuperación no es válida: revisa que esté completa")
}

// OpenRecoveryIdentity descifra las claves privadas con la RecoveryKey.
func OpenRecoveryIdentity(recoveryKey, wrapped []byte, username string) (*Identity, error) {
	raw, err := Open(Derive(recoveryKey, nil, "zek-v1-recovery-enc"), wrapped, Context("zek-v1-recovery-keys", []byte(username)))
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	return parseIdentity(raw)
}

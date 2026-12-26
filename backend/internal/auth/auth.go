// Package auth reúne las primitivas de autenticación del servidor: hash del
// AuthSecret, tokens opacos, TOTP y verificación de firmas de identidad.
package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"
)

// AuthSecret ya es una clave de 256 bits estirada en el cliente con Argon2id de
// 64 MiB. Este segundo hash impide usar un volcado de la base de datos para
// iniciar sesión, y por eso usa parámetros más ligeros (mínimo de OWASP).
const (
	hashMemory  = 19 * 1024
	hashTime    = 2
	hashThreads = 1
)

// HashSecret aplica Argon2id con sal aleatoria.
func HashSecret(secret []byte) string {
	salt := random(16)
	h := argon2.IDKey(secret, salt, hashTime, hashMemory, hashThreads, 32)
	e := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", hashMemory, hashTime, hashThreads, e.EncodeToString(salt), e.EncodeToString(h))
}

// decoy iguala el tiempo de respuesta cuando el usuario no existe.
var decoy = HashSecret(random(32))

// VerifySecret compara en tiempo constante. Con encoded vacío hace el mismo
// trabajo y devuelve false.
func VerifySecret(secret []byte, encoded string) bool {
	real := encoded != ""
	if !real {
		encoded = decoy
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey(secret, salt, t, m, p, 32)
	return subtle.ConstantTimeCompare(got, want) == 1 && real
}

func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // desde Go 1.24 nunca devuelve error
	return b
}

// RandomToken genera un token opaco de 256 bits.
func RandomToken() string { return base64.RawURLEncoding.EncodeToString(random(32)) }

// HashToken es el SHA-256 con el que se guardan los tokens de alta entropía.
func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Keys deriva las claves internas del servidor a partir de su secreto.
type Keys struct{ decoy, totp []byte }

// NewKeys separa dominios con HKDF.
func NewKeys(secret []byte) (*Keys, error) {
	d, err := hkdf.Key(sha256.New, secret, nil, "zek-v1-server-decoy", 32)
	if err != nil {
		return nil, err
	}
	t, err := hkdf.Key(sha256.New, secret, nil, "zek-v1-server-totp", 32)
	return &Keys{d, t}, err
}

// Decoy devuelve n bytes deterministas para un usuario inexistente, de modo que
// la respuesta sea indistinguible de la de una cuenta real.
func (k *Keys) Decoy(purpose, username string, n int) []byte {
	var out []byte
	for i := byte(0); len(out) < n; i++ {
		m := hmac.New(sha256.New, k.decoy)
		m.Write([]byte(purpose))
		m.Write([]byte{0, i})
		m.Write([]byte(username))
		out = m.Sum(out)
	}
	return out[:n]
}

func (k *Keys) aead() (cipher.AEAD, error) {
	b, err := aes.NewCipher(k.totp)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// SealTOTP cifra el secreto TOTP para guardarlo, ligado a su dueño.
func (k *Keys) SealTOTP(secret, userID string) ([]byte, error) {
	a, err := k.aead()
	if err != nil {
		return nil, err
	}
	nonce := random(a.NonceSize())
	return a.Seal(nonce, nonce, []byte(secret), []byte(userID)), nil
}

// OpenTOTP descifra el secreto TOTP.
func (k *Keys) OpenTOTP(sealed []byte, userID string) (string, error) {
	a, err := k.aead()
	if err != nil {
		return "", err
	}
	if len(sealed) < a.NonceSize() {
		return "", errors.New("secreto TOTP dañado")
	}
	b, err := a.Open(nil, sealed[:a.NonceSize()], sealed[a.NonceSize():], []byte(userID))
	return string(b), err
}

// NewTOTP genera un secreto y su URI para el código QR.
func NewTOTP(issuer, username string) (secret, uri string, err error) {
	k, err := totp.Generate(totp.GenerateOpts{Issuer: issuer, AccountName: username})
	if err != nil {
		return "", "", err
	}
	return k.Secret(), k.URL(), nil
}

// MatchTOTP devuelve el paso temporal que corresponde al código (±30 s), para
// que quien llama lo marque como usado.
func MatchTOTP(secret, code string, now time.Time) (int64, bool) {
	opts := totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}
	step, ok := int64(0), false
	for _, d := range []int64{-1, 0, 1} {
		s := now.Unix()/30 + d
		want, err := totp.GenerateCodeCustom(secret, time.Unix(s*30, 0), opts)
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok
}

var codeEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewBackupCodes genera diez códigos de 80 bits y sus hashes.
func NewBackupCodes() (codes []string, hashes [][]byte) {
	for range 10 {
		c := codeEncoding.EncodeToString(random(10))
		codes = append(codes, c[:4]+"-"+c[4:8]+"-"+c[8:12]+"-"+c[12:])
		hashes = append(hashes, HashBackupCode(c))
	}
	return codes, hashes
}

// HashBackupCode normaliza y resume un código de respaldo.
func HashBackupCode(code string) []byte {
	code = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	h := sha256.Sum256([]byte(code))
	return h[:]
}

// VerifyIdentity comprueba el certificado autofirmado de claves públicas.
func VerifyIdentity(username string, encPub, signPub, sig []byte) bool {
	return Verify(signPub, sig, []byte("zek-v1-identity\x00"), encPub, signPub, []byte(username))
}

// VerifyRecovery comprueba la posesión de la clave privada durante /recover. La
// firma cubre también las credenciales nuevas, que así no se pueden sustituir.
func VerifyRecovery(signPub, sig, challenge []byte, parts ...[]byte) bool {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	return Verify(signPub, sig, []byte("zek-v1-recover\x00"), challenge, h.Sum(nil))
}

// Verify valida una firma Ed25519 sobre la concatenación de parts.
func Verify(pub, sig []byte, parts ...[]byte) bool {
	if len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return false
	}
	var msg []byte
	for _, p := range parts {
		msg = append(msg, p...)
	}
	return ed25519.Verify(pub, msg, sig)
}

// Equal compara dos cadenas en tiempo constante.
func Equal(a, b string) bool {
	return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// MatchToken compara un secreto de alta entropía con su SHA-256.
func MatchToken(secret string, hash []byte) bool {
	h := sha256.Sum256([]byte(secret))
	return subtle.ConstantTimeCompare(h[:], hash) == 1
}

// RandomBytes devuelve n bytes de un CSPRNG.
func RandomBytes(n int) []byte { return random(n) }

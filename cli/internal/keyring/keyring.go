// Package keyring guarda la sesión de la CLI en el llavero del sistema. Donde
// no lo hay (servidores, contenedores) usa un archivo cifrado con permisos 0600.
package keyring

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"

	native "github.com/zalando/go-keyring"
	"golang.org/x/crypto/argon2"

	"github.com/dgtovar24/zek/cli/internal/crypto"
)

const service = "zek"

// ErrNoSession indica que no hay sesión guardada para ese servidor.
var ErrNoSession = errors.New("no hay ninguna sesión guardada")

// Session es lo que se guarda por servidor. La MasterKey solo sirve junto a las
// claves cifradas que entrega el servidor, y la contraseña no se guarda nunca.
type Session struct {
	Server    string    `json:"server"`
	Username  string    `json:"username"`
	Token     string    `json:"token"`
	MasterKey []byte    `json:"master_key"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Store guarda sesiones. Passphrase cifra el archivo alternativo.
type Store struct {
	Dir        string // carpeta de configuración
	RuntimeDir string // carpeta en RAM que se borra al salir, si existe
	Passphrase string
	FileOnly   bool // no intentar el llavero del sistema
}

// Save guarda la sesión y dice si quedó en el llavero del sistema.
func (s *Store) Save(v *Session) (inKeyring bool, err error) {
	b, err := json.Marshal(v)
	if err != nil {
		return false, err
	}
	defer clear(b)
	if !s.FileOnly && native.Set(service, v.Server, string(b)) == nil {
		_ = os.Remove(s.path(v.Server)) // que no quede una copia antigua
		return true, nil
	}
	return false, s.saveFile(v.Server, b)
}

// Load recupera la sesión de un servidor.
func (s *Store) Load(server string) (*Session, error) {
	var b []byte
	if !s.FileOnly {
		if v, err := native.Get(service, server); err == nil {
			b = []byte(v)
		}
	}
	if b == nil {
		var err error
		if b, err = s.loadFile(server); err != nil {
			return nil, err
		}
	}
	defer clear(b)
	v := new(Session)
	if err := json.Unmarshal(b, v); err != nil || v.Server != server {
		return nil, ErrNoSession
	}
	return v, nil
}

// Delete olvida la sesión de un servidor.
func (s *Store) Delete(server string) error {
	if !s.FileOnly {
		_ = native.Delete(service, server)
	}
	if err := os.Remove(s.path(server)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ------------------------------------------------------- Archivo alternativo

const (
	withKeyFile    = 1
	withPassphrase = 2
	saltSize       = 32
)

func (s *Store) path(server string) string {
	sum := sha256.Sum256([]byte(server))
	return filepath.Join(s.Dir, "sessions", hex.EncodeToString(sum[:8]))
}

func aad(server string) []byte { return crypto.Context("zek-cli-v1-session", []byte(server)) }

func (s *Store) passphraseKey(salt []byte) []byte {
	seed := argon2.IDKey([]byte(s.Passphrase), salt, 3, 64*1024, 1, crypto.KeySize)
	defer clear(seed)
	return crypto.Derive(seed, nil, "zek-cli-v1-session")
}

// Formato: modo (1 byte), sal (32) y el bloque AES-256-GCM.
func (s *Store) saveFile(server string, b []byte) error {
	mode, salt := byte(withKeyFile), crypto.Random(saltSize)
	var key []byte
	if s.Passphrase != "" {
		mode, key = withPassphrase, s.passphraseKey(salt)
	} else {
		var err error
		if key, err = s.fileKey(true); err != nil {
			return err
		}
	}
	defer clear(key)
	return WriteFile(s.path(server), append(append([]byte{mode}, salt...), crypto.Seal(key, b, aad(server))...))
}

func (s *Store) loadFile(server string) ([]byte, error) {
	b, err := readPrivate(s.path(server))
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(b) <= saltSize) {
		return nil, ErrNoSession
	} else if err != nil {
		return nil, err
	}
	var key []byte
	switch {
	case b[0] == withPassphrase && s.Passphrase == "":
		return nil, errors.New("la sesión está cifrada con una frase: define ZEK_KEYRING_PASSPHRASE")
	case b[0] == withPassphrase:
		key = s.passphraseKey(b[1 : 1+saltSize])
	default:
		if key, err = s.fileKey(false); errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNoSession // la clave vivía en RAM y el equipo se reinició
		} else if err != nil {
			return nil, err
		}
	}
	defer clear(key)
	out, err := crypto.Open(key, b[1+saltSize:], aad(server))
	if err != nil {
		if b[0] == withPassphrase {
			return nil, errors.New("ZEK_KEYRING_PASSPHRASE no abre la sesión guardada")
		}
		return nil, ErrNoSession
	}
	return out, nil
}

// fileKey vive en RAM si el sistema ofrece XDG_RUNTIME_DIR, así que quien robe
// el disco no puede abrir la sesión. Si no, queda junto a ella.
func (s *Store) fileKey(create bool) ([]byte, error) {
	dir := s.Dir
	if s.RuntimeDir != "" {
		dir = filepath.Join(s.RuntimeDir, "zek")
	}
	path := filepath.Join(dir, "key")
	k, err := readPrivate(path)
	if err == nil && len(k) == crypto.KeySize {
		return k, nil
	}
	if !create {
		if err == nil {
			err = fs.ErrNotExist
		}
		return nil, err
	}
	k = crypto.Random(crypto.KeySize)
	return k, WriteFile(path, k)
}

func readPrivate(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) {
		return nil, fmt.Errorf("%s puede leerlo otra persona del equipo: corrige los permisos con chmod 600", path)
	}
	return os.ReadFile(path)
}

// WriteFile escribe un archivo 0600 de forma atómica, en una carpeta 0700.
func WriteFile(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".zek-*") // CreateTemp usa 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // ya no existe si todo fue bien
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

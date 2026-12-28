package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/crypto"
	"github.com/dgtovar24/zek/cli/internal/keyring"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

// app reúne lo que comparten las órdenes.
type app struct {
	caCert string
	server string // resuelto, para los mensajes de error
	token  *crypto.Token
	store  *keyring.Store
	dir    string
	tty    *terminal
	agent  string // se añade a la versión en el User-Agent, que queda en la auditoría
}

func newApp() *app {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir() // sin HOME: contenedores que solo usan ZEK_TOKEN
	}
	dir = filepath.Join(dir, "zek")
	return &app{dir: dir, tty: &terminal{}, store: &keyring.Store{
		Dir: dir, RuntimeDir: os.Getenv("XDG_RUNTIME_DIR"), Passphrase: os.Getenv("ZEK_KEYRING_PASSPHRASE"), FileOnly: os.Getenv("ZEK_KEYRING") == "file",
	}}
}

// ------------------------------------------------------------------ Proyecto

const projectFile = ".zek.json"

var errNoProject = errors.New("esta carpeta no está vinculada a ningún proyecto. Hazlo con: zek init")

// project es el contenido de .zek.json. No lleva secretos: puede subirse a git.
type project struct {
	Server      string    `json:"server"`
	OrgID       uuid.UUID `json:"org_id"`
	ProjectID   uuid.UUID `json:"project_id"`
	Name        string    `json:"project"`
	Environment string    `json:"environment"`
}

// findProject busca .zek.json en la carpeta actual y en las superiores.
func findProject() (*project, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	for {
		path := filepath.Join(dir, projectFile)
		b, err := os.ReadFile(path)
		if err == nil {
			p := new(project)
			if err := json.Unmarshal(b, p); err != nil {
				return nil, fmt.Errorf("%s no es válido: %w", path, err)
			}
			if p.Server, err = client.ParseServer(p.Server); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			return p, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		up := filepath.Dir(dir)
		if up == dir {
			return nil, nil
		}
		dir = up
	}
}

// ---------------------------------------------------------- Servidor y sesión

type settings struct {
	Server string `json:"server"` // el último en el que se inició sesión
}

func (a *app) settings() (s settings) {
	b, err := os.ReadFile(filepath.Join(a.dir, "config.json"))
	if err == nil {
		_ = json.Unmarshal(b, &s) // si está dañado se vuelve a pedir el servidor
	}
	return s
}

func (a *app) saveSettings(s settings) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return keyring.WriteFile(filepath.Join(a.dir, "config.json"), b)
}

// resolve decide el servidor: ZEK_SERVER, .zek.json o el de la última sesión.
func (a *app) resolve(p *project) (err error) {
	s := os.Getenv("ZEK_SERVER")
	if s == "" && p != nil {
		s = p.Server
	}
	if s == "" {
		s = a.settings().Server
	}
	if s == "" {
		return errors.New("no hay ningún servidor configurado. Empieza con: zek login https://zek.ejemplo.com")
	}
	a.server, err = client.ParseServer(s)
	return err
}

func (a *app) client(bearer string) (*client.Client, error) {
	return client.New(a.server, a.caCert, bearer, version+a.agent)
}

// unlock abre la bóveda con la sesión guardada.
func (a *app) unlock(ctx context.Context, p *project) (*vault.Vault, error) {
	if err := a.resolve(p); err != nil {
		return nil, err
	}
	s, err := a.store.Load(a.server)
	if errors.Is(err, keyring.ErrNoSession) {
		return nil, fmt.Errorf("no has iniciado sesión en %s. Hazlo con: zek login %[1]s", a.server)
	} else if err != nil {
		return nil, err
	}
	defer clear(s.MasterKey)
	c, err := a.client(s.Token)
	if err != nil {
		return nil, err
	}
	v, err := vault.Unlock(ctx, c, s.MasterKey, s.Username)
	if err != nil {
		return nil, err
	}
	v.Ask, v.Guard = a.askTrust, &versions{filepath.Join(a.dir, "versions.json")}
	return v, nil
}

// serviceToken lee ZEK_TOKEN o ZEK_TOKEN_FILE y los borra del entorno.
func (a *app) serviceToken() error {
	raw := os.Getenv("ZEK_TOKEN")
	if file := os.Getenv("ZEK_TOKEN_FILE"); raw == "" && file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		defer clear(b)
		raw = string(b)
	}
	for _, name := range private {
		_ = os.Unsetenv(name)
	}
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	t, err := crypto.ParseToken(raw)
	a.token = t
	return err
}

// private son credenciales de zek: ningún programa que se ejecute las hereda.
var private = []string{"ZEK_TOKEN", "ZEK_TOKEN_FILE", "ZEK_KEYRING_PASSPHRASE"}

// open abre el entorno pedido, con Service Token si lo hay y si no con la
// sesión de la persona. Quien llama debe cerrarlo.
func (a *app) open(ctx context.Context, slug string) (*vault.Env, error) {
	if err := a.serviceToken(); err != nil {
		return nil, err
	}
	if a.token != nil {
		// El servidor no se toma de .zek.json: un repositorio ajeno podría
		// apuntar a otro sitio y llevarse el token.
		if os.Getenv("ZEK_SERVER") == "" {
			return nil, errors.New("con un Service Token hay que definir también ZEK_SERVER")
		}
		if err := a.resolve(nil); err != nil {
			return nil, err
		}
		c, err := a.client(a.token.Bearer())
		if err != nil {
			return nil, err
		}
		e, err := vault.OpenToken(ctx, c, a.token)
		if err == nil && slug != "" && e.Slug != slug {
			e.Close()
			return nil, fmt.Errorf("el Service Token es de «%s», no de «%s»", client.Clean(e.Slug), slug)
		}
		return e, err
	}
	p, err := findProject()
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errNoProject
	}
	if slug == "" {
		slug = p.Environment
	}
	if slug == "" {
		return nil, errors.New("indica el entorno con --env")
	}
	v, info, err := a.project(ctx, p)
	if err != nil {
		return nil, err
	}
	return v.Open(ctx, p.OrgID, info, slug)
}

// project abre la bóveda y pide los entornos del proyecto de la carpeta.
func (a *app) project(ctx context.Context, p *project) (*vault.Vault, *client.Project, error) {
	if p == nil {
		return nil, nil, errNoProject
	}
	v, err := a.unlock(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	info, err := v.Project(ctx, p.OrgID, p.ProjectID)
	return v, info, err
}

// ------------------------------------------------- Protección contra retroceso

// versions recuerda en disco la versión más alta vista de cada clave y secreto.
type versions struct{ path string }

func (v *versions) Check(now map[uuid.UUID]uint32) error {
	seen := map[uuid.UUID]uint32{}
	b, err := os.ReadFile(v.path)
	if err == nil {
		err = json.Unmarshal(b, &seen)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no se puede leer %s: %w", v.path, err)
	}
	changed := false
	for id, n := range now {
		if n < seen[id] {
			return fmt.Errorf("el servidor ha devuelto una versión anterior a la que ya habías visto. Si un administrador restauró una copia de seguridad, confírmalo con esa persona y borra %s", v.path)
		}
		changed = changed || n > seen[id]
		seen[id] = n
	}
	if !changed {
		return nil
	}
	if b, err = json.Marshal(seen); err != nil {
		return err
	}
	return keyring.WriteFile(v.path, b)
}

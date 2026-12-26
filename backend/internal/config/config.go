// Package config carga y valida la configuración del servidor desde el entorno.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

// Config es la configuración validada del servidor.
type Config struct {
	ListenAddr     string
	PublicURL      *url.URL
	DatabaseURL    string
	ValkeyURL      string
	ServerSecret   []byte // Deriva la sal señuelo y la clave de cifrado de secretos TOTP.
	WebDir         string
	TrustedProxies []netip.Prefix
	SessionIdle    time.Duration
	SessionMax     time.Duration
}

// Load lee la configuración y falla si algo no es válido.
func Load() (*Config, error) {
	c := &Config{
		ListenAddr:  env("ZEK_LISTEN_ADDR", ":8080"),
		WebDir:      env("ZEK_WEB_DIR", "/web"),
		SessionIdle: 2 * time.Hour,
		SessionMax:  24 * time.Hour,
	}
	var errs []error
	var err error
	if c.PublicURL, err = url.Parse(env("ZEK_PUBLIC_URL", "")); err != nil || c.PublicURL.Host == "" {
		errs = append(errs, errors.New("ZEK_PUBLIC_URL debe ser la URL pública, por ejemplo https://zek.miempresa.local"))
	} else if c.PublicURL.Scheme != "https" && c.PublicURL.Hostname() != "localhost" {
		errs = append(errs, errors.New("ZEK_PUBLIC_URL debe usar https: el navegador necesita un contexto seguro para cifrar"))
	}
	if c.DatabaseURL, err = Secret("ZEK_DATABASE_URL"); err != nil {
		errs = append(errs, err)
	}
	if c.ValkeyURL, err = Secret("ZEK_VALKEY_URL"); err != nil {
		errs = append(errs, err)
	}
	if s, err := Secret("ZEK_SERVER_SECRET"); err != nil {
		errs = append(errs, err)
	} else if c.ServerSecret, err = base64.StdEncoding.DecodeString(s); err != nil || len(c.ServerSecret) < 32 {
		errs = append(errs, errors.New("ZEK_SERVER_SECRET debe ser base64 de al menos 32 bytes (openssl rand -base64 32)"))
	}
	for _, p := range strings.FieldsFunc(env("ZEK_TRUSTED_PROXIES", ""), func(r rune) bool { return r == ',' || r == ' ' }) {
		prefix, err := netip.ParsePrefix(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("ZEK_TRUSTED_PROXIES: %q no es un CIDR", p))
			continue
		}
		c.TrustedProxies = append(c.TrustedProxies, prefix)
	}
	for _, d := range []struct {
		name string
		dst  *time.Duration
	}{{"ZEK_SESSION_IDLE", &c.SessionIdle}, {"ZEK_SESSION_MAX", &c.SessionMax}} {
		if v := os.Getenv(d.name); v != "" {
			if *d.dst, err = time.ParseDuration(v); err != nil || *d.dst < time.Minute {
				errs = append(errs, fmt.Errorf("%s: duración no válida", d.name))
			}
		}
	}
	return c, errors.Join(errs...)
}

// Secret lee NOMBRE o, si existe NOMBRE_FILE, el contenido de ese archivo (Docker secrets).
func Secret(name string) (string, error) {
	if path := os.Getenv(name + "_FILE"); path != "" {
		b, err := os.ReadFile(path) // #nosec G304 G703 -- ruta elegida por quien despliega
		if err != nil {
			return "", fmt.Errorf("%s_FILE: %w", name, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	if v := os.Getenv(name); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("falta %s", name)
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

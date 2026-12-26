package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/crypto"
	"github.com/dgtovar24/zek/cli/internal/keyring"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

func (a *app) loginCmd() *cobra.Command {
	var username string
	var stdin bool
	cmd := &cobra.Command{
		Use:   "login [https://zek.ejemplo.com]",
		Short: "Inicia sesión en un servidor",
		Long: `Inicia sesión y guarda la sesión en el llavero del sistema.

La contraseña maestra se pide en la terminal y no se envía ni se guarda. Sin
llavero (servidores, contenedores) la sesión queda en un archivo cifrado con
permisos 0600; define ZEK_KEYRING_PASSPHRASE para protegerlo con una frase.`,
		Args: atMost(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			server := os.Getenv("ZEK_SERVER")
			if len(args) == 1 {
				server = args[0]
			}
			// No se usa la dirección de .zek.json: la contraseña solo debe
			// escribirse para un servidor que la persona haya indicado.
			if server == "" {
				return errors.New("indica la dirección del servidor: zek login https://zek.ejemplo.com")
			}
			var err error
			if a.server, err = client.ParseServer(server); err != nil {
				return err
			}
			return a.login(cmd.Context(), username, stdin)
		},
	}
	cmd.Flags().StringVarP(&username, "username", "u", "", "`nombre` de usuario")
	cmd.Flags().BoolVar(&stdin, "password-stdin", false, "lee la contraseña de la entrada estándar")
	return cmd
}

func (a *app) login(ctx context.Context, username string, stdin bool) (err error) {
	if username == "" {
		if username, err = a.tty.ask("Usuario: "); err != nil {
			return err
		}
	}
	username = strings.ToLower(strings.TrimSpace(username))
	var password string
	if stdin {
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 4096))
		if err != nil {
			return err
		}
		password = strings.TrimRight(string(b), "\r\n")
		clear(b)
	} else if password, err = a.tty.secret("Contraseña maestra: "); err != nil {
		return err
	}
	if password == "" {
		return errors.New("la contraseña está vacía")
	}
	anon, err := a.client("")
	if err != nil {
		return err
	}
	var pre client.Prelogin
	if err := anon.Do(ctx, http.MethodPost, "/auth/prelogin", map[string]string{"username": username}, &pre); err != nil {
		return err
	}
	if len(pre.ClientSalt) != crypto.KeySize {
		return errors.New("el servidor propone una sal no válida")
	}
	master, secret, err := crypto.DerivePassword(password, pre.ClientSalt, pre.KDF)
	if err != nil {
		return err
	}
	defer clear(master)
	defer clear(secret)
	var res client.Login
	if err := anon.Do(ctx, http.MethodPost, "/auth/login", map[string]any{"username": username, "auth_secret": secret}, &res); err != nil {
		return err
	}
	if res.MFARequired {
		if res, err = a.secondFactor(ctx, anon, res); err != nil {
			return err
		}
	}
	c, err := a.client(res.Token)
	if err != nil {
		return err
	}
	v, err := vault.Unlock(ctx, c, master, username)
	if err != nil {
		return err
	}
	native, err := a.store.Save(&keyring.Session{Server: a.server, Username: username, Token: res.Token, MasterKey: master, ExpiresAt: res.ExpiresAt})
	if err != nil {
		return err
	}
	if err := a.saveSettings(settings{Server: a.server}); err != nil {
		return err
	}
	where := "en el llavero del sistema"
	if !native {
		where = "en un archivo cifrado, porque no hay llavero del sistema"
	}
	fmt.Printf("Has iniciado sesión como %s. Caduca el %s.\nLa sesión se ha guardado %s.\nTu huella: %s\n", username, when(res.ExpiresAt), where, v.Fingerprint())
	return nil
}

func (a *app) secondFactor(ctx context.Context, anon *client.Client, res client.Login) (client.Login, error) {
	if !slices.Contains(res.Methods, "totp") {
		return res, errors.New("tu cuenta solo tiene passkeys y la terminal no puede usarlas. Activa también una app de autenticación en la web")
	}
	for try := 1; ; try++ {
		code, err := a.tty.ask("Código de tu app de autenticación (o uno de respaldo): ")
		if err != nil {
			return res, err
		}
		out := client.Login{}
		err = anon.Do(ctx, http.MethodPost, "/auth/mfa/totp", map[string]string{"ticket": res.Ticket, "code": code}, &out)
		if err == nil || try == 3 || !client.IsCode(err, "bad_code") {
			return out, err
		}
		a.tty.printf("%s\n", err)
	}
}

func (a *app) logoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Cierra la sesión y la borra de este equipo",
		Args:  atMost(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := findProject()
			if err != nil {
				return err
			}
			if err := a.resolve(p); err != nil {
				return err
			}
			s, err := a.store.Load(a.server)
			if errors.Is(err, keyring.ErrNoSession) {
				fmt.Printf("No había ninguna sesión en %s.\n", a.server)
				return nil
			}
			if err == nil {
				clear(s.MasterKey)
				var c *client.Client
				if c, err = a.client(s.Token); err == nil {
					err = c.Do(cmd.Context(), http.MethodPost, "/auth/logout", nil, nil)
				}
				if client.IsCode(err, "unauthorized") {
					err = nil // ya había caducado
				}
			}
			// Se borra de aquí aunque el servidor no responda.
			if e := a.store.Delete(a.server); e != nil {
				return errors.Join(e, err)
			}
			if err != nil {
				return fmt.Errorf("la sesión se ha borrado de este equipo, pero no se ha podido cerrar en el servidor: %w", err)
			}
			fmt.Printf("Has cerrado la sesión en %s.\n", a.server)
			return nil
		},
	}
}

func (a *app) statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Muestra la sesión, tu huella y el proyecto de esta carpeta",
		Args:  atMost(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := findProject()
			if err != nil {
				return err
			}
			v, err := a.unlock(cmd.Context(), p)
			if err != nil {
				return err
			}
			fmt.Printf("Servidor  %s\nUsuario   %s\nHuella    %s\nCaduca    %s\n", a.server, v.Me.Username, v.Fingerprint(), when(v.Me.Session.ExpiresAt))
			if p != nil {
				fmt.Printf("Proyecto  %s\nEntorno   %s\n", client.Clean(p.Name), client.Clean(p.Environment))
			}
			return nil
		},
	}
}

func when(t time.Time) string { return t.Local().Format("02/01/2006 a las 15:04") }

// Zek-server es la API de Zek. Sin argumentos arranca el servidor; con ellos,
// ejecuta una tarea de administración.
package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/cache"
	"github.com/dgtovar24/zek/backend/internal/config"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
	api "github.com/dgtovar24/zek/backend/internal/http"
)

const usage = `Uso: zek-server [comando]

  serve                Arranca el servidor (por defecto)
  migrate              Aplica las migraciones con el rol zek_migrator
  bootstrap            Genera un token nuevo para crear el primer administrador
  verify-audit-chain   Comprueba que nadie alteró la auditoría
  reset-mfa USUARIO    Desactiva el segundo factor de una cuenta
  healthcheck          Consulta /healthz (para Docker)
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(ctx)
	case "migrate":
		err = migrate(ctx)
	case "bootstrap":
		err = withServer(ctx, func(_ *database.Store, _ *config.Config, s *api.Server) error { return printBootstrap(ctx, s) })
	case "verify-audit-chain":
		err = verifyAudit(ctx)
	case "reset-mfa":
		if len(os.Args) != 3 {
			err = errors.New("indica el nombre de usuario")
			break
		}
		err = resetMFA(ctx, os.Args[2])
	case "healthcheck":
		err = healthcheck(ctx)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func logger() *slog.Logger { return slog.New(slog.NewJSONHandler(os.Stderr, nil)) }

func withServer(ctx context.Context, fn func(*database.Store, *config.Config, *api.Server) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	store, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()
	c, err := cache.Open(ctx, cfg.ValkeyURL)
	if err != nil {
		return err
	}
	defer c.Close()
	s, err := api.New(cfg, store, c, logger())
	if err != nil {
		return err
	}
	return fn(store, cfg, s)
}

func serve(ctx context.Context) error {
	return withServer(ctx, func(_ *database.Store, cfg *config.Config, s *api.Server) error {
		if err := printBootstrap(ctx, s); err != nil && !errors.Is(err, api.ErrInitialized) {
			return err
		}
		srv := &http.Server{
			Addr: cfg.ListenAddr, Handler: s.Handler(),
			ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 120 * time.Second,
			MaxHeaderBytes: 32 << 10,
		}
		fail := make(chan error, 1)
		go func() { fail <- srv.ListenAndServe() }()
		logger().Info("zek escuchando", "addr", cfg.ListenAddr, "url", cfg.PublicURL.String())
		select {
		case err := <-fail:
			return err
		case <-ctx.Done():
		}
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		return srv.Shutdown(stop)
	})
}

// printBootstrap escribe el token solo en stdout, nunca en el log estructurado.
func printBootstrap(ctx context.Context, s *api.Server) error {
	token, err := s.NewBootstrapToken(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("\n  Zek está vacío. Crea el primer administrador en /setup con este token.\n  Vale 15 minutos y un solo uso:\n\n  %s\n\n", token)
	return nil
}

func migrate(ctx context.Context) error {
	dsn, err := config.Secret("ZEK_MIGRATOR_DATABASE_URL")
	if err != nil {
		return err
	}
	pass, err := config.Secret("ZEK_APP_DB_PASSWORD")
	if err != nil {
		return err
	}
	if err := database.Migrate(ctx, dsn, pass); err != nil {
		return err
	}
	fmt.Println("Base de datos al día.")
	return nil
}

// verifyAudit usa el rol migrador porque necesita ver todas las organizaciones.
func verifyAudit(ctx context.Context) error {
	dsn, err := config.Secret("ZEK_MIGRATOR_DATABASE_URL")
	if err != nil {
		return err
	}
	store, err := database.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer store.Close()
	broken := 0
	err = store.Tx(ctx, database.Scope{}, func(q *db.Queries) error {
		orgs, err := q.ListAuditOrgs(ctx)
		if err != nil {
			return err
		}
		heads, err := q.ListAuditHeads(ctx)
		if err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for _, id := range orgs {
			seen[id] = true
		}
		for _, h := range heads {
			if !seen[h.OrgID] { // cabecera sin ninguna entrada: se vació la cadena
				orgs = append(orgs, h.OrgID)
			}
		}
		for _, id := range orgs {
			r, err := domain.VerifyChain(ctx, q, id)
			if err != nil {
				return err
			}
			if r.Problem != "" {
				broken++
				fmt.Printf("ALTERADA  %s  %s\n", id, r.Problem)
				continue
			}
			fmt.Printf("ÍNTEGRA   %s  %d entradas  cabecera %s\n", id, r.Entries, hex.EncodeToString(r.Head))
		}
		return nil
	})
	if err != nil {
		return err
	}
	if broken > 0 {
		return fmt.Errorf("%d cadenas alteradas", broken)
	}
	fmt.Println("Guarda las cabeceras fuera del servidor: sirven para detectar una reescritura completa.")
	return nil
}

func resetMFA(ctx context.Context, username string) error {
	return withServer(ctx, func(store *database.Store, _ *config.Config, _ *api.Server) error {
		return store.Tx(ctx, database.Scope{}, func(q *db.Queries) error {
			u, err := q.GetUserByUsername(ctx, username)
			if err != nil {
				return errors.New("no existe ese usuario")
			}
			if err := errors.Join(q.ClearTOTP(ctx, u.ID), q.DeleteBackupCodes(ctx, u.ID), q.DeleteAllCredentials(ctx, u.ID)); err != nil {
				return err
			}
			if err := database.SetScope(ctx, q, database.Scope{UserID: u.ID}); err != nil {
				return err
			}
			orgs, err := q.ListMyOrgs(ctx, u.ID)
			if err != nil {
				return err
			}
			for _, o := range orgs {
				if err := database.SetScope(ctx, q, database.Scope{OrgID: o.ID, UserID: u.ID}); err != nil {
					return err
				}
				if err := domain.Record(ctx, q, o.ID, domain.Actor{Type: "system", Name: "zek-server", Source: "system"},
					domain.Event{Action: domain.ActMFADisabled, ResourceType: "user", ResourceID: u.ID.String(), Metadata: map[string]any{"method": "all", "reason": "reset-mfa"}}); err != nil {
					return err
				}
			}
			fmt.Println("Segundo factor desactivado para", u.Username)
			return nil
		})
	})
}

func healthcheck(ctx context.Context) error {
	addr := os.Getenv("ZEK_LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/healthz", nil) // #nosec G704 -- siempre 127.0.0.1
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req) // #nosec G704
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}

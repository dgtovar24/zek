package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/dotenv"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

func (a *app) runCmd() *cobra.Command {
	var env string
	var quiet bool
	cmd := &cobra.Command{
		Use:   "run [--env entorno] -- programa [argumentos]",
		Short: "Ejecuta un programa con los secretos en su entorno",
		Long: `Descifra los secretos en memoria y se los pasa al programa como variables de
entorno, sin escribir nada en disco. Si ya hay una variable con el mismo nombre,
gana el secreto. Devuelve el mismo código de salida que el programa.`,
		Example: "  zek run -- npm run dev\n  zek run --env prod -- ./servidor --puerto 8080",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("indica qué ejecutar: zek run -- programa")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			e, err := a.open(cmd.Context(), env)
			if err != nil {
				return err
			}
			e.Close() // los valores ya están descifrados: la clave no hace falta
			vars, err := environ(os.Environ(), e.Secrets)
			if err != nil {
				return err
			}
			if !quiet {
				fmt.Fprintf(os.Stderr, "zek: %s de %s · %s\n", plural(len(e.Secrets), "secreto", "secretos"), e.Project, e.Slug)
			}
			return execute(args, vars)
		},
	}
	cmd.Flags().StringVarP(&env, "env", "e", "", "`entorno` (por defecto, el de .zek.json)")
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "no muestra de dónde salen los secretos")
	cmd.Flags().SetInterspersed(false) // tras el programa, todo son argumentos suyos
	return cmd
}

// environ añade los secretos a las variables actuales. Los secretos ganan.
func environ(base []string, secrets []vault.Secret) ([]string, error) {
	values := map[string]string{}
	for _, s := range secrets { // ordenados: si hay repetidos, gana el último
		if !dotenv.ValidName(s.Key) || strings.ContainsRune(s.Value, 0) {
			return nil, fmt.Errorf("«%s» no puede usarse como variable de entorno", s.Key)
		}
		values[s.Key] = s.Value
	}
	out := slices.DeleteFunc(slices.Clone(base), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		_, replaced := values[name]
		return replaced
	})
	for k, v := range values {
		out = append(out, k+"="+v)
	}
	return out, nil
}

// execute lanza el programa, le reenvía las señales y copia su código de salida.
func execute(args, env []string) error {
	path, err := exec.LookPath(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "zek: no se puede ejecutar «%s»: %v\n", args[0], errors.Unwrap(err))
		if errors.Is(err, fs.ErrPermission) {
			return exitCode(126)
		}
		return exitCode(127)
	}
	cmd := exec.Command(path, args[1:]...) //nolint:gosec // es justo lo que pide la persona
	cmd.Args[0] = args[0]
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	sig := make(chan os.Signal, 16)
	forward := forwarded(isTerminal(os.Stdin))
	signal.Notify(sig, append(slices.Clone(ignored), forward...)...)
	defer signal.Stop(sig)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-sig:
				if slices.Contains(forward, s) {
					_ = cmd.Process.Signal(s)
				}
			case <-done:
				return
			}
		}
	}()
	err = cmd.Wait()
	close(done)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exitCode(status(exit))
	}
	return err
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

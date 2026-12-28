package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/dotenv"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

func (a *app) runCmd() *cobra.Command {
	var env string
	var quiet, team bool
	cmd := &cobra.Command{
		Use:   "run [--env entorno] -- programa [argumentos]",
		Short: "Ejecuta un programa con los secretos en su entorno",
		Long: `Descifra los secretos en memoria y se los pasa al programa como variables de
entorno, sin escribir nada en disco. Si ya hay una variable con el mismo nombre,
gana el secreto. Tus valores personales sustituyen a los del equipo y las
referencias ${{OTRO}} se resuelven. Devuelve el mismo código de salida que el
programa.`,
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
			if !team {
				err = e.LoadPersonal(cmd.Context())
			}
			e.Close() // los valores ya están descifrados: la clave no hace falta
			if err != nil {
				return err
			}
			values, err := e.Values()
			if err != nil {
				return err
			}
			vars, err := environ(os.Environ(), values)
			if err != nil {
				return err
			}
			if !quiet {
				mine := ""
				if n := len(e.Personal); n > 0 {
					mine = fmt.Sprintf(" (%s: %s)", plural(n, "personal", "personales"), strings.Join(slices.Sorted(maps.Keys(e.Personal)), ", "))
				}
				fmt.Fprintf(os.Stderr, "zek: %s de %s · %s%s\n", plural(len(values), "secreto", "secretos"), e.Project, e.Slug, client.Clean(mine))
				if n := due(e.Secrets, time.Now()); n > 0 {
					fmt.Fprintf(os.Stderr, "zek: %s por renovar. Mira cuáles con: zek secrets list --env %s\n", plural(n, "secreto", "secretos"), client.Clean(e.Slug))
				}
			}
			return execute(args, vars)
		},
	}
	cmd.Flags().StringVarP(&env, "env", "e", "", "`entorno` (por defecto, el de .zek.json)")
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "no muestra de dónde salen los secretos")
	cmd.Flags().BoolVar(&team, "no-personal", false, "usa solo los valores del equipo")
	cmd.Flags().SetInterspersed(false) // tras el programa, todo son argumentos suyos
	return cmd
}

// environ añade los secretos a las variables actuales. Los secretos ganan.
func environ(base []string, values map[string]string) ([]string, error) {
	for k, v := range values {
		if !dotenv.ValidName(k) || strings.ContainsRune(v, 0) {
			return nil, fmt.Errorf("«%s» no puede usarse como variable de entorno", client.Clean(k))
		}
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

// renewSoon es con cuántos días de antelación se avisa de una renovación.
const renewSoon = 14

// renewal dice cuántos días faltan para renovar un secreto, si tiene fecha.
func renewal(s vault.Secret, now time.Time) (days int, ok bool) {
	d, err := time.Parse(time.DateOnly, s.RenewAt)
	if err != nil {
		return 0, false
	}
	y, m, day := now.Date()
	return int(d.Sub(time.Date(y, m, day, 0, 0, 0, 0, time.UTC)).Hours() / 24), true
}

// due cuenta los secretos que hay que renovar ya o en los próximos días.
func due(secrets []vault.Secret, now time.Time) (n int) {
	for _, s := range secrets {
		if days, ok := renewal(s, now); ok && days <= renewSoon {
			n++
		}
	}
	return n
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

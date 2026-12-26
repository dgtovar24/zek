package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/dotenv"
	"github.com/dgtovar24/zek/cli/internal/keyring"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

// readAll lee hasta 16 MiB. Pasado ese límite falla, en vez de subir una parte.
func readAll(r io.Reader) ([]byte, error) {
	const limit = 16 << 20
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && len(b) > limit {
		err = errors.New("la entrada supera los 16 MiB")
	}
	return b, err
}

// oneName admite solo el nombre: un valor en la línea de órdenes quedaría en el
// historial y a la vista de cualquiera que liste los procesos.
func oneName(c *cobra.Command, args []string) error {
	switch {
	case len(args) == 0:
		return errors.New("indica el nombre del secreto")
	case len(args) == 1 && !strings.Contains(args[0], "="):
		return nil
	case c.Name() == "set":
		return errors.New("el valor no se pasa como argumento, porque quedaría en el historial. Escríbelo cuando se pida o envíalo por la entrada estándar")
	}
	return atMost(1)(c, args)
}

func (a *app) secretsCmd() *cobra.Command {
	var env string
	cmd := &cobra.Command{Use: "secrets", Short: "Lista, lee, guarda y borra secretos", Args: atMost(0),
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() }}
	cmd.PersistentFlags().StringVarP(&env, "env", "e", "", "`entorno` (por defecto, el de .zek.json)")

	list := &cobra.Command{
		Use:   "list",
		Short: "Lista los nombres de los secretos, sin sus valores",
		Args:  atMost(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			e, err := a.open(cmd.Context(), env)
			if err != nil {
				return err
			}
			defer e.Close()
			if len(e.Secrets) == 0 {
				fmt.Fprintf(os.Stderr, "«%s» no tiene secretos.\n", e.Slug)
				return nil
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
			fmt.Fprintln(w, "NOMBRE\tVERSIÓN\tACTUALIZADO\tAUTOR") //nolint:errcheck // se comprueba en Flush
			for _, s := range e.Secrets {
				fmt.Fprintf(w, "%s\t%d\t%s\t%s\n", client.Clean(s.Key), s.Version, s.UpdatedAt.Local().Format("02/01/2006 15:04"), s.Author) //nolint:errcheck // ídem
			}
			return w.Flush()
		},
	}

	get := &cobra.Command{
		Use:     "get NOMBRE",
		Short:   "Escribe el valor de un secreto en la salida estándar",
		Example: "  zek secrets get TLS_CERT > cert.pem",
		Args:    oneName,
		RunE: func(cmd *cobra.Command, args []string) error {
			e, err := a.open(cmd.Context(), env)
			if err != nil {
				return err
			}
			defer e.Close()
			s := e.Find(args[0])
			if s == nil {
				return fmt.Errorf("«%s» no existe en %s", args[0], e.Slug)
			}
			// El salto final es solo para leerlo mejor: un archivo debe ser exacto.
			end := ""
			if isTerminal(os.Stdout) {
				end = "\n"
			}
			_, err = fmt.Print(s.Value + end)
			return err
		},
	}

	var setConfirm string
	set := &cobra.Command{
		Use:   "set NOMBRE",
		Short: "Crea o cambia un secreto",
		Long: `Pide el valor sin mostrarlo, o lo lee de la entrada estándar si está
redirigida (sin el salto de línea final). Nunca lo acepta como argumento.`,
		Example: "  zek secrets set API_KEY\n  zek secrets set TLS_CERT --env prod < cert.pem",
		Args:    oneName,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !dotenv.ValidName(args[0]) {
				return fmt.Errorf("«%s» no sirve como nombre: usa letras, números y guiones bajos", args[0])
			}
			return a.change(cmd.Context(), env, setConfirm, true, func(*vault.Env) ([]vault.Change, error) {
				value, err := a.value(args[0])
				if err == nil && value == "" {
					err = errors.New("no se ha recibido ningún valor")
				}
				return []vault.Change{{Key: args[0], Value: value}}, err
			})
		},
	}
	set.Flags().StringVar(&setConfirm, "confirm", "", "`nombre` del entorno protegido, para no preguntar")

	var delConfirm string
	var yes bool
	del := &cobra.Command{
		Use:     "delete NOMBRE...",
		Aliases: []string{"rm"},
		Short:   "Borra secretos y todo su historial",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("indica qué secretos borrar")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			slices.Sort(args)
			return a.change(cmd.Context(), env, delConfirm, yes, func(*vault.Env) ([]vault.Change, error) {
				var out []vault.Change
				for _, k := range slices.Compact(args) {
					out = append(out, vault.Change{Key: k, Delete: true})
				}
				return out, nil
			})
		},
	}
	del.Flags().BoolVarP(&yes, "yes", "y", false, "no pide confirmación")
	del.Flags().StringVar(&delConfirm, "confirm", "", "`nombre` del entorno protegido, para no preguntar")

	cmd.AddCommand(list, get, set, del)
	return cmd
}

// value lee el valor de un secreto: de la entrada estándar si está redirigida,
// y si no de la terminal, sin mostrarlo.
func (a *app) value(name string) (string, error) {
	if isTerminal(os.Stdin) {
		return a.tty.secret("Valor de " + name + ": ")
	}
	b, err := readAll(os.Stdin)
	defer clear(b)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"), nil
}

// change abre el entorno, muestra qué va a cambiar, pide las confirmaciones que
// falten y lo guarda todo en una operación.
func (a *app) change(ctx context.Context, env, confirm string, yes bool, build func(*vault.Env) ([]vault.Change, error)) error {
	e, err := a.open(ctx, env)
	if err != nil {
		return err
	}
	defer e.Close()
	if !e.CanWrite {
		return fmt.Errorf("solo tienes permiso de lectura en «%s»", e.Slug)
	}
	changes, err := build(e)
	if err != nil {
		return err
	}
	p, err := e.Plan(changes)
	if err != nil {
		return err
	}
	if p.Empty() {
		fmt.Fprintf(os.Stderr, "«%s» ya está al día.\n", e.Slug)
		return nil
	}
	if !yes {
		for _, g := range []struct {
			sign string
			keys []string
		}{{"+", p.Create}, {"~", p.Update}, {"-", p.Delete}} {
			for _, k := range g.keys {
				fmt.Fprintf(os.Stderr, "  %s %s\n", g.sign, client.Clean(k))
			}
		}
	}
	switch {
	case e.Protected && confirm == "":
		if confirm, err = a.tty.ask(fmt.Sprintf("«%s» está protegido. Escribe su nombre para confirmar: ", e.Slug)); errors.Is(err, errNoTerminal) {
			return fmt.Errorf("«%s» está protegido: confirma con --confirm %[1]s", e.Slug)
		} else if err != nil {
			return err
		}
	case !e.Protected && !yes:
		s, err := a.tty.ask(fmt.Sprintf("¿Aplicar %s en %s · %s? [s/N] ", plural(len(p.Create)+len(p.Update)+len(p.Delete), "cambio", "cambios"), e.Project, e.Slug))
		if errors.Is(err, errNoTerminal) {
			return errors.New("sin terminal interactiva hay que confirmar con --yes")
		} else if err != nil {
			return err
		}
		if !slices.Contains([]string{"s", "si", "sí"}, strings.ToLower(s)) {
			return errors.New("cancelado, no se ha cambiado nada")
		}
	}
	if e.Protected && confirm != e.Slug {
		return errors.New("el nombre no coincide, no se ha cambiado nada")
	}
	if err := e.Apply(ctx, p, confirm); err != nil {
		return err
	}
	var done []string
	for _, g := range []struct {
		n         int
		one, many string
	}{{len(p.Create), "creado", "creados"}, {len(p.Update), "actualizado", "actualizados"}, {len(p.Delete), "borrado", "borrados"}} {
		if g.n > 0 {
			done = append(done, plural(g.n, g.one, g.many))
		}
	}
	fmt.Fprintf(os.Stderr, "%s · %s: %s.\n", e.Project, e.Slug, strings.Join(done, ", "))
	return nil
}

func (a *app) pushCmd() *cobra.Command {
	var env, confirm string
	var keep, prune, yes bool
	cmd := &cobra.Command{
		Use:   "push [archivo]",
		Short: "Sube un archivo .env a un entorno",
		Long: `Cifra en este equipo las variables de un archivo .env (o de la entrada
estándar con -) y las guarda de una vez. Antes enseña qué va a cambiar.`,
		Example: "  zek push .env.local --env dev",
		Args:    atMost(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			file := ".env"
			if len(args) == 1 {
				file = args[0]
			}
			entries, err := readEnv(file)
			if err != nil {
				return err
			}
			return a.change(cmd.Context(), env, confirm, yes, func(e *vault.Env) ([]vault.Change, error) {
				var out []vault.Change
				in := map[string]bool{}
				for _, x := range entries {
					in[x.Key] = true
					if !keep || e.Find(x.Key) == nil {
						out = append(out, vault.Change{Key: x.Key, Value: x.Value})
					}
				}
				if prune {
					for _, s := range e.Secrets {
						if !in[s.Key] {
							in[s.Key] = true // una vez aunque esté repetida
							out = append(out, vault.Change{Key: s.Key, Delete: true})
						}
					}
				}
				return out, nil
			})
		},
	}
	f := cmd.Flags()
	f.StringVarP(&env, "env", "e", "", "`entorno` (por defecto, el de .zek.json)")
	f.BoolVar(&keep, "keep-existing", false, "solo añade las que faltan, sin cambiar las que ya existen")
	f.BoolVar(&prune, "prune", false, "borra del entorno las que no están en el archivo")
	f.BoolVarP(&yes, "yes", "y", false, "no pide confirmación")
	f.StringVar(&confirm, "confirm", "", "`nombre` del entorno protegido, para no preguntar")
	return cmd
}

func readEnv(file string) ([]dotenv.Entry, error) {
	in := os.Stdin
	if file != "-" {
		f, err := os.Open(file) //nolint:gosec // lo elige la persona
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("no existe el archivo %s", file)
		} else if err != nil {
			return nil, err
		}
		defer f.Close() //nolint:errcheck // solo lectura
		in = f
	}
	b, err := readAll(in)
	defer clear(b)
	if err != nil {
		return nil, err
	}
	entries, invalid := dotenv.Parse(string(b))
	if len(invalid) > 0 {
		return nil, fmt.Errorf("no se entienden estas líneas de %s: %v. No se ha subido nada", file, invalid)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%s no tiene ninguna variable", file)
	}
	return entries, nil
}

func (a *app) pullCmd() *cobra.Command {
	var env, format, output string
	var force bool
	cmd := &cobra.Command{
		Use:   "pull",
		Short: "Descarga un entorno como .env o JSON",
		Long: `Escribe los secretos en claro en la salida estándar o en un archivo 0600.
Para ejecutar programas es mejor «zek run», que no deja copias en disco.`,
		Args: atMost(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if format != "env" && format != "json" {
				return errors.New("--format admite env o json")
			}
			if output != "" && !force {
				if _, err := os.Lstat(output); err == nil {
					return fmt.Errorf("%s ya existe. Usa --force para reemplazarlo", output)
				}
			}
			e, err := a.open(cmd.Context(), env)
			if err != nil {
				return err
			}
			defer e.Close()
			b, err := render(e.Secrets, format)
			if err != nil {
				return err
			}
			defer clear(b)
			if output == "" {
				_, err = os.Stdout.Write(b)
				return err
			}
			if output, err = filepath.Abs(output); err != nil {
				return err
			}
			if err := keyring.WriteFile(output, b); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "%s en claro en %s. Bórralo cuando no lo necesites.\n", plural(len(e.Secrets), "secreto", "secretos"), output)
			if tracked(output) {
				fmt.Fprintln(os.Stderr, "Atención: git no ignora ese archivo. Añádelo a .gitignore para no publicarlo.")
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVarP(&env, "env", "e", "", "`entorno` (por defecto, el de .zek.json)")
	f.StringVar(&format, "format", "env", "`formato`: env o json")
	f.StringVarP(&output, "output", "o", "", "`archivo` de destino (por defecto, la salida estándar)")
	f.BoolVar(&force, "force", false, "reemplaza el archivo si existe")
	return cmd
}

func render(secrets []vault.Secret, format string) ([]byte, error) {
	if format == "json" {
		m := map[string]string{}
		for _, s := range secrets {
			m[s.Key] = s.Value
		}
		b, err := json.MarshalIndent(m, "", "  ")
		return append(b, '\n'), err
	}
	entries := make([]dotenv.Entry, len(secrets))
	for i, s := range secrets {
		if !dotenv.ValidName(s.Key) {
			return nil, fmt.Errorf("«%s» no puede escribirse en un .env. Prueba con --format json", client.Clean(s.Key))
		}
		entries[i] = dotenv.Entry{Key: s.Key, Value: s.Value}
	}
	return []byte(dotenv.Format(entries)), nil
}

// tracked indica si el archivo está en un repositorio git que no lo ignora.
func tracked(path string) bool {
	err := exec.Command("git", "-C", filepath.Dir(path), "check-ignore", "-q", path).Run() //nolint:gosec // argumentos fijos y una ruta propia
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

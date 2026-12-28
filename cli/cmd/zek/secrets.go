package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/dotenv"
	"github.com/dgtovar24/zek/cli/internal/keyring"
	"github.com/dgtovar24/zek/cli/internal/refs"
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
			if err := e.LoadPersonal(cmd.Context()); err != nil {
				return err
			}
			if len(e.Secrets)+len(e.Personal) == 0 {
				fmt.Fprintf(os.Stderr, "«%s» no tiene secretos.\n", e.Slug)
				return nil
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
			fmt.Fprintln(w, "NOMBRE\tVERSIÓN\tACTUALIZADO\tAUTOR\tRENOVAR\tPERSONAL") //nolint:errcheck // se comprueba en Flush
			for _, s := range e.Secrets {
				mine := ""
				if _, ok := e.Personal[s.Key]; ok {
					mine = "sí"
				}
				fmt.Fprintf(w, "%s\t%d\t%s\t%s\t%s\t%s\n", client.Clean(s.Key), s.Version, s.UpdatedAt.Local().Format("02/01/2006 15:04"), s.Author, renewText(s, time.Now()), mine) //nolint:errcheck // ídem
			}
			for _, k := range slices.Sorted(maps.Keys(e.Personal)) {
				if e.Find(k) == nil {
					fmt.Fprintf(w, "%s\t-\t-\t-\t\tsolo tuyo\n", client.Clean(k)) //nolint:errcheck // ídem
				}
			}
			return w.Flush()
		},
	}

	var getRaw, getPersonal bool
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
			if getPersonal {
				if err := e.LoadPersonal(cmd.Context()); err != nil {
					return err
				}
			}
			raw := e.Raw()
			value, ok := raw[args[0]]
			if !ok {
				return fmt.Errorf("«%s» no existe en %s", args[0], e.Slug)
			}
			if !getRaw {
				if value, err = refs.New(raw).Get(args[0]); err != nil {
					return err
				}
			}
			// El salto final es solo para leerlo mejor: un archivo debe ser exacto.
			end := ""
			if isTerminal(os.Stdout) {
				end = "\n"
			}
			_, err = fmt.Print(value + end)
			return err
		},
	}

	get.Flags().BoolVar(&getRaw, "raw", false, "no resuelve las referencias a otros secretos")
	get.Flags().BoolVar(&getPersonal, "personal", false, "usa tu valor personal si lo tienes")

	setOpts := saveOptions{yes: true}
	var setPersonal bool
	var renewAt string
	set := &cobra.Command{
		Use:   "set NOMBRE",
		Short: "Crea o cambia un secreto",
		Long: `Pide el valor sin mostrarlo, o lo lee de la entrada estándar si está
redirigida (sin el salto de línea final). Nunca lo acepta como argumento.

Con --personal el valor es solo para ti: sustituye al del equipo cuando usas
«zek run», sin que nadie más lo vea. Un valor puede usar otros secretos del
mismo entorno con ${{NOMBRE}}.`,
		Example: "  zek secrets set API_KEY\n  zek secrets set TLS_CERT --env prod < cert.pem\n  zek secrets set DATABASE_URL --personal",
		Args:    oneName,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !dotenv.ValidName(args[0]) {
				return fmt.Errorf("«%s» no sirve como nombre: usa letras, números y guiones bajos", args[0])
			}
			var renew *string
			if cmd.Flags().Changed("renew-at") {
				if _, err := time.Parse(time.DateOnly, renewAt); err != nil && renewAt != "" {
					return errors.New("--renew-at lleva una fecha como 2027-03-31, o nada (\"\") para quitarla")
				}
				renew = &renewAt
			}
			read := func() (string, error) {
				value, err := a.value(args[0])
				if err == nil && value == "" {
					err = errors.New("no se ha recibido ningún valor")
				}
				return value, err
			}
			if setPersonal {
				if renew != nil {
					return errors.New("--renew-at es para los secretos del equipo, no para los personales")
				}
				return a.changePersonal(cmd.Context(), env, func(mine map[string]string) error {
					value, err := read()
					mine[args[0]] = value
					return err
				})
			}
			return a.change(cmd.Context(), env, setOpts, func(e *vault.Env) ([]vault.Change, error) {
				value, err := read()
				if s := e.Find(args[0]); s != nil && renew == nil && due([]vault.Secret{*s}, time.Now()) > 0 {
					fmt.Fprintf(os.Stderr, "Sigue marcado para renovar el %s. Cambia la fecha con --renew-at.\n", s.RenewAt)
				}
				return []vault.Change{{Key: args[0], Value: value, RenewAt: renew}}, err
			})
		},
	}
	setOpts.flags(set)
	set.Flags().BoolVar(&setPersonal, "personal", false, "guarda un valor solo para ti")
	set.Flags().StringVar(&renewAt, "renew-at", "", "`fecha` en la que habrá que renovarlo (AAAA-MM-DD)")

	var delOpts saveOptions
	var delPersonal bool
	del := &cobra.Command{
		Use:     "delete NOMBRE...",
		Aliases: []string{"rm"},
		Short:   "Envía secretos a la papelera, donde duran 30 días",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("indica qué secretos borrar")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			slices.Sort(args)
			if delPersonal {
				return a.changePersonal(cmd.Context(), env, func(mine map[string]string) error {
					for _, k := range args {
						if _, ok := mine[k]; !ok {
							return fmt.Errorf("no tienes un valor personal para «%s»", k)
						}
					}
					for _, k := range args {
						delete(mine, k)
					}
					return nil
				})
			}
			return a.change(cmd.Context(), env, delOpts, func(*vault.Env) ([]vault.Change, error) {
				var out []vault.Change
				for _, k := range slices.Compact(args) {
					out = append(out, vault.Change{Key: k, Delete: true})
				}
				return out, nil
			})
		},
	}
	delOpts.flags(del)
	del.Flags().BoolVarP(&delOpts.yes, "yes", "y", false, "no pide confirmación")
	del.Flags().BoolVar(&delPersonal, "personal", false, "borra solo tus valores personales")

	trash := &cobra.Command{
		Use:   "trash",
		Short: "Lista los secretos borrados que aún se pueden restaurar",
		Args:  atMost(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			e, err := a.open(cmd.Context(), env)
			if err != nil {
				return err
			}
			defer e.Close()
			in, err := e.Trash(cmd.Context())
			if err != nil {
				return err
			}
			if len(in) == 0 {
				fmt.Fprintf(os.Stderr, "La papelera de «%s» está vacía.\n", e.Slug)
				return nil
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
			fmt.Fprintln(w, "NOMBRE\tBORRADO\tPOR\tDESAPARECE") //nolint:errcheck // se comprueba en Flush
			for _, s := range in {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", client.Clean(s.Key), s.DeletedAt.Local().Format("02/01/2006 15:04"), s.DeletedBy, s.PurgeAt.Local().Format("02/01/2006")) //nolint:errcheck // ídem
			}
			return w.Flush()
		},
	}

	restoreOpts := saveOptions{yes: true}
	restore := &cobra.Command{
		Use:   "restore NOMBRE...",
		Short: "Recupera secretos de la papelera",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("indica qué secretos restaurar")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			e, err := a.open(cmd.Context(), env)
			if err != nil {
				return err
			}
			defer e.Close()
			in, err := e.Trash(cmd.Context())
			if err != nil {
				return err
			}
			slices.Sort(args)
			p, err := e.PlanRestore(in, slices.Compact(args))
			if err != nil {
				return err
			}
			return a.save(cmd.Context(), e, p, restoreOpts)
		},
	}
	restoreOpts.flags(restore)

	cmd.AddCommand(list, get, set, del, trash, restore)
	return cmd
}

// renewText resume la fecha de renovación para la lista.
func renewText(s vault.Secret, now time.Time) string {
	days, ok := renewal(s, now)
	switch {
	case !ok:
		return ""
	case days < 0:
		return s.RenewAt + " (vencido)"
	case days <= renewSoon:
		return s.RenewAt + " (pronto)"
	}
	return s.RenewAt
}

// changePersonal cambia los valores personales de quien usa la CLI.
func (a *app) changePersonal(ctx context.Context, env string, fn func(map[string]string) error) error {
	e, err := a.open(ctx, env)
	if err != nil {
		return err
	}
	defer e.Close()
	if a.token != nil {
		return vault.ErrOnlyPeople
	}
	if err := e.LoadPersonal(ctx); err != nil {
		return err
	}
	if err := fn(e.Personal); err != nil {
		return err
	}
	if err := e.SavePersonal(ctx); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s · %s: guardado solo para ti. Ahora tienes %s.\n", e.Project, e.Slug, plural(len(e.Personal), "valor personal", "valores personales"))
	return nil
}

// saveOptions son las confirmaciones que se pueden dar por adelantado.
type saveOptions struct {
	confirm, message string
	yes              bool
}

func (o *saveOptions) flags(c *cobra.Command) {
	c.Flags().StringVar(&o.confirm, "confirm", "", "`nombre` del entorno protegido, para no preguntar")
	c.Flags().StringVarP(&o.message, "message", "m", "", "`motivo` del cambio, si otra persona tiene que aprobarlo")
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
func (a *app) change(ctx context.Context, env string, o saveOptions, build func(*vault.Env) ([]vault.Change, error)) error {
	e, err := a.open(ctx, env)
	if err != nil {
		return err
	}
	defer e.Close()
	if err := writable(e); err != nil {
		return err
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
	return a.save(ctx, e, p, o)
}

// writable avisa antes de pedir valores si no se va a poder guardar.
func writable(e *vault.Env) error {
	if !e.CanWrite {
		return fmt.Errorf("solo tienes permiso de lectura en «%s»", e.Slug)
	}
	if e.Approval && !e.CanPropose() {
		return fmt.Errorf("«%s» exige que otra persona apruebe los cambios, y un Service Token no puede proponerlos", e.Slug)
	}
	return nil
}

// save pide las confirmaciones que falten y guarda el plan, o lo envía como
// propuesta si el entorno exige aprobación.
func (a *app) save(ctx context.Context, e *vault.Env, p *vault.Plan, o saveOptions) (err error) {
	if err := writable(e); err != nil {
		return err
	}
	confirm := o.confirm
	if !o.yes {
		for _, g := range []struct {
			sign string
			keys []string
		}{{"+", p.Create}, {"~", p.Update}, {"-", p.Delete}, {"↺", p.Restore}} {
			for _, k := range g.keys {
				fmt.Fprintf(os.Stderr, "  %s %s\n", g.sign, client.Clean(k))
			}
		}
	}
	question := "¿Aplicar %s en %s · %s? [s/N] "
	if e.Approval {
		question = "¿Proponer %s en %s · %s? [s/N] "
	}
	switch {
	case e.Protected && !e.Approval && confirm == "":
		if confirm, err = a.tty.ask(fmt.Sprintf("«%s» está protegido. Escribe su nombre para confirmar: ", e.Slug)); errors.Is(err, errNoTerminal) {
			return fmt.Errorf("«%s» está protegido: confirma con --confirm %[1]s", e.Slug)
		} else if err != nil {
			return err
		}
	case (!e.Protected || e.Approval) && !o.yes:
		s, err := a.tty.ask(fmt.Sprintf(question, plural(p.Count(), "cambio", "cambios"), e.Project, e.Slug))
		if errors.Is(err, errNoTerminal) {
			return errors.New("sin terminal interactiva hay que confirmar con --yes")
		} else if err != nil {
			return err
		}
		if !slices.Contains([]string{"s", "si", "sí"}, strings.ToLower(s)) {
			return errors.New("cancelado, no se ha cambiado nada")
		}
	}
	if e.Approval {
		if err := e.Propose(ctx, p, o.message); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "%s · %s: propuesta enviada con %s. Se aplicará cuando la apruebe otra persona en la web.\n", e.Project, e.Slug, plural(p.Count(), "cambio", "cambios"))
		return nil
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
	}{{len(p.Create), "creado", "creados"}, {len(p.Update), "actualizado", "actualizados"}, {len(p.Delete), "a la papelera", "a la papelera"}, {len(p.Restore), "restaurado", "restaurados"}} {
		if g.n > 0 {
			done = append(done, plural(g.n, g.one, g.many))
		}
	}
	fmt.Fprintf(os.Stderr, "%s · %s: %s.\n", e.Project, e.Slug, strings.Join(done, ", "))
	return nil
}

func (a *app) pushCmd() *cobra.Command {
	var env string
	var keep, prune bool
	var opts saveOptions
	cmd := &cobra.Command{
		Use:   "push [archivo]",
		Short: "Sube un archivo .env a un entorno",
		Long: `Cifra en este equipo las variables de un archivo .env (o de la entrada
estándar con -) y las guarda de una vez. Antes enseña qué va a cambiar.

Un secreto hecho con referencias se deja como está si el archivo trae el mismo
resultado.`,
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
			return a.change(cmd.Context(), env, opts, func(e *vault.Env) ([]vault.Change, error) {
				var out []vault.Change
				now := refs.New(e.Raw())
				in := map[string]bool{}
				for _, x := range entries {
					in[x.Key] = true
					if e.Find(x.Key) != nil {
						// Lo que viene de «zek pull» trae las referencias resueltas:
						// no se cambia una referencia por su propio resultado.
						if v, err := now.Get(x.Key); keep || err == nil && v == x.Value {
							continue
						}
					}
					out = append(out, vault.Change{Key: x.Key, Value: x.Value})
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
	f.BoolVarP(&opts.yes, "yes", "y", false, "no pide confirmación")
	opts.flags(cmd)
	return cmd
}

func readEnv(file string) ([]dotenv.Entry, error) {
	in := os.Stdin
	if file != "-" {
		f, err := os.Open(file)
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
	var force, raw, personal bool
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
			if personal {
				if err := e.LoadPersonal(cmd.Context()); err != nil {
					return err
				}
			}
			values := e.Raw()
			if !raw {
				if values, err = e.Values(); err != nil {
					return err
				}
			}
			b, err := render(values, format)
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
			fmt.Fprintf(os.Stderr, "%s en claro en %s. Bórralo cuando no lo necesites.\n", plural(len(values), "secreto", "secretos"), output)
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
	f.BoolVar(&raw, "raw", false, "no resuelve las referencias a otros secretos")
	f.BoolVar(&personal, "personal", false, "incluye tus valores personales")
	return cmd
}

func render(values map[string]string, format string) ([]byte, error) {
	if format == "json" {
		b, err := json.MarshalIndent(values, "", "  ")
		return append(b, '\n'), err
	}
	entries := make([]dotenv.Entry, 0, len(values))
	for _, k := range slices.Sorted(maps.Keys(values)) {
		if !dotenv.ValidName(k) {
			return nil, fmt.Errorf("«%s» no puede escribirse en un .env. Prueba con --format json", client.Clean(k))
		}
		entries = append(entries, dotenv.Entry{Key: k, Value: values[k]})
	}
	return []byte(dotenv.Format(entries)), nil
}

// tracked indica si el archivo está en un repositorio git que no lo ignora.
func tracked(path string) bool {
	err := exec.Command("git", "-C", filepath.Dir(path), "check-ignore", "-q", path).Run() //nolint:gosec // argumentos fijos y una ruta propia
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

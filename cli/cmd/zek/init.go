package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
)

func (a *app) initCmd() *cobra.Command {
	var org, name, env string
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Vincula esta carpeta a un proyecto",
		Long: `Crea .zek.json con el servidor, el proyecto y el entorno por defecto.
No contiene secretos: puedes subirlo a git para que lo use todo el equipo.`,
		Args: atMost(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, err := os.Stat(projectFile); err == nil && !force {
				return fmt.Errorf("%s ya existe. Usa --force para reemplazarlo", projectFile)
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			ctx := cmd.Context()
			v, err := a.unlock(ctx, nil)
			if err != nil {
				return err
			}
			orgs := v.Me.Orgs
			if len(orgs) == 0 {
				return errors.New("no perteneces a ninguna organización")
			}
			names := make([]string, len(orgs))
			for i, o := range orgs {
				names[i] = o.Name
			}
			i, err := a.pick("Organización", "--org", names, org)
			if err != nil {
				return err
			}
			o := orgs[i]
			projects, err := v.Projects(ctx, o.ID)
			if err != nil {
				return err
			}
			if len(projects) == 0 {
				return fmt.Errorf("no tienes proyectos en %s. Crea uno en %s", client.Clean(o.Name), a.server)
			}
			names = make([]string, len(projects))
			for i, p := range projects {
				names[i] = p.Name
			}
			if i, err = a.pick("Proyecto", "--project", names, name); err != nil {
				return err
			}
			p, err := v.Project(ctx, o.ID, projects[i].ID)
			if err != nil {
				return err
			}
			if len(p.Environments) == 0 {
				return fmt.Errorf("no tienes acceso a ningún entorno de %s", client.Clean(p.Name))
			}
			// Por defecto, el primero sin proteger: producción se pide a mano.
			e := slices.IndexFunc(p.Environments, func(x client.Environment) bool { return x.Slug == env || (env == "" && !x.Protected) })
			switch {
			case e < 0 && env != "":
				return fmt.Errorf("«%s» no existe en %s", env, client.Clean(p.Name))
			case e >= 0:
				env = p.Environments[e].Slug
			}
			b, err := json.MarshalIndent(project{a.server, o.ID, p.ID, p.Name, env}, "", "  ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(projectFile, append(b, '\n'), 0o644); err != nil { //nolint:gosec // no lleva secretos y lo lee todo el equipo
				return err
			}
			fmt.Printf("Carpeta vinculada a %s.\n", client.Clean(p.Name))
			if env == "" {
				fmt.Println("Todos los entornos están protegidos, así que indica siempre cuál con --env.")
				return nil
			}
			fmt.Printf("Entorno por defecto: %s\n\n  zek run -- npm run dev\n", client.Clean(env))
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&org, "org", "", "`nombre` de la organización")
	f.StringVar(&name, "project", "", "`nombre` del proyecto")
	f.StringVar(&env, "env", "", "`entorno` por defecto")
	f.BoolVar(&force, "force", false, "reemplaza un .zek.json existente")
	return cmd
}

// pick elige por nombre si se indicó, y si no pregunta.
func (a *app) pick(what, flag string, names []string, want string) (int, error) {
	if want == "" {
		i, err := a.tty.choose(what, names)
		if errors.Is(err, errNoTerminal) {
			err = fmt.Errorf("hay varias opciones: indica %s", flag)
		}
		return i, err
	}
	found := -1
	for i, n := range names {
		if strings.EqualFold(n, want) {
			if found >= 0 {
				return 0, fmt.Errorf("hay más de una opción llamada «%s»: ejecuta la orden sin %s y elige de la lista", want, flag)
			}
			found = i
		}
	}
	if found < 0 {
		return 0, fmt.Errorf("«%s» no existe o no tienes acceso", want)
	}
	return found, nil
}

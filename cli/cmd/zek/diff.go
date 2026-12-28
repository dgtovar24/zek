package main

import (
	"errors"
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

func (a *app) diffCmd() *cobra.Command {
	var code bool
	cmd := &cobra.Command{
		Use:   "diff ENTORNO_A ENTORNO_B",
		Short: "Compara qué secretos tienen dos entornos, sin enseñar valores",
		Long: `Dice qué secretos faltan en cada entorno y cuáles tienen un valor distinto.
Compara lo que se guardó, sin resolver referencias, y no tiene en cuenta los
valores personales. Nunca muestra valores.`,
		Example: "  zek diff dev prod\n  zek diff staging prod --exit-code",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("indica dos entornos: zek diff dev prod")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.serviceToken(); err != nil {
				return err
			}
			if a.token != nil {
				return vault.ErrOnlyPeople // un token solo abre un entorno
			}
			p, err := findProject()
			if err != nil {
				return err
			}
			v, info, err := a.project(cmd.Context(), p)
			if err != nil {
				return err
			}
			var raw [2]map[string]string
			for i, slug := range args {
				e, err := v.Open(cmd.Context(), p.OrgID, info, slug)
				if err != nil {
					return err
				}
				raw[i] = e.Raw()
				e.Close()
			}
			d := compare(raw[0], raw[1])
			for _, g := range []struct {
				title, sign string
				keys        []string
			}{{"Solo en " + args[0], "+", d.onlyA}, {"Solo en " + args[1], "-", d.onlyB}, {"Con valores distintos", "~", d.changed}} {
				if len(g.keys) == 0 {
					continue
				}
				fmt.Printf("%s:\n", g.title)
				for _, k := range g.keys {
					fmt.Printf("  %s %s\n", g.sign, client.Clean(k))
				}
			}
			fmt.Printf("%s.\n", plural(d.same, "secreto igual en los dos", "secretos iguales en los dos"))
			if code && len(d.onlyA)+len(d.onlyB)+len(d.changed) > 0 {
				return exitCode(1)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&code, "exit-code", false, "termina con el código 1 si hay diferencias")
	return cmd
}

type difference struct {
	onlyA, onlyB, changed []string
	same                  int
}

func compare(a, b map[string]string) (d difference) {
	for k, v := range a {
		switch w, ok := b[k]; {
		case !ok:
			d.onlyA = append(d.onlyA, k)
		case v != w:
			d.changed = append(d.changed, k)
		default:
			d.same++
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			d.onlyB = append(d.onlyB, k)
		}
	}
	slices.Sort(d.onlyA)
	slices.Sort(d.onlyB)
	slices.Sort(d.changed)
	return d
}

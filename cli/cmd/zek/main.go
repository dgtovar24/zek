// Comando zek: ejecuta programas con sus secretos en memoria y gestiona los
// entornos de Zek desde la terminal. Cifra y descifra siempre en local.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
)

// version la fija el enlazador al publicar.
var version = ""

func main() {
	harden()
	if version == "" {
		version = "dev"
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
			version = info.Main.Version
		}
	}
	a := newApp()
	err := a.root().ExecuteContext(context.Background())
	var exit exitCode
	switch {
	case err == nil:
	case errors.As(err, &exit):
		os.Exit(int(exit))
	default:
		fmt.Fprintln(os.Stderr, "zek: "+a.explain(err))
		os.Exit(1)
	}
}

// exitCode devuelve al sistema el mismo código que el programa ejecutado.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("terminó con el código %d", int(e)) }

// explain añade qué hacer cuando el mensaje del servidor no basta.
func (a *app) explain(err error) string {
	msg := err.Error()
	switch {
	case client.IsCode(err, "unauthorized") && a.token != nil:
		return "el Service Token no es válido, ha caducado o se ha revocado. Crea otro en la web"
	case client.IsCode(err, "unauthorized"), client.IsCode(err, "session_expired"):
		return fmt.Sprintf("tu sesión ha terminado. Vuelve a entrar con: zek login %s", a.server)
	case client.IsCode(err, "approval_required"):
		return "el entorno exige que otra persona apruebe los cambios. Vuelve a intentarlo para enviarlo como propuesta"
	case client.IsCode(err, "stale"):
		return msg + " No se ha guardado nada."
	}
	return msg
}

func (a *app) root() *cobra.Command {
	root := &cobra.Command{
		Use:   "zek",
		Short: "Secretos cifrados de extremo a extremo para tus aplicaciones",
		Long: `zek ejecuta tus programas con sus secretos en memoria, sin archivos .env.
Los secretos se cifran y descifran en este equipo: el servidor nunca los ve.

Para empezar:
  zek login https://zek.ejemplo.com
  zek init
  zek run -- npm run dev

En CI/CD define ZEK_SERVER y ZEK_TOKEN (o ZEK_TOKEN_FILE) y usa zek run.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("la orden «%s» no existe. Consulta «zek --help»", args[0])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.PersistentFlags().StringVar(&a.caCert, "ca-cert", os.Getenv("ZEK_CA_CERT"), "`archivo` PEM de la única autoridad en la que confiar (o ZEK_CA_CERT)")
	root.AddCommand(a.loginCmd(), a.logoutCmd(), a.statusCmd(), a.initCmd(), a.runCmd(), a.secretsCmd(), a.pullCmd(), a.pushCmd(), a.diffCmd(), a.scanCmd())
	root.CompletionOptions.HiddenDefaultCmd = true
	root.SetHelpCommand(&cobra.Command{Hidden: true})
	root.SetUsageTemplate(usage)
	root.SetVersionTemplate("zek {{.Version}}\n")
	root.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return fmt.Errorf("opción no válida (%w). Consulta «%s --help»", err, c.CommandPath())
	})
	root.AddCommand(a.mcpCmd())
	spanish(root)
	return root
}

func spanish(c *cobra.Command) {
	c.DisableFlagsInUseLine = true
	c.InitDefaultHelpFlag()
	c.Flags().Lookup("help").Usage = "muestra esta ayuda"
	if c.Version != "" {
		c.InitDefaultVersionFlag()
		c.Flags().Lookup("version").Usage = "muestra la versión"
	}
	for _, sub := range c.Commands() {
		spanish(sub)
	}
}

const usage = `Uso:{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [orden]{{end}}{{if .HasExample}}

Ejemplos:
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}

Órdenes:{{range .Commands}}{{if .IsAvailableCommand}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Opciones:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

Opciones comunes:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}
`

func atMost(n int) cobra.PositionalArgs {
	return func(c *cobra.Command, args []string) error {
		if len(args) > n {
			return fmt.Errorf("sobra «%s». Uso: %s", args[n], c.UseLine())
		}
		return nil
	}
}

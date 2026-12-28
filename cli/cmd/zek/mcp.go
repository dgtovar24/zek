package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/dotenv"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

func (a *app) mcpCmd() *cobra.Command {
	var dir string
	var envs []string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Servidor MCP: enseña a un agente de IA los nombres de los secretos",
		Long: `Servidor MCP por la entrada y la salida estándar. Lo arranca el agente de IA
(Claude Code, Cursor, VS Code…), no una persona.

El agente ve qué entornos hay y cómo se llaman sus secretos. Nunca recibe
valores, comentarios ni etiquetas, y no puede cambiar nada.

Si el agente también puede ejecutar órdenes en este equipo, podría leer los
valores con zek run o zek secrets get: eso se limita en sus propios permisos.`,
		Example: "  claude mcp add zek -- zek mcp\n  claude mcp add zek -- zek mcp --env dev --env staging",
		Args:    atMost(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if dir != "" {
				if err := os.Chdir(dir); err != nil {
					return err
				}
			}
			// La consola, si la hay, es del agente: no se puede preguntar en ella.
			a.tty.off, a.agent = true, "+mcp"
			return (&agentServer{app: a, allowed: envs}).server().Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "`carpeta` del proyecto (por defecto, la actual)")
	cmd.Flags().StringSliceVarP(&envs, "env", "e", nil, "`entorno` que puede ver el agente; se puede repetir (por defecto, todos los tuyos)")
	return cmd
}

// agentServer atiende a un agente de IA. Todo lo que devuelve sale de los tipos
// de este archivo, y ninguno tiene dónde poner un valor.
type agentServer struct {
	app     *app
	allowed []string
	mu      sync.Mutex // app no admite peticiones simultáneas
}

type environmentInfo struct {
	Name      string `json:"name" jsonschema:"nombre del entorno, el que se usa en las demás herramientas"`
	Default   bool   `json:"default" jsonschema:"si es el que se usa cuando no se indica otro"`
	Protected bool   `json:"protected" jsonschema:"si está protegido, como suele estarlo producción"`
	HasAccess bool   `json:"has_access" jsonschema:"si la persona tiene la clave que lo abre"`
}

type environmentsOut struct {
	Project      string            `json:"project"`
	Environments []environmentInfo `json:"environments"`
}

type secretsIn struct {
	Environment string `json:"environment,omitempty" jsonschema:"entorno; si se omite, el de la carpeta"`
}

type secretInfo struct {
	Name      string    `json:"name"`
	Version   uint32    `json:"version" jsonschema:"sube cada vez que cambia el valor"`
	UpdatedAt time.Time `json:"updated_at"`
}

type secretsOut struct {
	Project     string       `json:"project"`
	Environment string       `json:"environment"`
	Secrets     []secretInfo `json:"secrets"`
	Hidden      int          `json:"hidden,omitempty" jsonschema:"secretos omitidos porque su nombre no es el de una variable de entorno"`
}

type compareIn struct {
	A string `json:"a" jsonschema:"primer entorno"`
	B string `json:"b" jsonschema:"segundo entorno"`
}

type compareOut struct {
	OnlyInA []string `json:"only_in_a" jsonschema:"nombres que faltan en b"`
	OnlyInB []string `json:"only_in_b" jsonschema:"nombres que faltan en a"`
	InBoth  []string `json:"in_both" jsonschema:"nombres que están en los dos; sus valores pueden ser distintos"`
}

const agentInstructions = `Zek guarda los secretos de este proyecto cifrados de extremo a extremo. Aquí solo puedes ver sus nombres.
- No hay forma de obtener un valor desde estas herramientas, y no debes buscarlo por otro camino: no ejecutes zek secrets get, zek pull ni nada que imprima el entorno.
- Para usar un secreto, léelo en el código como variable de entorno y arranca el programa con: zek run -- programa
- Si falta un secreto, pide a la persona que lo cree con: zek secrets set NOMBRE. No le pidas el valor.`

func (s *agentServer) server() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "zek", Title: "Zek", Version: version},
		&mcp.ServerOptions{Instructions: agentInstructions, Capabilities: &mcp.ServerCapabilities{}})
	addTool(s, srv, "list_environments", "Entornos del proyecto",
		"Lista los entornos del proyecto de esta carpeta (dev, staging, prod…).", s.environments)
	addTool(s, srv, "list_secrets", "Nombres de los secretos",
		"Lista los nombres de los secretos de un entorno, sin sus valores. Sirve para saber qué variables de entorno tendrá el programa con «zek run».", s.secrets)
	addTool(s, srv, "compare_environments", "Comparar entornos",
		"Compara qué nombres de secretos hay en dos entornos, para encontrar los que faltan en uno. No compara valores.", s.compare)
	return srv
}

// addTool registra una herramienta de solo lectura. Atiende las peticiones de
// una en una y explica los errores igual que el resto de la CLI.
func addTool[In, Out any](s *agentServer, srv *mcp.Server, name, title, description string, fn func(context.Context, In) (Out, error)) {
	closed := false
	mcp.AddTool(srv, &mcp.Tool{Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closed}},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			out, err := fn(ctx, in)
			if err != nil {
				err = errors.New(client.Clean(s.app.explain(err)))
			}
			return nil, out, err
		})
}

func (s *agentServer) permits(slug string) bool {
	return len(s.allowed) == 0 || slices.Contains(s.allowed, slug)
}

func (s *agentServer) environments(ctx context.Context, _ struct{}) (out environmentsOut, err error) {
	out.Environments = []environmentInfo{}
	if err := s.app.serviceToken(); err != nil {
		return out, err
	}
	if s.app.token != nil { // un Service Token solo conoce su entorno
		in, err := s.open(ctx, "")
		if err != nil {
			return out, err
		}
		out.Project = in.Project
		out.Environments = append(out.Environments, environmentInfo{Name: in.Environment, Default: true, Protected: in.protected, HasAccess: true})
		return out, nil
	}
	p, err := findProject()
	if err != nil {
		return out, err
	}
	if p == nil {
		return out, errNoProject
	}
	v, err := s.app.unlock(ctx, p)
	if err != nil {
		return out, err
	}
	info, err := v.Project(ctx, p.OrgID, p.ProjectID)
	if err != nil {
		return out, err
	}
	out.Project = client.Clean(info.Name)
	for _, e := range info.Environments {
		if s.permits(e.Slug) {
			out.Environments = append(out.Environments, environmentInfo{Name: client.Clean(e.Slug), Default: e.Slug == s.fallback(p), Protected: e.Protected, HasAccess: e.HasKey})
		}
	}
	return out, nil
}

// fallback es el entorno que se usa si el agente no indica ninguno.
func (s *agentServer) fallback(p *project) string {
	if len(s.allowed) == 1 {
		return s.allowed[0]
	}
	if p != nil && s.permits(p.Environment) {
		return p.Environment
	}
	return ""
}

type opened struct {
	secretsOut
	protected bool
}

// open abre un entorno y se queda solo con lo que el agente puede ver.
func (s *agentServer) open(ctx context.Context, slug string) (*opened, error) {
	if err := s.app.serviceToken(); err != nil {
		return nil, err
	}
	if slug == "" && s.app.token == nil {
		p, err := findProject()
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, errNoProject
		}
		if slug = s.fallback(p); slug == "" {
			return nil, errors.New("indica el entorno: list_environments muestra los disponibles")
		}
	}
	denied := func(slug string) error {
		return fmt.Errorf("este servidor MCP no da acceso a «%s». Permitidos: %s", slug, strings.Join(s.allowed, ", "))
	}
	if slug != "" && !s.permits(slug) { // antes de pedir nada al servidor
		return nil, denied(slug)
	}
	e, err := s.app.open(ctx, slug)
	if err != nil {
		return nil, err
	}
	defer e.Close()
	if !s.permits(e.Slug) { // el del Service Token se conoce al abrirlo
		return nil, denied(e.Slug)
	}
	out := &opened{secretsOut{Project: e.Project, Environment: client.Clean(e.Slug)}, e.Protected}
	out.Secrets, out.Hidden = visible(e.Secrets)
	return out, nil
}

// visible quita todo menos el nombre, la versión y la fecha. Un nombre que no es
// de variable podría ser un texto escrito para manipular al agente: no se enseña.
func visible(in []vault.Secret) (out []secretInfo, hidden int) {
	out = []secretInfo{}
	for _, s := range in {
		info := secretInfo{Name: s.Key, Version: s.Version, UpdatedAt: s.UpdatedAt}
		switch n := len(out); {
		case !dotenv.ValidName(s.Key):
			hidden++
		case n > 0 && out[n-1].Name == s.Key:
			out[n-1] = info // ordenados: si hay repetidos, gana el último
		default:
			out = append(out, info)
		}
	}
	return out, hidden
}

func (s *agentServer) secrets(ctx context.Context, in secretsIn) (out secretsOut, err error) {
	e, err := s.open(ctx, in.Environment)
	if err != nil {
		return out, err
	}
	return e.secretsOut, nil
}

func (s *agentServer) compare(ctx context.Context, in compareIn) (out compareOut, err error) {
	if in.A == "" || in.B == "" {
		return out, errors.New("indica los dos entornos")
	}
	names := [2][]string{}
	for i, slug := range []string{in.A, in.B} {
		e, err := s.open(ctx, slug)
		if err != nil {
			return out, err
		}
		for _, x := range e.Secrets {
			names[i] = append(names[i], x.Name)
		}
	}
	out = compareOut{OnlyInA: []string{}, OnlyInB: []string{}, InBoth: []string{}}
	for _, n := range names[0] {
		if slices.Contains(names[1], n) {
			out.InBoth = append(out.InBoth, n)
		} else {
			out.OnlyInA = append(out.OnlyInA, n)
		}
	}
	for _, n := range names[1] {
		if !slices.Contains(names[0], n) {
			out.OnlyInB = append(out.OnlyInB, n)
		}
	}
	return out, nil
}

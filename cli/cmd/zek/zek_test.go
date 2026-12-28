package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/cli/internal/crypto"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

func TestEnviron(t *testing.T) {
	out, err := environ([]string{"PATH=/bin", "A=viejo", "AB=x"}, map[string]string{"A": "2", "B": "x=y\nz"})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	if want := []string{"A=2", "AB=x", "B=x=y\nz", "PATH=/bin"}; !slices.Equal(out, want) {
		t.Fatalf("%q", out)
	}
	for k, v := range map[string]string{"A=B": "1", "": "1", "A": "x\x00y"} {
		if _, err := environ(nil, map[string]string{k: v}); err == nil {
			t.Errorf("debe rechazar %q=%q", k, v)
		}
	}
}

func TestRenewal(t *testing.T) {
	now := time.Date(2027, 1, 10, 23, 30, 0, 0, time.FixedZone("", 3600))
	var all []vault.Secret
	for at, want := range map[string]string{"": "", "2027-01-09": "2027-01-09 (vencido)", "2027-01-10": "2027-01-10 (pronto)", "2027-01-24": "2027-01-24 (pronto)", "2027-01-25": "2027-01-25", "x": ""} {
		s := vault.Secret{Secret: crypto.Secret{Key: "A", RenewAt: at}}
		all = append(all, s)
		if got := renewText(s, now); got != want {
			t.Errorf("%s: %q", at, got)
		}
	}
	if n := due(all, now); n != 3 {
		t.Error(n)
	}
}

func TestCompare(t *testing.T) {
	d := compare(map[string]string{"A": "1", "B": "2", "C": "3"}, map[string]string{"B": "2", "C": "x", "D": "4"})
	if !slices.Equal(d.onlyA, []string{"A"}) || !slices.Equal(d.onlyB, []string{"D"}) || !slices.Equal(d.changed, []string{"C"}) || d.same != 1 {
		t.Fatalf("%+v", d)
	}
}

func TestExecuteExitCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("usa sh")
	}
	env := []string{"X=7"}
	for script, want := range map[string]int{"exit $X": 7, "kill -9 $$": 137, "exit 0": 0} {
		err := execute([]string{"sh", "-c", script}, env)
		var code exitCode
		errors.As(err, &code)
		if int(code) != want || (want == 0) != (err == nil) {
			t.Errorf("%s: %v", script, err)
		}
	}
	var code exitCode
	if err := execute([]string{"no-existe-zek"}, env); !errors.As(err, &code) || code != 127 {
		t.Fatal(err)
	}
}

func TestVersions(t *testing.T) {
	v := &versions{filepath.Join(t.TempDir(), "zek", "versions.json")}
	a, b := uuid.New(), uuid.New()
	for _, step := range []struct {
		now map[uuid.UUID]uint32
		ok  bool
	}{
		{map[uuid.UUID]uint32{a: 3}, true},
		{map[uuid.UUID]uint32{a: 3, b: 1}, true},
		{map[uuid.UUID]uint32{b: 2}, true},
		{map[uuid.UUID]uint32{a: 2, b: 5}, false},
		{map[uuid.UUID]uint32{a: 4, b: 2}, true},
	} {
		if err := v.Check(step.now); (err == nil) != step.ok {
			t.Fatalf("%v: %v", step.now, err)
		}
	}
}

func TestFindProject(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	if p, err := findProject(); p != nil || err != nil {
		t.Skip("hay un .zek.json por encima de la carpeta temporal")
	}
	write := func(server string) {
		if err := os.WriteFile(filepath.Join(root, projectFile), []byte(`{"server":"`+server+`","project":"P"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("https://zek.test")
	if p, err := findProject(); err != nil || p.Name != "P" {
		t.Fatal(p, err)
	}
	write("http://zek.test")
	if _, err := findProject(); err == nil {
		t.Fatal("debe exigir https")
	}
}

// El token nunca se envía a un servidor que venga del repositorio, ni lo hereda
// el programa que se ejecuta.
func TestServiceTokenNeedsServer(t *testing.T) {
	t.Setenv("ZEK_SERVER", "")
	t.Setenv("ZEK_TOKEN", "zek_st_a.b."+strings.Repeat("A", 43))
	a := &app{dir: t.TempDir(), tty: &terminal{}}
	if _, err := a.open(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "ZEK_SERVER") {
		t.Fatal(err)
	}
	if _, ok := os.LookupEnv("ZEK_TOKEN"); ok {
		t.Fatal("ZEK_TOKEN sigue en el entorno")
	}
}

func TestSecretsNeverAsArguments(t *testing.T) {
	for _, args := range [][]string{{"secrets", "set", "A=1"}, {"secrets", "set", "A", "1"}, {"login", "--password", "x"}, {"run", "--token", "x", "--", "true"}} {
		c := newApp().root()
		c.SetArgs(args)
		if err := c.Execute(); err == nil {
			t.Errorf("%v no debería aceptarse", args)
		}
	}
}

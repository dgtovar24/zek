package main

import (
	"encoding/base64"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dgtovar24/zek/cli/internal/crypto"
	"github.com/dgtovar24/zek/cli/internal/vault"
)

const pemLine = "MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7"

func testScanner(t *testing.T) *scanner {
	t.Helper()
	e := &vault.Env{Slug: "prod", Personal: map[string]string{"PASS": "la-mia/propia"}}
	for _, s := range []crypto.Secret{
		{Key: "PASS", Value: `cl"ave/larga+1`},
		{Key: "URL", Value: "postgres://ana:${{PASS}}@db/x"},
		{Key: "KEY", Value: "-----BEGIN PRIVATE KEY-----\n" + pemLine + "\n-----END PRIVATE KEY-----\n"},
		{Key: "CORTO", Value: "abc"}, {Key: "COMUN", Value: "Production"}, {Key: "REGION", Value: "eu-west-1"},
		{Key: "WEB", Value: "https://api.ejemplo.com/"},
		{Key: "PUBLICA", Value: "pk_live_no_es_secreta", Tags: []string{"Público"}},
	} {
		e.Secrets = append(e.Secrets, vault.Secret{Secret: s})
	}
	s := &scanner{names: map[string][]string{}}
	if err := s.env(e); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSearch(t *testing.T) {
	s := testScanner(t)
	pass := `cl"ave/larga+1`
	body := strings.Join([]string{
		"nada production eu-west-1 https://api.ejemplo.com/ pk_live_no_es_secreta abc",
		`x = 'cl"ave/larga+1'`,
		`{"x": "cl\"ave/larga+1"}`,
		"b64: " + base64.StdEncoding.EncodeToString([]byte(pass)),
		"?p=" + url.QueryEscape(pass),
		"postgres://ana:" + pass + "@db/x",
		"  " + pemLine,
		"la-mia/propia",
		"${{PASS}}",
	}, "\n")
	got := map[int]string{}
	for _, f := range s.search([]text{{path: "a", body: []byte(body)}}) {
		got[f.line] = f.names
	}
	want := map[int]string{2: "PASS (prod)", 3: "PASS (prod)", 4: "PASS (prod)", 5: "PASS (prod)", 6: "PASS (prod), URL (prod)", 7: "KEY (prod)", 8: "PASS (prod, personal)"}
	for n := range 10 {
		if got[n] != want[n] {
			t.Errorf("línea %d: %q, se esperaba %q", n, got[n], want[n])
		}
	}
	slices.Sort(s.skipped)
	if !slices.Equal(s.skipped, []string{"COMUN", "CORTO", "PUBLICA", "REGION", "WEB"}) {
		t.Error(s.skipped)
	}
}

func TestStagedLines(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("necesita git")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	run := func(args ...string) {
		t.Helper()
		if _, err := git(append([]string{"-c", "user.name=x", "-c", "user.email=x@x.test"}, args...)...); err != nil {
			t.Fatal(args, err)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write("a.txt", "1\n2\nla-mia/propia\n4\n5\n6\n")
	run("add", ".")
	run("commit", "-qm", "x")
	run("config", "diff.mnemonicPrefix", "true")
	write("a.txt", "1\n++ b/trampa la-mia/propia\n-- otra\nla-mia/propia\n4\n5\n6\nfin la-mia/propia")
	write("ñ \"raro\".txt", "a\r\nla-mia/propia\r\n")
	write("sin.txt", "la-mia/propia") // no preparado
	run("add", "a.txt", "ñ \"raro\".txt")
	texts, err := stagedLines()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range testScanner(t).search(texts) {
		got = append(got, f.path+":"+string(rune('0'+f.line)))
	}
	if want := []string{"a.txt:2", "a.txt:8", "ñ \"raro\".txt:2"}; !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	all, err := trackedFiles()
	if err != nil || len(all) != 2 {
		t.Fatal(len(all), err)
	}

	if err := installHook(); err == nil {
		t.Error("sin .zek.json en la raíz el hook no serviría")
	}
	write(projectFile, "{}")
	for range 2 {
		if err := installHook(); err != nil {
			t.Fatal(err)
		}
	}
	hook := filepath.Join(".git", "hooks", "pre-commit")
	if b, err := os.ReadFile(hook); err != nil || string(b) != hookScript {
		t.Fatal(err)
	}
	write(hook, "#!/bin/sh\notro\n")
	if err := installHook(); err == nil {
		t.Error("no debe pisar un hook ajeno")
	}
}

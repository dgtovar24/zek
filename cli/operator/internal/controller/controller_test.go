package controller

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/uuid"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/metrics/server"

	api "github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/crypto"
	"github.com/dgtovar24/zek/cli/operator/api/v1alpha1"
)

// Pruebas contra una API de Kubernetes real, sin nodos (make test-operator).
// Zek es un servidor falso que cifra de verdad.

var kube client.Client

func TestMain(m *testing.M) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		fmt.Println("define KUBEBUILDER_ASSETS (make test-operator lo hace)")
		os.Exit(0)
	}
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctrl.SetLogger(logr.FromSlogHandler(slog.NewTextHandler(io.Discard, nil)))
	env := &envtest.Environment{CRDDirectoryPaths: []string{"../../../../deploy/kubernetes/crd.yaml"}, ErrorIfCRDPathMissing: true}
	conf, err := env.Start()
	if err != nil {
		panic(err)
	}
	defer func() { _ = env.Stop() }()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = v1alpha1.AddToScheme(scheme)
	if kube, err = client.New(conf, client.Options{Scheme: scheme}); err != nil {
		panic(err)
	}
	opts := Options(scheme, "")
	opts.Metrics = server.Options{BindAddress: "0"}
	mgr, err := ctrl.NewManager(conf, opts)
	if err != nil {
		panic(err)
	}
	if err := (&Reconciler{Client: mgr.GetClient(), Recorder: mgr.GetEventRecorder(ManagedBy), Version: "test"}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- mgr.Start(ctx) }()
	code := m.Run()
	cancel()
	<-done
	return code
}

// zek imita al servidor: guarda bloques cifrados y nunca ve la wrap_key.
type zek struct {
	t     *testing.T
	srv   *httptest.Server
	ref   crypto.EnvRef
	key   []byte
	token *crypto.Token

	wrapped []byte
	links   []api.KeyLink

	mu      sync.Mutex
	secrets map[string]api.Secret
	status  int // si no es 0, responde ese error
	reads   int // respuestas con datos
	asks    int // todas las peticiones
}

func newZek(t *testing.T) *zek {
	z := &zek{t: t, key: crypto.Random(32), secrets: map[string]api.Secret{},
		ref:   crypto.EnvRef{Org: uuid.New(), Project: uuid.New(), Env: uuid.New(), KeyVersion: 1},
		token: &crypto.Token{PublicID: strings.ReplaceAll(uuid.NewString(), "-", ""), AuthSecret: base64.RawURLEncoding.EncodeToString(crypto.Random(32)), WrapKey: crypto.Random(32)}}
	z.wrapped = z.token.SealEnvKey(z.key, z.ref)
	z.srv = httptest.NewTLSServer(z)
	t.Cleanup(z.srv.Close)
	return z
}

func (z *zek) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.asks++
	w.Header().Set("X-Zek-Api", "2")
	if r.URL.Path != "/api/v1/token/environment" || r.Header.Get("Authorization") != "Bearer "+z.token.Bearer() {
		z.t.Errorf("petición inesperada: %s", r.URL.Path) // incluida la wrap_key en la cabecera
	}
	if z.status != 0 {
		code := map[int]string{401: "unauthorized", 500: "internal"}[z.status]
		w.WriteHeader(z.status)
		_, _ = fmt.Fprintf(w, `{"error":%q,"message":"mensaje del servidor"}`, code)
		return
	}
	out := api.TokenEnvironment{OrgID: z.ref.Org, ProjectID: z.ref.Project, ProjectName: "tienda", EnvironmentID: z.ref.Env, Slug: "prod", KeyVersion: z.ref.KeyVersion, WrappedKey: z.wrapped, WrapVersion: 1, KeyLinks: z.links}
	for _, s := range z.secrets {
		out.Secrets = append(out.Secrets, s)
	}
	raw, _ := json.Marshal([]any{z.secrets, z.ref, z.wrapped, z.links}) // en orden
	etag := fmt.Sprintf(`"%x"`, crypto.Derive(raw, nil, "etag"))
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	z.reads++
	w.Header().Set("ETag", etag)
	_ = json.NewEncoder(w).Encode(out)
}

func (z *zek) set(name, value string) {
	z.t.Helper()
	z.mu.Lock()
	defer z.mu.Unlock()
	s, ok := z.secrets[name]
	if !ok {
		s.ID = uuid.Must(uuid.NewV7())
	}
	s.Version++
	var err error
	if s.Ciphertext, err = z.ref.SealSecret(z.key, s.ID, s.Version, crypto.Secret{Key: name, Value: value}); err != nil {
		z.t.Fatal(err)
	}
	z.secrets[name] = s
}

func (z *zek) edit(fn func()) { z.mu.Lock(); defer z.mu.Unlock(); fn() }

func (z *zek) counts() (reads, asks int) {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.reads, z.asks
}

func (z *zek) credentials() map[string][]byte {
	return map[string][]byte{
		"server": []byte(z.srv.URL),
		"token":  []byte(z.token.Bearer() + "." + base64.RawURLEncoding.EncodeToString(z.token.WrapKey) + "\n"),
		"ca.crt": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: z.srv.Certificate().Raw}),
	}
}

// space es un espacio de nombres para una prueba.
type space struct {
	t  *testing.T
	ns string
}

func newSpace(t *testing.T) *space {
	t.Parallel()
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "zek-"}}
	if err := kube.Create(t.Context(), ns); err != nil {
		t.Fatal(err)
	}
	return &space{t, ns.Name}
}

func (s *space) create(o client.Object) {
	s.t.Helper()
	o.SetNamespace(s.ns)
	if err := kube.Create(s.t.Context(), o); err != nil {
		s.t.Fatal(err)
	}
}

func (s *space) zekSecret(z *zek, edit func(*v1alpha1.ZekSecretSpec)) {
	s.t.Helper()
	s.create(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "zek"}, Data: z.credentials()})
	zs := &v1alpha1.ZekSecret{ObjectMeta: metav1.ObjectMeta{Name: "app"}, Spec: v1alpha1.ZekSecretSpec{CredentialsSecret: "zek", RefreshInterval: metav1.Duration{Duration: time.Hour}}}
	if edit != nil {
		edit(&zs.Spec)
	}
	s.create(zs)
}

func (s *space) secret() *corev1.Secret {
	s.t.Helper()
	o := new(corev1.Secret)
	if err := kube.Get(s.t.Context(), client.ObjectKey{Namespace: s.ns, Name: "app"}, o); err != nil && !apierrors.IsNotFound(err) {
		s.t.Fatal(err)
	}
	return o
}

func (s *space) get() *v1alpha1.ZekSecret {
	s.t.Helper()
	o := new(v1alpha1.ZekSecret)
	if err := kube.Get(s.t.Context(), client.ObjectKey{Namespace: s.ns, Name: "app"}, o); err != nil {
		s.t.Fatal(err)
	}
	return o
}

// refresh hace que el operador vuelva a mirar sin esperar al intervalo.
func (s *space) refresh() {
	s.t.Helper()
	zs := s.get()
	old := zs.DeepCopy()
	zs.Spec.RefreshInterval.Duration += time.Second
	if err := kube.Patch(s.t.Context(), zs, client.MergeFrom(old)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *space) eventually(what string, ok func() bool) {
	s.t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	s.t.Fatalf("no llega: %s\nestado: %+v", what, s.get().Status)
}

// reason espera a que el recurso, tal y como está ahora, acabe con ese motivo.
func (s *space) reason(want string) string {
	s.t.Helper()
	var c *metav1.Condition
	s.eventually(want, func() bool {
		zs := s.get()
		c = meta.FindStatusCondition(zs.Status.Conditions, v1alpha1.Ready)
		return c != nil && c.Reason == want && c.ObservedGeneration == zs.Generation && (c.Status == metav1.ConditionTrue) == (want == "Synced")
	})
	return c.Message
}

func TestSync(t *testing.T) {
	s, z := newSpace(t), newZek(t)
	z.set("DATABASE_URL", "postgres://uno")
	z.set("API_KEY", "abc")
	s.zekSecret(z, nil)
	s.reason("Synced")
	got := s.secret()
	if len(got.Data) != 2 || string(got.Data["DATABASE_URL"]) != "postgres://uno" || got.Type != corev1.SecretTypeOpaque || !metav1.IsControlledBy(got, s.get()) {
		t.Fatalf("%+v", got)
	}
	st := s.get().Status
	if st.Environment != "tienda/prod" || st.Keys != 2 || st.LastChange == "" {
		t.Fatalf("%+v", st)
	}

	// Sin cambios no se pide el contenido ni se toca el Secret.
	reads, asks := z.counts()
	s.refresh()
	s.eventually("otra consulta", func() bool { _, n := z.counts(); return n > asks })
	s.reason("Synced")
	if n, _ := z.counts(); n != reads || s.secret().ResourceVersion != got.ResourceVersion {
		t.Fatalf("%d lecturas de más", n-reads)
	}

	// Un valor nuevo, una clave nueva y otra borrada.
	z.set("DATABASE_URL", "postgres://dos")
	z.set("NUEVA", "")
	z.edit(func() { delete(z.secrets, "API_KEY") })
	s.refresh()
	s.eventually("valor nuevo", func() bool { return string(s.secret().Data["DATABASE_URL"]) == "postgres://dos" })
	got = s.secret()
	if v, ok := got.Data["NUEVA"]; !ok || len(v) != 0 || len(got.Data) != 2 {
		t.Fatalf("%v", got.Data)
	}

	// Un cambio a mano se deshace solo, sin esperar al intervalo.
	got.Data["DATABASE_URL"] = []byte("a mano")
	if err := kube.Update(t.Context(), got); err != nil {
		t.Fatal(err)
	}
	s.eventually("deshacer el cambio", func() bool { return string(s.secret().Data["DATABASE_URL"]) == "postgres://dos" })
	if err := kube.Delete(t.Context(), got); err != nil {
		t.Fatal(err)
	}
	s.eventually("volver a crearlo", func() bool { return string(s.secret().Data["DATABASE_URL"]) == "postgres://dos" })
}

// Rotar la clave del entorno vuelve a cifrar todo, pero no cambia los valores.
func TestRotation(t *testing.T) {
	s, z := newSpace(t), newZek(t)
	z.set("A", "uno")
	s.zekSecret(z, nil)
	s.reason("Synced")
	change := s.get().Status.LastChange
	z.edit(func() {
		old := z.key
		z.key, z.ref.KeyVersion = crypto.Random(32), 2
		link, err := crypto.SealTokenLink(z.token.PublicKey(), old, z.key, z.ref, z.token.PublicID)
		if err != nil {
			t.Fatal(err)
		}
		z.links = []api.KeyLink{{KeyVersion: 2, EphemeralKey: link.EphemeralKey, Ciphertext: link.Ciphertext}}
		x := z.secrets["A"]
		x.Ciphertext, _ = z.ref.SealSecret(z.key, x.ID, x.Version, crypto.Secret{Key: "A", Value: "uno"})
		z.secrets["A"] = x
	})
	reads, _ := z.counts()
	s.refresh()
	s.eventually("leer con la clave nueva", func() bool { n, _ := z.counts(); return n > reads })
	s.reason("Synced")
	if s.get().Status.LastChange != change {
		t.Fatal("una rotación sin valores nuevos no debe contar como cambio")
	}
}

// Ningún fallo toca el Secret que ya funcionaba.
func TestFailuresKeepSecret(t *testing.T) {
	s, z := newSpace(t), newZek(t)
	z.set("A", "uno")
	z.set("A", "dos")
	s.zekSecret(z, nil)
	s.reason("Synced")
	version := s.secret().ResourceVersion
	good := z.secrets["A"]

	z.edit(func() { z.status = 401 })
	s.refresh()
	s.reason("TokenRejected")
	z.edit(func() { z.status = 500 })
	s.refresh()
	if m := s.reason("ZekError"); !strings.Contains(m, "mensaje del servidor") {
		t.Fatal(m)
	}
	// El servidor devuelve una versión antigua, y lo dice.
	z.edit(func() {
		z.status = 0
		old := good
		old.Version = 1
		old.Ciphertext, _ = z.ref.SealSecret(z.key, old.ID, 1, crypto.Secret{Key: "A", Value: "uno"})
		z.secrets["A"] = old
	})
	s.refresh()
	s.reason("Rollback")
	// O dice que es la nueva.
	z.edit(func() { x := z.secrets["A"]; x.Version = 3; z.secrets["A"] = x })
	s.refresh()
	s.reason("SyncFailed")
	// O cambia la clave por otra suya.
	z.edit(func() { z.secrets["A"] = good; z.wrapped = crypto.Random(60) })
	s.refresh()
	s.reason("IntegrityError")
	if got := s.secret(); got.ResourceVersion != version || string(got.Data["A"]) != "dos" {
		t.Fatalf("el Secret ha cambiado: %v", got.Data)
	}
}

func TestCredentials(t *testing.T) {
	s, z := newSpace(t), newZek(t)
	z.set("A", "1")
	// Lo mínimo que se puede escribir en un manifiesto.
	s.create(&unstructured.Unstructured{Object: map[string]any{
		"apiVersion": v1alpha1.GroupVersion.String(), "kind": "ZekSecret", "metadata": map[string]any{"name": "app"}, "spec": map[string]any{"credentialsSecret": "zek"},
	}})
	s.reason("CredentialsNotFound")
	if zs := s.get(); zs.Spec.RefreshInterval.Duration != time.Minute || zs.Spec.Target.Type != corev1.SecretTypeOpaque {
		t.Fatalf("valores por defecto: %+v", zs.Spec)
	}
	creds := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "zek"}, Data: z.credentials()}
	set := func(key, value, want string) {
		t.Helper()
		creds.Data = z.credentials()
		creds.Data[key] = []byte(value)
		if err := kube.Update(t.Context(), creds); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		if m := s.reason(want); strings.Contains(m, "confidencial") {
			t.Fatalf("el estado repite el contenido: %s", m)
		}
	}
	s.create(creds)
	s.refresh()
	s.reason("Synced")
	set("token", "confidencial", "InvalidCredentials")
	set("server", "http://confidencial.test", "InvalidCredentials")
	set("ca.crt", "confidencial", "InvalidCredentials")
	set("server", "https://127.0.0.1:1", "SyncFailed")
}

// Quien puede crear un ZekSecret no puede usarlo para pisar otros Secrets ni
// para crear credenciales de Kubernetes.
func TestTargetIsProtected(t *testing.T) {
	s, z := newSpace(t), newZek(t)
	z.set("A", "1")
	s.create(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "app"}, Data: map[string][]byte{"ajeno": []byte("x")}})
	s.zekSecret(z, nil)
	s.reason("TargetExists")
	if got := s.secret(); len(got.Data) != 1 || string(got.Data["ajeno"]) != "x" {
		t.Fatalf("%v", got.Data)
	}
	if reads, _ := z.counts(); reads != 0 {
		t.Fatal("ha leído los secretos sin tener dónde dejarlos")
	}
	bad := func(want string, spec v1alpha1.ZekSecretSpec) {
		t.Helper()
		spec.CredentialsSecret = "zek"
		err := kube.Create(t.Context(), &v1alpha1.ZekSecret{ObjectMeta: metav1.ObjectMeta{Name: "malo", Namespace: s.ns}, Spec: spec})
		if !apierrors.IsInvalid(err) || !strings.Contains(err.Error(), want) {
			t.Fatal(err)
		}
	}
	hour := metav1.Duration{Duration: time.Hour}
	bad("spec.target.type", v1alpha1.ZekSecretSpec{RefreshInterval: hour, Target: v1alpha1.Target{Type: corev1.SecretTypeServiceAccountToken}})
	bad("refreshInterval", v1alpha1.ZekSecretSpec{RefreshInterval: metav1.Duration{Duration: time.Second}})
	bad("spec.restart[0].kind", v1alpha1.ZekSecretSpec{RefreshInterval: hour, Restart: []v1alpha1.Workload{{Kind: "Pod", Name: "x"}}})
	zs := s.get()
	zs.Spec.Target.Name = "otro"
	if err := kube.Update(t.Context(), zs); !apierrors.IsInvalid(err) {
		t.Fatal(err)
	}
}

func TestKeys(t *testing.T) {
	s, z := newSpace(t), newZek(t)
	z.set("CERT", "no es un certificado")
	z.set("con espacio", "x")
	s.zekSecret(z, func(spec *v1alpha1.ZekSecretSpec) { spec.Target.Type = corev1.SecretTypeTLS })
	if m := s.reason("InvalidKeys"); strings.Contains(m, "con espacio") {
		t.Fatalf("el estado revela nombres de secretos: %s", m)
	}
	keys := func(want string, list ...v1alpha1.Key) {
		t.Helper()
		zs := s.get()
		zs.Spec.Keys = list
		if err := kube.Update(t.Context(), zs); err != nil {
			t.Fatal(err)
		}
		s.reason(want)
	}
	keys("KeyNotFound", v1alpha1.Key{Name: "FALTA"})
	keys("InvalidKeys", v1alpha1.Key{Name: "con espacio"})
	keys("InvalidKeys", v1alpha1.Key{Name: "CERT"}, v1alpha1.Key{Name: "con espacio", As: "CERT"})
	keys("InvalidTarget", v1alpha1.Key{Name: "CERT", As: "tls.crt"})
	keys("Synced", v1alpha1.Key{Name: "CERT", As: "tls.crt"}, v1alpha1.Key{Name: "con espacio", As: "tls.key"})
	if got := s.secret(); got.Type != corev1.SecretTypeTLS || len(got.Data) != 2 || string(got.Data["tls.key"]) != "x" {
		t.Fatalf("%+v", got)
	}
	z.set("con espacio", string(bytes.Repeat([]byte("x"), 1<<20)))
	s.refresh()
	s.reason("TooLarge")
}

func TestReferences(t *testing.T) {
	s, z := newSpace(t), newZek(t)
	z.set("HOST", "db.interna")
	z.set("URL", "postgres://${{HOST}}/tienda")
	z.set("ROTA", "${{NO_EXISTE}}")
	s.zekSecret(z, nil)
	if m := s.reason("BadReference"); strings.Contains(m, "ROTA") || strings.Contains(m, "NO_EXISTE") {
		t.Fatalf("el estado revela nombres de secretos: %s", m)
	}
	// Una referencia rota no estorba a quien no la usa.
	zs := s.get()
	zs.Spec.Keys = []v1alpha1.Key{{Name: "URL"}}
	if err := kube.Update(t.Context(), zs); err != nil {
		t.Fatal(err)
	}
	s.reason("Synced")
	if got := s.secret(); len(got.Data) != 1 || string(got.Data["URL"]) != "postgres://db.interna/tienda" {
		t.Fatalf("%v", got.Data)
	}
	// Cambiar lo referenciado cambia el resultado.
	z.set("HOST", "otra")
	s.refresh()
	s.eventually("valor nuevo", func() bool { return string(s.secret().Data["URL"]) == "postgres://otra/tienda" })
}

func TestRestart(t *testing.T) {
	s, z := newSpace(t), newZek(t)
	z.set("A", "1")
	labels := map[string]string{"app": "web"}
	s.create(&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "web"}, Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: labels},
		Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "web", Image: "web"}}}}}})
	mark := func() string {
		d := new(appsv1.Deployment)
		if err := kube.Get(t.Context(), client.ObjectKey{Namespace: s.ns, Name: "web"}, d); err != nil {
			t.Fatal(err)
		}
		return d.Spec.Template.Annotations[annotationChange]
	}
	s.zekSecret(z, func(spec *v1alpha1.ZekSecretSpec) {
		spec.Restart = []v1alpha1.Workload{{Kind: "Deployment", Name: "web"}}
	})
	s.reason("Synced")
	if mark() != "" {
		t.Fatal("crear el Secret no debe reiniciar nada")
	}
	z.set("A", "2")
	s.refresh()
	s.eventually("reinicio", func() bool { return mark() != "" })
	s.reason("Synced")
	if mark() != s.get().Status.LastChange {
		t.Fatal(mark())
	}

	zs := s.get()
	zs.Spec.Restart = append(zs.Spec.Restart, v1alpha1.Workload{Kind: "StatefulSet", Name: "falta"})
	if err := kube.Update(t.Context(), zs); err != nil {
		t.Fatal(err)
	}
	s.reason("Synced") // añadir una carga no reinicia nada por sí solo
	z.set("A", "3")
	s.refresh()
	s.reason("RestartFailed")
	if string(s.secret().Data["A"]) != "3" {
		t.Fatal("el Secret debe estar al día aunque falle el reinicio")
	}
}

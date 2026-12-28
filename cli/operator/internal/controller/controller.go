// Package controller mantiene los Secrets de los ZekSecret. El descifrado
// ocurre aquí, dentro del clúster, con la misma bóveda que usa la CLI.
package controller

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/util/workqueue"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlopts "sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/recorder"

	api "github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/crypto"
	"github.com/dgtovar24/zek/cli/internal/refs"
	"github.com/dgtovar24/zek/cli/internal/vault"
	"github.com/dgtovar24/zek/cli/operator/api/v1alpha1"
)

// ManagedBy marca los Secrets del operador. La caché solo mira esos.
const (
	ManagedByLabel = "app.kubernetes.io/managed-by"
	ManagedBy      = "zek-operator"
)

// Anotaciones del Secret de destino. Van en él, y no en el estado, porque así
// se escriben a la vez que los datos.
var (
	annotationOrigin   = v1alpha1.GroupVersion.Group + "/origin"      // de qué recurso, servidor y token sale
	annotationETag     = v1alpha1.GroupVersion.Group + "/etag"        // respuesta de Zek que contiene
	annotationChecksum = v1alpha1.GroupVersion.Group + "/checksum"    // para notar cambios hechos a mano
	annotationChange   = v1alpha1.GroupVersion.Group + "/last-change" // también en las cargas reiniciadas
)

// Un Secret admite 1 MiB. Cifrado y en base64 ocupa más, y puede traer
// comentarios y etiquetas, pero un entorno razonable cabe de sobra en 32 MiB.
const maxResponse = 32 << 20

// failure es un problema que se explica en el estado del recurso. Los mensajes
// no llevan nombres de secretos, salvo los que ya estén escritos en spec.keys.
type failure struct{ reason, message string }

func (f *failure) Error() string { return f.message }

func failf(reason, format string, args ...any) error {
	return &failure{reason, fmt.Sprintf(format, args...)}
}

// Reconciler atiende los ZekSecret.
type Reconciler struct {
	client.Client // debe leer los Secrets sin caché
	Recorder      recorder.EventRecorder
	Version       string

	mu   sync.Mutex
	seen map[types.NamespacedName]history
}

// history son las versiones más altas vistas mientras el operador está en marcha.
type history struct {
	owner    types.UID
	origin   string
	versions map[uuid.UUID]uint32
}

// Options prepara la caché para no tener en memoria los Secrets del clúster:
// solo guarda los metadatos de los que mantiene el operador, y lee los demás
// uno a uno cuando hacen falta.
func Options(scheme *runtime.Scheme, namespaces string) ctrl.Options {
	opts := ctrl.Options{
		Scheme: scheme,
		Client: client.Options{Cache: &client.CacheOptions{DisableFor: []client.Object{&corev1.Secret{}}}},
		Cache:  cache.Options{ByObject: map[client.Object]cache.ByObject{&corev1.Secret{}: {Label: labels.SelectorFromSet(labels.Set{ManagedByLabel: ManagedBy})}}},
	}
	for ns := range strings.SplitSeq(namespaces, ",") {
		if ns = strings.TrimSpace(ns); ns == "" {
			continue
		}
		if opts.Cache.DefaultNamespaces == nil {
			opts.Cache.DefaultNamespaces = map[string]cache.Config{}
		}
		opts.Cache.DefaultNamespaces[ns] = cache.Config{}
	}
	return opts
}

// SetupWithManager registra el controlador.
func (r *Reconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.ZekSecret{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&corev1.Secret{}, builder.OnlyMetadata).
		WithOptions(ctrlopts.Options{
			MaxConcurrentReconciles: 4,
			RateLimiter:             workqueue.NewTypedItemExponentialFailureRateLimiter[reconcile.Request](2*time.Second, 5*time.Minute),
		}).
		Complete(r)
}

// +kubebuilder:rbac:groups=zek.dgtovar24.github.io,resources=zeksecrets,verbs=get;list;watch
// +kubebuilder:rbac:groups=zek.dgtovar24.github.io,resources=zeksecrets/status,verbs=patch
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

// Reconcile deja el Secret como dice Zek. Si algo falla conserva el que hubiera:
// un token caducado no debe tumbar una aplicación que funciona.
func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	zs := new(v1alpha1.ZekSecret)
	if err := r.Get(ctx, req.NamespacedName, zs); err != nil {
		if apierrors.IsNotFound(err) {
			r.forget(req.NamespacedName)
		}
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !zs.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil // Kubernetes borra el Secret, que es suyo
	}
	before := zs.DeepCopy()
	syncErr := r.sync(ctx, zs)

	ready := metav1.Condition{Type: v1alpha1.Ready, Status: metav1.ConditionTrue, Reason: "Synced", Message: "El Secret está al día.", ObservedGeneration: zs.Generation}
	if syncErr != nil {
		if errors.Is(syncErr, context.Canceled) {
			return ctrl.Result{}, syncErr // el operador se está apagando
		}
		ready.Status, ready.Reason, ready.Message = metav1.ConditionFalse, "KubernetesError", "Kubernetes ha rechazado una operación. El motivo está en el registro del operador."
		var f *failure
		if errors.As(syncErr, &f) {
			ready.Reason, ready.Message = f.reason, f.message
		}
	}
	old := meta.FindStatusCondition(before.Status.Conditions, v1alpha1.Ready)
	if meta.SetStatusCondition(&zs.Status.Conditions, ready) && (old == nil || old.Reason != ready.Reason || old.Message != ready.Message) {
		kind := corev1.EventTypeNormal
		if syncErr != nil {
			kind = corev1.EventTypeWarning
		}
		r.Recorder.Eventf(zs, nil, kind, ready.Reason, "Sync", "%s", ready.Message)
	}
	if !reflect.DeepEqual(before.Status, zs.Status) {
		if err := r.Status().Patch(ctx, zs, client.MergeFrom(before)); err != nil {
			return ctrl.Result{}, errors.Join(syncErr, client.IgnoreNotFound(err))
		}
	}
	if syncErr != nil {
		return ctrl.Result{}, syncErr // se reintenta con espera creciente
	}
	// Un poco de azar reparte las peticiones si hay muchos recursos.
	return ctrl.Result{RequeueAfter: jitter(zs.Spec.RefreshInterval.Duration)}, nil
}

func (r *Reconciler) sync(ctx context.Context, zs *v1alpha1.ZekSecret) error {
	server, ca, token, err := r.credentials(ctx, zs)
	if err != nil {
		return err
	}
	origin, err := originOf(zs, server, token)
	if err != nil {
		return err
	}

	target := new(corev1.Secret)
	key := client.ObjectKey{Namespace: zs.Namespace, Name: cmp.Or(zs.Spec.Target.Name, zs.Name)}
	exists := true
	if err := r.Get(ctx, key, target); apierrors.IsNotFound(err) {
		exists = false
	} else if err != nil {
		return err
	}
	if exists && !metav1.IsControlledBy(target, zs) {
		return failf("TargetExists", "Ya existe un Secret «%s» que no es de este ZekSecret. No se ha tocado: bórralo o elige otro nombre en spec.target.name.", key.Name)
	}

	conn, err := api.NewAgent(server, ca, token.Bearer(), "zek-operator/"+r.Version)
	if err != nil {
		return failf("InvalidCredentials", "La clave «ca.crt» del Secret «%s» %v.", zs.Spec.CredentialsSecret, err)
	}
	defer conn.Close()
	conn.MaxBody = maxResponse
	// Tras arrancar se lee siempre una vez, para saber de qué versiones se parte.
	if exists && r.known(zs, origin) && intact(target, origin) {
		conn.ETag = target.Annotations[annotationETag]
	}
	env, err := vault.OpenToken(ctx, conn, token)
	switch {
	case errors.Is(err, api.ErrNotModified):
	case err != nil:
		return r.explain(ctx, err)
	default:
		env.Close() // los valores ya están descifrados: la clave no hace falta
		if err := r.checkRollback(zs, origin, env.Secrets); err != nil {
			return err
		}
		data, err := selectKeys(zs, env.Raw())
		if err != nil {
			return err
		}
		if err := r.write(ctx, zs, target, key, exists, data, origin, conn.ETag); err != nil {
			return err
		}
		zs.Status.Environment = env.Project + "/" + api.Clean(env.Slug)
	}
	zs.Status.Keys = int32(len(target.Data)) //nolint:gosec // un Secret no llega a 2³¹ claves
	change, ok := target.Annotations[annotationChange]
	if !ok {
		zs.Status.LastChange = target.CreationTimestamp.UTC().Format(time.RFC3339)
		return nil
	}
	return r.restart(ctx, zs, change)
}

// credentials lee el servidor y el token. Solo mira en el espacio de nombres
// del recurso: quien lo crea no puede usar credenciales de otro equipo.
func (r *Reconciler) credentials(ctx context.Context, zs *v1alpha1.ZekSecret) (server string, ca []byte, token *crypto.Token, err error) {
	name := zs.Spec.CredentialsSecret
	s := new(corev1.Secret)
	if err := r.Get(ctx, client.ObjectKey{Namespace: zs.Namespace, Name: name}, s); apierrors.IsNotFound(err) {
		return "", nil, nil, failf("CredentialsNotFound", "No existe el Secret «%s» en este espacio de nombres. Debe tener las claves «server» y «token».", name)
	} else if err != nil {
		return "", nil, nil, err
	}
	// Los errores no repiten el contenido: podría ser un Secret equivocado.
	if server, err = api.ParseServer(string(s.Data["server"])); err != nil {
		return "", nil, nil, failf("InvalidCredentials", "La clave «server» del Secret «%s» debe tener la forma https://zek.ejemplo.com.", name)
	}
	if token, err = crypto.ParseToken(string(s.Data["token"])); err != nil {
		return "", nil, nil, failf("InvalidCredentials", "La clave «token» del Secret «%s» no es un Service Token completo (zek_st_<id>.<secreto>.<clave>).", name)
	}
	return server, s.Data["ca.crt"], token, nil
}

// explain traduce un error al hablar con Zek.
func (r *Reconciler) explain(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	message := []rune(err.Error())
	if len(message) > 500 {
		message = message[:500] // el texto puede venir del servidor
	}
	var e *api.Error
	switch {
	case api.IsCode(err, "unauthorized"):
		return failf("TokenRejected", "Zek no acepta el Service Token: ha caducado, se ha revocado o no existe. Crea otro y cámbialo en el Secret de credenciales. El Secret de destino no se ha tocado.")
	case errors.As(err, &e):
		return failf("ZekError", "Zek ha respondido: %s", string(message))
	case errors.Is(err, crypto.ErrIntegrity):
		return failf("IntegrityError", "Los datos no se abren con la clave del Service Token. O el token está mal copiado, o alguien ha manipulado el servidor. El Secret de destino no se ha tocado.")
	}
	return failf("SyncFailed", "%s", string(message))
}

// selectKeys elige y nombra lo que se copia.
func selectKeys(zs *v1alpha1.ZekSecret, all map[string]string) (map[string][]byte, error) {
	data, values := map[string][]byte{}, refs.New(all)
	badRef := failf("BadReference", "Un secreto usa ${{OTRO}} y ese otro no existe, o se usan entre sí. Abre el entorno en la web para ver cuál es.")
	if len(zs.Spec.Keys) == 0 {
		bad := 0
		for k := range all {
			if len(validation.IsConfigMapKey(k)) > 0 {
				bad++
			}
			v, err := values.Get(k)
			if err != nil {
				return nil, badRef // el error original lleva nombres de secretos
			}
			data[k] = []byte(v)
		}
		if bad > 0 {
			return nil, failf("InvalidKeys", "%d secretos tienen un nombre que Kubernetes no admite (solo letras, números, «-», «_» y «.»). Cámbialos en Zek o elige los que quieras en spec.keys.", bad)
		}
	}
	for _, k := range zs.Spec.Keys {
		name := cmp.Or(k.As, k.Name)
		_, ok := all[k.Name]
		_, repeated := data[name]
		switch {
		case !ok:
			return nil, failf("KeyNotFound", "El entorno no tiene ningún secreto «%s», que pide spec.keys.", k.Name)
		case repeated:
			return nil, failf("InvalidKeys", "spec.keys repite el nombre «%s».", name)
		case len(validation.IsConfigMapKey(name)) > 0:
			return nil, failf("InvalidKeys", "Kubernetes no admite el nombre «%s» de spec.keys. Usa «as» para darle otro.", name)
		}
		v, err := values.Get(k.Name)
		if err != nil {
			return nil, badRef
		}
		data[name] = []byte(v)
	}
	size := 0
	for k, v := range data {
		size += len(k) + len(v)
	}
	if size > corev1.MaxSecretSize {
		return nil, failf("TooLarge", "Los secretos ocupan %d KiB y un Secret admite 1024. Reparte las claves en varios ZekSecret con spec.keys.", size>>10)
	}
	return data, nil
}

// write crea o sustituye el Secret. Crear falla si otro se adelanta y
// actualizar comprueba la versión leída, así que nunca se pisa uno ajeno.
func (r *Reconciler) write(ctx context.Context, zs *v1alpha1.ZekSecret, target *corev1.Secret, key client.ObjectKey, exists bool, data map[string][]byte, origin, etag string) error {
	old := target.DeepCopy()
	target.Namespace, target.Name = key.Namespace, key.Name
	target.Type = zs.Spec.Target.Type
	target.Data = data
	if target.Labels == nil {
		target.Labels = map[string]string{}
	}
	if target.Annotations == nil {
		target.Annotations = map[string]string{}
	}
	target.Labels[ManagedByLabel] = ManagedBy
	target.Annotations[annotationOrigin] = origin
	target.Annotations[annotationETag] = etag
	target.Annotations[annotationChecksum] = checksum(data)
	// La primera vez no se anota nada: los pods que lo esperaban arrancan solos.
	if (exists && !maps.EqualFunc(old.Data, data, slices.Equal)) || (!exists && zs.Status.LastChange != "") {
		target.Annotations[annotationChange] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if err := controllerutil.SetControllerReference(zs, target, r.Scheme(), controllerutil.WithBlockOwnerDeletion(false)); err != nil {
		return err
	}
	var err error
	switch {
	case !exists:
		err = r.Create(ctx, target)
	case !reflect.DeepEqual(old, target):
		err = r.Update(ctx, target)
	}
	if apierrors.IsInvalid(err) {
		return failf("InvalidTarget", "Kubernetes no admite este contenido en un Secret de tipo «%s». Revisa en spec.keys que estén las claves que exige ese tipo.", zs.Spec.Target.Type)
	}
	return err
}

// restart hace lo mismo que «kubectl rollout restart» si hay un cambio que las
// cargas aún no conocen. Repetirlo con la misma fecha no hace nada, y puede
// pasar: el estado que se lee de la caché llega con algo de retraso.
func (r *Reconciler) restart(ctx context.Context, zs *v1alpha1.ZekSecret, change string) error {
	if change == zs.Status.LastChange {
		return nil
	}
	patch, err := json.Marshal(map[string]any{"spec": map[string]any{"template": map[string]any{"metadata": map[string]any{"annotations": map[string]string{annotationChange: change}}}}})
	if err != nil {
		return err
	}
	for _, w := range zs.Spec.Restart {
		var o client.Object
		switch w.Kind {
		case "Deployment":
			o = &appsv1.Deployment{}
		case "StatefulSet":
			o = &appsv1.StatefulSet{}
		case "DaemonSet":
			o = &appsv1.DaemonSet{}
		}
		o.SetNamespace(zs.Namespace)
		o.SetName(w.Name)
		err := r.Patch(ctx, o, client.RawPatch(types.MergePatchType, patch))
		switch {
		case apierrors.IsNotFound(err):
			return failf("RestartFailed", "El Secret está al día, pero no existe %s/%s, que pide spec.restart.", w.Kind, w.Name)
		case apierrors.IsForbidden(err):
			return failf("RestartFailed", "El Secret está al día, pero el operador no tiene permiso para reiniciar %s/%s. Aplica deploy/kubernetes/restart.yaml.", w.Kind, w.Name)
		case err != nil:
			return err
		}
	}
	zs.Status.LastChange = change
	return nil
}

// ------------------------------------------------- Protección contra retroceso

func (r *Reconciler) known(zs *v1alpha1.ZekSecret, origin string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.seen[client.ObjectKeyFromObject(zs)]
	return ok && h.owner == zs.UID && h.origin == origin
}

func (r *Reconciler) forget(name types.NamespacedName) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.seen, name)
}

// checkRollback rechaza versiones anteriores a las ya vistas: un servidor
// manipulado podría devolver un valor antiguo, que se descifra sin problemas.
func (r *Reconciler) checkRollback(zs *v1alpha1.ZekSecret, origin string, secrets []vault.Secret) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := client.ObjectKeyFromObject(zs)
	h := r.seen[name]
	if h.owner != zs.UID {
		h.versions = map[uuid.UUID]uint32{}
	}
	for _, s := range secrets {
		if s.Version < h.versions[s.ID] {
			return failf("Rollback", "Zek ha devuelto una versión anterior a la que ya se había visto. El Secret no se ha tocado. Si un administrador restauró una copia de seguridad, confírmalo con esa persona y reinicia el operador.")
		}
	}
	h.owner, h.origin = zs.UID, origin
	for _, s := range secrets {
		h.versions[s.ID] = s.Version
	}
	if r.seen == nil {
		r.seen = map[types.NamespacedName]history{}
	}
	r.seen[name] = h
	return nil
}

// --------------------------------------------------------------------- Ayudas

// originOf resume todo lo que decide el contenido, salvo los propios secretos.
// El 1 inicial es la versión de este formato: súbelo si cambia cómo se escribe.
func originOf(zs *v1alpha1.ZekSecret, server string, token *crypto.Token) (string, error) {
	b, err := json.Marshal([]any{1, zs.UID, zs.Spec.Keys, server, token.PublicID})
	return fmt.Sprintf("%x", sha256.Sum256(b)), err
}

// checksum no revela nada nuevo: quien puede leerlo ya ve los datos.
func checksum(data map[string][]byte) string {
	b, err := json.Marshal(data) // con las claves en orden
	if err != nil {
		panic(err) // un mapa de bytes siempre se puede codificar
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func intact(s *corev1.Secret, origin string) bool {
	return s.Labels[ManagedByLabel] == ManagedBy && s.Annotations[annotationOrigin] == origin && s.Annotations[annotationChecksum] == checksum(s.Data)
}

// jitter reparte las consultas hasta un 10 % después de lo pedido.
func jitter(d time.Duration) time.Duration {
	return d + rand.N(d/10+1) //nolint:gosec // no protege nada
}

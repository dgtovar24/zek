// zek-operator lleva los secretos de Zek a un clúster de Kubernetes y los
// descifra dentro de él.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/dgtovar24/zek/cli/operator/api/v1alpha1"
	"github.com/dgtovar24/zek/cli/operator/internal/controller"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "zek-operator:", err)
		os.Exit(1)
	}
}

func run() error {
	namespaces := flag.String("namespaces", "", "espacios de nombres que atiende, separados por comas (vacío: todos)")
	metrics := flag.String("metrics-bind-address", "0", "dirección de las métricas de Prometheus, por ejemplo :8080 (0: desactivadas)")
	probes := flag.String("health-probe-bind-address", ":8081", "dirección de /healthz y /readyz")
	elect := flag.Bool("leader-elect", false, "elige una sola réplica activa")
	flag.Parse()

	ctrl.SetLogger(logr.FromSlogHandler(slog.NewJSONHandler(os.Stderr, nil)))
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		return err
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		return err
	}
	opts := controller.Options(scheme, *namespaces)
	opts.Metrics = server.Options{BindAddress: *metrics}
	opts.HealthProbeBindAddress = *probes
	opts.LeaderElection = *elect
	opts.LeaderElectionID = "zek-operator"
	opts.LeaderElectionReleaseOnCancel = true // el proceso termina en cuanto para

	conf, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	mgr, err := ctrl.NewManager(conf, opts)
	if err != nil {
		return err
	}
	r := &controller.Reconciler{Client: mgr.GetClient(), Recorder: mgr.GetEventRecorder(controller.ManagedBy), Version: version}
	if err := r.SetupWithManager(mgr); err != nil {
		return err
	}
	if err := mgr.AddHealthzCheck("ping", healthz.Ping); err != nil {
		return err
	}
	if err := mgr.AddReadyzCheck("ping", healthz.Ping); err != nil {
		return err
	}
	return mgr.Start(ctrl.SetupSignalHandler())
}

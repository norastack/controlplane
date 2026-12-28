// Command manageronly observes ConfigMaps on an existing cluster.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/norastack/controlplane/manager"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/clientcmd"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

func run(ctx context.Context, kubeconfig string) error {
	if kubeconfig == "" {
		return fmt.Errorf("--kubeconfig is required")
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		return err
	}
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		return err
	}
	observer := manager.Controller{Name: "configmap-observer", Setup: func(m ctrl.Manager) error {
		return ctrl.NewControllerManagedBy(m).For(&corev1.ConfigMap{}).Complete(reconcile.Func(func(_ context.Context, req ctrl.Request) (ctrl.Result, error) {
			fmt.Println(req.NamespacedName)
			return ctrl.Result{}, nil
		}))
	}}
	return manager.Run(ctx, cfg, ctrl.Options{Scheme: scheme}, observer)
}

func main() {
	// controller-runtime registers kubeconfig on the default FlagSet.
	flags := flag.NewFlagSet("observer", flag.ExitOnError)
	config := flags.String("kubeconfig", "", "path to the target cluster kubeconfig")
	flags.Parse(os.Args[1:])
	if err := run(ctrl.SetupSignalHandler(), *config); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

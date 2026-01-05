package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/jstralko/multi-kxt/internal/ui"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/klog/v2"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ClientsetList holds a clientset and its associated context name
type ClientsetList struct {
	ContextName string
	Clientset   *kubernetes.Clientset
}

func main() {
	// Initialize slog to write to out.log (overwrites on each run)
	logFile, err := os.Create("out.log")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create log file: %v\n", err)
		os.Exit(1)
	}
	defer logFile.Close()

	// Write to both stdout and file
	multiWriter := io.MultiWriter(os.Stdout, logFile)
	logger := slog.New(slog.NewTextHandler(multiWriter, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	slog.SetDefault(logger)

	slog.Info("Multi-kxt starting")

	if err := run(); err != nil {
		slog.Error("Application error", "error", err)
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	slog.Info("Multi-kxt exiting")
}

// healthCheck verifies that the cluster is reachable
// Returns error if cluster is unreachable, nil otherwise
func healthCheck(c ClientsetList) {
	// Try a simple API call - discovery is lightweight
	// The context timeout is managed by the caller
	_, err := c.Clientset.Discovery().ServerVersion()
	if err != nil {
		slog.Error("Cluster unreachable", "context", c.ContextName, "error", err)
		return
	}

	slog.Info("Cluster Reachable", "context", c.ContextName)
}

// getKubeconfigPath returns the path to the kubeconfig file
func getKubeconfigPath() string {
	// Check KUBECONFIG environment variable
	kubeconfigPath := os.Getenv("KUBECONFIG")

	// Fall back to default location
	if kubeconfigPath == "" {
		homeDir, _ := os.UserHomeDir()
		kubeconfigPath = filepath.Join(homeDir, ".kube", "config")
	}

	return kubeconfigPath
}

func getPods(c ClientsetList) {
	// List all pods in a namespace
	pods, _ := c.Clientset.CoreV1().Pods("incite").List(context.Background(), metav1.ListOptions{})

	// Iterate through pods
	for _, pod := range pods.Items {
		slog.Info("Pod found", "context", c.ContextName, "name", pod.Name, "namespace", pod.Namespace)
	}
}

// NewClient creates a new Kubernetes client
// It attempts to load the kubeconfig from the following locations in order:
// 1. KUBECONFIG environment variable
// 2. ~/.kube/config
// 3. In-cluster config (when running inside a pod)
// NewClientsets creates Kubernetes clients for all available contexts
func NewClientsets() ([]ClientsetList, error) {
	var clientsets []ClientsetList

	slog.Info("Loading Kubernetes configuration")

	kubeconfigPath := getKubeconfigPath()
	loadingRules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: kubeconfigPath}

	// Create clientsets for both tst-e1 clusters
	Contexts := []string{"zuse1t1lexi", "zuse1t1lexi0"}
	for _, contextName := range Contexts {
		slog.Info("Creating clientset for context", "context", contextName)

		// Create config override to use specific context
		config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
			loadingRules,
			&clientcmd.ConfigOverrides{
				CurrentContext: contextName,
			},
		).ClientConfig()
		if err != nil {
			slog.Error("Failed to build config for context", "context", contextName, "error", err)
			continue
		}

		// Create clientset for this context
		clientset, err := kubernetes.NewForConfig(config)
		if err != nil {
			slog.Error("Failed to create clientset for context", "context", contextName, "error", err)
			continue
		}

		clientsets = append(clientsets, ClientsetList{
			ContextName: contextName,
			Clientset:   clientset,
		})

		slog.Info("Successfully created clientset", "context", contextName)
	}

	if len(clientsets) == 0 {
		return nil, fmt.Errorf("no valid clientsets created")
	}

	slog.Info("Loaded clientsets for contexts", "count", len(clientsets))
	return clientsets, nil
}

func run() error {
	// Create context for graceful shutdown
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle interrupt signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		cancel()
	}()

	// Configure klog flags to avoid writing to stderr
	// We need to use the flag package to set these as klog uses flags
	// Note: We ignore errors here as flags might be already parsed/set
	// Set stderrthreshold to FATAL so only fatal errors go to stderr (if any)
	// Set logtostderr to false
	// We use direct flag manipulation for klog
	// Make sure to import "flag"
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	klog.InitFlags(fs)
	fs.Set("logtostderr", "false")
	fs.Set("stderrthreshold", "FATAL") // Only FATAL logs go to stderr
	fs.Set("alsologtostderr", "false")

	// Initialize Kubernetes client
	clientsets, err := NewClientsets()
	if err != nil {
		return fmt.Errorf("failed to create Kubernetes client: %w", err)
	}

	healthCheck(clientsets[0])
	healthCheck(clientsets[1])

	getPods(clientsets[0])
	getPods(clientsets[1])

	ui.RenderUI()

	return nil
}

package main

import (
	"flag"
	"log"
	"os"

	argocdcontroller "github.com/mcp-platform/devops-automation/argocd-controller"
)

func main() {
	addr := flag.String("addr", ":8094", "listen address")
	serverURL := flag.String("argocd-url", "", "ArgoCD server URL (empty = mock mode)")
	flag.Parse()

	authToken := os.Getenv("ARGOCD_AUTH_TOKEN")

	controller := argocdcontroller.NewArgoCDController(*serverURL, authToken)

	if *serverURL == "" {
		log.Println("no ArgoCD server URL provided, running in mock mode")
	}

	server := argocdcontroller.NewServer(controller)
	log.Fatal(server.ListenAndServe(*addr))
}

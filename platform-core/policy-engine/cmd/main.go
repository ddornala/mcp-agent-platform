package main

import (
	"flag"
	"log"
	"os"

	policyengine "github.com/mcp-platform/platform-core/policy-engine"
)

func main() {
	addr := flag.String("addr", ":8091", "listen address")
	policyDir := flag.String("policy-dir", "", "directory containing .rego policy files")
	flag.Parse()

	if *policyDir == "" {
		// Default to a policies/ subdirectory relative to the working directory.
		wd, err := os.Getwd()
		if err != nil {
			log.Fatalf("failed to get working directory: %v", err)
		}
		defaultDir := wd + "/policies"
		policyDir = &defaultDir
	}

	log.Printf("loading policies from %s", *policyDir)

	engine, err := policyengine.NewPolicyEngine(*policyDir)
	if err != nil {
		log.Fatalf("failed to create policy engine: %v", err)
	}

	policies := engine.ListPolicies()
	log.Printf("loaded %d policies", len(policies))
	for _, p := range policies {
		log.Printf("  - %s (%s)", p.Name, p.Path)
	}

	server := policyengine.NewServer(engine)
	log.Fatal(server.ListenAndServe(*addr))
}

package main

import (
	"flag"
	"log"

	terraformcontroller "github.com/mcp-platform/devops-automation/terraform-controller"
)

func main() {
	addr := flag.String("addr", ":8092", "listen address")
	workDir := flag.String("work-dir", ".", "default Terraform working directory")
	mockMode := flag.Bool("mock", true, "run in mock mode without invoking terraform binary")
	flag.Parse()

	log.Printf("starting terraform-controller (mock=%v, work_dir=%s)", *mockMode, *workDir)

	controller := terraformcontroller.NewTerraformController(*workDir, *mockMode)
	server := terraformcontroller.NewServer(controller)
	log.Fatal(server.ListenAndServe(*addr))
}

//go:build cups_agent

package main

import (
	"log"
	"os"
)

func main() {
	// Always execute hardware operations locally, even if the host passes
	// Web deployment variables to both services.
	os.Unsetenv("CUPS_WEB_DEPLOYMENT")
	runningCUPSAgent = true
	log.Fatal(serveCUPSAgent())
}

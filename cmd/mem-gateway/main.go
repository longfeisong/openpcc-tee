package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/openpcc/openpcc/gateway"
)

func main() {
	fmt.Println("gateway")

	// Keep key validity relative to process start so local dev does not break when
	// hard-coded dates pass (must stay aligned with cmd/test-client rotation periods).
	now := time.Now()
	cfg := gateway.Config{
		Keys: []gateway.Key{
			{
				ID:          1,
				Seed:        "0f4eda2e6c806018fb1082a6b0d8dc30c3aee556b41ac47cda7db81a57985997",
				ActiveFrom:  now.Add(-time.Hour),
				ActiveUntil: now.AddDate(1, 0, 0),
			},
		},
		BankURL:   "http://localhost:3500",
		RouterURL: "http://localhost:3600",
	}

	gateway, err := gateway.NewGateway(cfg)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	// nosemgrep: go.lang.security.audit.net.use-tls.use-tls
	err = http.ListenAndServe(":3200", gateway)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

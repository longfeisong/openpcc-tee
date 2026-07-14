package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/openpcc/openpcc/app"
	"github.com/openpcc/openpcc/app/httpapp"
	"github.com/openpcc/openpcc/router/agent"
	"github.com/openpcc/openpcc/uuidv7"
)

type RouterComConfig struct {
	// HTTP is http server related config
	HTTP *httpapp.Config `yaml:"http"`
	// RouterCom is router_com service specific config
	RouterCom *RCSConfig `yaml:"router_com"`
	// RouterAgent is config related to registering with the router
	RouterAgent *agent.Config `yaml:"router_agent"`
	// Models is the list of LLMs installed on the system
	Models []string `yaml:"models"`
}

func main() {
	fmt.Println("Computing")

	nodeName := envDefault("OPENPCC_MEM_COMPUTE_NODE_NAME", "party-1")
	port := envDefault("OPENPCC_MEM_COMPUTE_PORT", "3700")
	routerBaseURL := envDefault("OPENPCC_MEM_COMPUTE_ROUTER_URL", "http://localhost:3600")
	shareDir := os.Getenv("OPENPCC_MEM_COMPUTE_SHARE_DIR")
	if shareDir == "" {
		shareDir = "/tmp/openpcc-secret-shares/" + nodeName
	}

	tpmOperator := &TPMOperator{
		childKeyHandle:          0x81000000,
		primaryKeyHandle:        0x81010001,
		rekCreationTicketHandle: 0x01c0000A,
		rekCreationHashHandle:   0x01c0000B,
		attestationKeyHandle:    0x81000003,
		device:                  NewTPMInMemorySimulator(),
	}

	err := setupTPM(context.Background(), tpmOperator)
	if err != nil {
		slog.Error("TPM setup failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		err = errors.Join(err, tpmOperator.Close())
	}()

	// generate fake attestation
	evidence, err := collectFakeTPMEvidence(tpmOperator)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	fmt.Println(" HERE EV", evidence)
	// register with router

	// start with default config and override by loading from
	// YAML file and/or environment.
	cfg := &RouterComConfig{
		HTTP:      httpapp.DefaultStreamingConfig(),
		RouterCom: DefaultConfig(),
		RouterAgent: &agent.Config{
			Tags:                []string{"llm", "test-model"},
			NodeTargetURL:       "http://localhost:" + port + "/generate",
			NodeHealthcheckURL:  "http://localhost:" + port + "/_health",
			TwoPartyEndpointURL: "http://localhost:" + port,
			HeartbeatInterval:   1 * time.Minute,
			RouterBaseURL:       routerBaseURL,
		},
		Models: []string{"test-model"},
	}

	cfg.HTTP.Port = port
	cfg.RouterCom.Worker.LLMBaseURL = os.Getenv("QWEN_API_URL")
	cfg.RouterCom.SecretShare = &SecretShareConfig{
		NodeName:  nodeName,
		Directory: shareDir,
	}

	// allow overriding models via QWEN_MODEL env var for local dev
	if m := os.Getenv("QWEN_MODEL"); m != "" {
		cfg.Models = []string{m}
		cfg.RouterAgent.Tags = []string{"llm"}
	} else {
		// Ensure tags and models match what test-client defaults to when no env var is set
		cfg.Models = []string{"Qwen3-0.6B-Q8_0.gguf"}
		cfg.RouterAgent.Tags = []string{"llm"}
	}

	if len(cfg.Models) == 0 {
		slog.Error("Invalid config: no models provided")
	}
	for _, model := range cfg.Models {
		cfg.RouterAgent.Tags = append(cfg.RouterAgent.Tags, "model="+model)
		cfg.RouterCom.Worker.Models = append(cfg.RouterCom.Worker.Models, model)
	}

	// setup routercom as an http app
	rtrcom, err := NewRouterCom(cfg.RouterCom, evidence, *tpmOperator.device.tpmHandle)
	if err != nil {
		slog.Error("failed to create routercom service", "error", err)
		os.Exit(1)
	}

	defer func() {
		err = errors.Join(err, rtrcom.Close())
	}()

	// setup the router agent
	id, err := uuidv7.New()
	if err != nil {
		slog.Error("failed to generate uuid for routercom", "error", err)
		os.Exit(1)
	}

	rtragent, err := agent.New(id, cfg.RouterAgent, rtrcom.Evidence())
	if err != nil {
		slog.Error("failed to create new router agent", "error", err)
		os.Exit(1)
	}

	a := app.NewMulti(
		httpapp.New(cfg.HTTP, rtrcom),
		rtragent,
	)

	// run the app until it exits or signals received
	ctx, _ := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	app.Run(ctx, a, func() (context.Context, context.CancelFunc) {
		// signals received during graceful shutdown cause immediate exit
		return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	})

	fmt.Println("ALLDONE")

	// listen, decode, respond all in one go

}

func envDefault(name, fallback string) string {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	return value
}

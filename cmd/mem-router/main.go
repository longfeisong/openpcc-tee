// Copyright 2025 Nonvolatile Inc. d/b/a Confident Security

// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at

//     https://www.apache.org/licenses/LICENSE-2.0

// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/openpcc/openpcc/anonpay"
	"github.com/openpcc/openpcc/app"
	"github.com/openpcc/openpcc/app/httpapp"
	"github.com/openpcc/openpcc/internal/test/anonpaytest"
	"github.com/openpcc/openpcc/otel/otelutil"
	"github.com/openpcc/openpcc/router"
	"github.com/openpcc/openpcc/router/health"
	"github.com/openpcc/openpcc/uuidv7"
)

type Config struct {
	// HTTP is HTTP serving config
	HTTP *httpapp.Config `yaml:"http"`
	// Healthchecker is config for checking on the health of compute nodes
	Healthchecker *health.CheckerConfig `yaml:"healthchecker"`
	// HealthGrader is config for interpreting a history of health checks
	HealthGrader *health.GraderConfig `yaml:"healthgrader"`
	// How often to re-evaluate and clean up old data.
	CleanupInterval time.Duration `yaml:"cleanup_interval"`
}

const serviceName = "memrouter"

func main() {
	code := run(context.Background())
	os.Exit(code)
}

func run(ctx context.Context) int {

	shutdown, err := otelutil.Init(context.Background(), serviceName)
	if err != nil {
		slog.Error("failed to init opentelemetry", "error", err)
		return 1
	}
	defer shutdown(context.Background())

	// start with default config and override by loading from
	// YAML file and/or environment.
	httpConfig := httpapp.DefaultStreamingConfig()
	httpConfig.Port = "3600"
	cfg := &Config{
		HTTP:            httpConfig,
		Healthchecker:   health.DefaultCheckerConfig(),
		HealthGrader:    health.DefaultGraderConfig(),
		CleanupInterval: time.Second * 30,
	}

	cfg.Healthchecker.Interval = 2 * time.Second

	// setup a health grader to evaluate nodes with.
	grader, err := health.NewGrader(cfg.HealthGrader)
	if err != nil {
		slog.Error("failed to create health grader", "error", err)
		return 1
	}

	// create a router.
	rtrID, err := uuidv7.New()
	if err != nil {
		slog.Error("failed to generate id for router", "error", err)
		return 1
	}

	rtr := router.New(rtrID, router.GradedNodeEvaluator(grader, cfg.CleanupInterval))

	// Local dev uses the same test issuer + in-memory nonce locker as router tests.
	paymentProcessor := anonpay.NewProcessor(anonpaytest.MustNewIssuer(), &anonpaytest.NoopNonceLocker{})
	httpHandler, err := router.NewHTTPHandler(rtr, paymentProcessor)
	if err != nil {
		slog.Error("failed to create router http handler", "error", err)
		return 1
	}

	// setup router healthchecker that calls the clusterMember
	healthchecker := health.NewChecker(context.Background(), cfg.Healthchecker, rtr)

	// compose the apps together to run a healthchecking, http serving, cluster member.
	a := app.NewMulti(
		httpapp.New(cfg.HTTP, httpHandler),
		healthchecker)

	// run the app until it exits or signals received
	ctx, _ = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)

	code := app.Run(ctx, a, func() (context.Context, context.CancelFunc) {
		// signals received during graceful shutdown cause immediate exit
		return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	})

	return code
}

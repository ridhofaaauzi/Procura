package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/config"
	"github.com/procura/procura/backend/internal/modules/access"
	"github.com/procura/procura/backend/internal/modules/approval"
	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/modules/department"
	"github.com/procura/procura/backend/internal/modules/identity"
	"github.com/procura/procura/backend/internal/modules/po"
	"github.com/procura/procura/backend/internal/modules/pr"
	"github.com/procura/procura/backend/internal/modules/quotation"
	"github.com/procura/procura/backend/internal/modules/vendor"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/database"
	"github.com/procura/procura/backend/internal/platform/logger"
	"github.com/procura/procura/backend/internal/server"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logger.New(cfg.Env, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	tokens := auth.NewTokenIssuer(cfg.JWTSecret, 15*time.Minute)
	accessSvc := access.NewService(pool)
	accessHandler := access.NewHandler(accessSvc, log)
	auditHandler := audit.NewHandler(audit.NewService(pool), log)
	identityHandler := identity.NewHandler(identity.NewService(pool, tokens), tokens, log, accessHandler)
	departmentHandler := department.NewHandler(department.NewService(pool), log)
	vendorHandler := vendor.NewHandler(vendor.NewService(pool), log)
	budgetSvc := budget.NewService(pool)
	budgetHandler := budget.NewHandler(budgetSvc, log)
	approvalSvc := approval.NewService(pool, accessSvc, budgetSvc)
	approvalHandler := approval.NewHandler(approvalSvc, log)
	prHandler := pr.NewHandler(pr.NewService(pool, accessSvc, approvalSvc), log)
	quotationHandler := quotation.NewHandler(quotation.NewService(pool), log)
	poHandler := po.NewHandler(po.NewService(pool, budgetSvc), log)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: server.NewRouter(log, pool, identityHandler.Mount,
			func(r chi.Router) { accessHandler.Mount(r, identityHandler.Authn) },
			func(r chi.Router) { auditHandler.Mount(r, identityHandler.Authn, accessHandler.Require) },
			func(r chi.Router) { departmentHandler.Mount(r, identityHandler.Authn, accessHandler.Require) },
			func(r chi.Router) { vendorHandler.Mount(r, identityHandler.Authn, accessHandler.Require) },
			func(r chi.Router) { budgetHandler.Mount(r, identityHandler.Authn, accessHandler.Require) },
			func(r chi.Router) {
				prHandler.Mount(r, identityHandler.Authn, accessHandler.Require, accessHandler.RequireAny)
				approvalHandler.Mount(r, identityHandler.Authn, accessHandler.Require)
				quotationHandler.Mount(r, identityHandler.Authn, accessHandler.Require)
				poHandler.Mount(r, identityHandler.Authn, accessHandler.Require)
			}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("server_start", "addr", cfg.HTTPAddr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("server_shutdown")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

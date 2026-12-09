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
	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/config"
	"github.com/procura/procura/backend/internal/modules/access"
	"github.com/procura/procura/backend/internal/modules/approval"
	"github.com/procura/procura/backend/internal/modules/attachment"
	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/modules/dashboard"
	"github.com/procura/procura/backend/internal/modules/department"
	"github.com/procura/procura/backend/internal/modules/goodsreceipt"
	"github.com/procura/procura/backend/internal/modules/identity"
	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/modules/platformadmin"
	"github.com/procura/procura/backend/internal/modules/po"
	"github.com/procura/procura/backend/internal/modules/pr"
	"github.com/procura/procura/backend/internal/modules/quotation"
	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/modules/vendor"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/database"
	"github.com/procura/procura/backend/internal/platform/httpx"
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

	pool, err := database.NewPoolWithOptions(ctx, cfg.DatabaseURL, database.PoolOptions{
		MaxConns:         int32(cfg.DBMaxConns),
		StatementTimeout: cfg.DBStatementTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	tokens := auth.NewTokenIssuer(cfg.JWTSecret, 15*time.Minute)
	platformTokens := auth.NewPlatformTokenIssuer(cfg.JWTSecret, 10*time.Minute)
	subSvc := subscription.NewService(pool).WithAllowInternalPaidUpgrade(!cfg.IsProduction())
	platformAdminSvc := platformadmin.NewService(pool, platformTokens).
		WithSubscription(subSvc).
		WithLockout(cfg.LoginMaxFailures, cfg.LoginLockoutDuration)
	platformAdminHandler := platformadmin.NewHandler(platformAdminSvc, platformTokens, log)
	if cfg.MidtransEnabled() {
		subSvc.WithGateway(subscription.NewMidtransGateway(cfg.MidtransServerKey, cfg.MidtransIsProduction), cfg.AppPublicURL)
		log.Info("billing_midtrans_enabled", "production", cfg.MidtransIsProduction)
	} else if cfg.IsProduction() {
		log.Warn("billing_paid_upgrade_unavailable", "reason", "MIDTRANS_SERVER_KEY belum dikonfigurasi pada produksi; upgrade berbayar ditolak (503)")
	}
	subHandler := subscription.NewHandler(subSvc, log)
	accessSvc := access.NewService(pool).WithSubscription(subSvc)
	accessHandler := access.NewHandler(accessSvc, log)
	// Undangan: token dikirim lewat email (outbox + worker) dan tidak pernah dikembalikan di respons, kecuali
	// pengembangan lokal (APP_ENV=development) tanpa SMTP. Di luar itu tanpa SMTP, undangan ditolak (503).
	identitySvc := identity.NewService(pool, tokens).
		WithSubscription(subSvc).
		WithLockout(cfg.LoginMaxFailures, cfg.LoginLockoutDuration).
		WithInvitationDelivery(identity.InviteDelivery{Email: cfg.SMTPEnabled(),
			ExposeToken: !cfg.SMTPEnabled() && cfg.Env == "development", PublicURL: cfg.AppPublicURL})
	if !cfg.SMTPEnabled() && cfg.Env != "development" {
		log.Warn("invitations_unavailable", "reason", "SMTP belum dikonfigurasi; pembuatan undangan akan ditolak")
	}
	auditHandler := audit.NewHandler(audit.NewService(pool), log)
	identityHandler := identity.NewHandler(identitySvc, tokens, log, accessHandler)
	departmentHandler := department.NewHandler(department.NewService(pool), log)
	vendorHandler := vendor.NewHandler(vendor.NewService(pool), log)
	budgetSvc := budget.NewService(pool)
	budgetHandler := budget.NewHandler(budgetSvc, log)
	notificationSvc := notification.NewService(pool, cfg.SMTPEnabled()).WithSubscription(subSvc)
	subSvc.WithNotifications(accessSvc, func(ctx context.Context, tx pgx.Tx, orgID string, recipients []string, typ, title, body, entityType, entityID string) error {
		return notificationSvc.Notify(ctx, tx, orgID, recipients, notification.Message{
			Type: typ, Title: title, Body: body, EntityType: entityType, EntityID: entityID,
		})
	})
	notificationHandler := notification.NewHandler(notificationSvc, log)
	approvalSvc := approval.NewService(pool, accessSvc, budgetSvc, notificationSvc).WithSubscription(subSvc)
	approvalHandler := approval.NewHandler(approvalSvc, log)
	prHandler := pr.NewHandler(pr.NewService(pool, accessSvc, approvalSvc), log)
	quotationHandler := quotation.NewHandler(quotation.NewService(pool), log)
	poHandler := po.NewHandler(po.NewService(pool, budgetSvc, notificationSvc), log)
	grnHandler := goodsreceipt.NewHandler(goodsreceipt.NewService(pool, notificationSvc), log)
	dashboardHandler := dashboard.NewHandler(dashboard.NewService(pool, accessSvc), log)
	attStore, err := attachment.NewLocalStore(cfg.AttachmentsDir)
	if err != nil {
		return err
	}
	attachmentHandler := attachment.NewHandler(attachment.NewService(pool, accessSvc, attStore), log)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: server.NewRouterWith(server.Options{
			HSTS: cfg.IsProduction(), RequestTimeout: cfg.RequestTimeout, CORSOrigins: cfg.CORSAllowedOrigins, TrustedProxies: cfg.TrustedProxies,
			APILimiter:   httpx.NewLimiter(cfg.RateLimitAPIPerMin, cfg.RateLimitAPIBurst),
			AuthLimiter:  httpx.NewLimiter(cfg.RateLimitAuthPerMin, cfg.RateLimitAuthBurst),
			MetricsToken: cfg.MetricsToken,
			MetricsProbe: func(ctx context.Context) (server.DBMetrics, error) {
				var m server.DBMetrics
				err := pool.QueryRow(ctx, `SELECT
					(SELECT count(*) FROM outbound_emails WHERE status='pending'),
					(SELECT count(*) FROM outbound_emails WHERE status='failed'),
					(SELECT count(*) FROM organization_subscriptions WHERE status='past_due'),
					(SELECT count(*) FROM subscription_invoices WHERE status='open')`).
					Scan(&m.OutboundEmailsPending, &m.OutboundEmailsFailed, &m.SubscriptionsPastDue, &m.InvoicesOpen)
				return m, err
			},
		}, log, pool, identityHandler.Mount,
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
				grnHandler.Mount(r, identityHandler.Authn, accessHandler.Require)
				notificationHandler.Mount(r, identityHandler.Authn, accessHandler.Require)
				dashboardHandler.Mount(r, identityHandler.Authn)
				attachmentHandler.Mount(r, identityHandler.Authn)
				subHandler.Mount(r, identityHandler.Authn, accessHandler.Require)
				platformAdminHandler.Mount(r)
			}),
		// Batas koneksi: cegah slowloris dan koneksi menggantung; WriteTimeout > RequestTimeout agar respons error sempat terkirim.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      cfg.RequestTimeout + 15*time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}

	// Worker pengiriman email (outbox); hanya jalan bila SMTP dikonfigurasi. Berhenti bersama sinyal shutdown.
	workerDone := make(chan struct{})
	if cfg.SMTPEnabled() {
		worker := notification.NewWorker(pool, &notification.SMTPSender{Host: cfg.SMTPHost, Port: cfg.SMTPPort,
			User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.SMTPFrom}, notification.WorkerConfig{}, log)
		go func() {
			defer close(workerDone)
			worker.Run(ctx)
		}()
		log.Info("notification_email_enabled", "smtp_host", cfg.SMTPHost)
	} else {
		close(workerDone)
		log.Info("notification_email_disabled", "reason", "SMTP tidak dikonfigurasi; hanya notifikasi in-app")
	}

	// Worker siklus langganan: cek grace period habis, periode berakhir, dan pengingat 3 hari sebelum habis.
	subWorkerDone := make(chan struct{})
	subWorker := subscription.NewWorker(subSvc, subscription.WorkerConfig{}, log)
	go func() {
		defer close(subWorkerDone)
		subWorker.Run(ctx)
	}()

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
	shutdownErr := srv.Shutdown(shutdownCtx)
	select {
	case <-workerDone:
	case <-shutdownCtx.Done():
	}
	select {
	case <-subWorkerDone:
	case <-shutdownCtx.Done():
	}
	return shutdownErr
}

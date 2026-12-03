package subscription

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/audit"
)

const (
	defaultWorkerInterval = 15 * time.Minute
	defaultWorkerBatch    = 50
	expiringSoonWindow    = 3 * 24 * time.Hour
)

type WorkerConfig struct {
	Interval  time.Duration // default 15 menit
	BatchSize int           // default 50 organisasi per siklus
}

type CycleSummary struct {
	DowngradedAfterGrace     int
	DowngradedAfterCancel    int
	MarkedPastDue            int
	ExpiringRemindersCreated int
}

// Worker menjalankan pemeliharaan siklus langganan secara periodik:
// 1. Menurunkan organisasi past_due yang grace period-nya habis ke paket Starter (OQ-02).
// 2. Memproses periode berbayar yang telah berakhir (turun ke Starter bila cancel_at_period_end, atau masuk past_due 7 hari).
// 3. Mengirim pengingat 3 hari sebelum masa aktif berakhir (maksimal 1 kali per periode).
type Worker struct {
	svc *Service
	cfg WorkerConfig
	log *slog.Logger
}

func NewWorker(svc *Service, cfg WorkerConfig, log *slog.Logger) *Worker {
	if cfg.Interval <= 0 {
		cfg.Interval = defaultWorkerInterval
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultWorkerBatch
	}
	if log == nil {
		log = slog.Default()
	}
	return &Worker{svc: svc, cfg: cfg, log: log}
}

// Run menjalankan loop periodik sampai ctx dibatalkan.
func (w *Worker) Run(ctx context.Context) {
	w.runOnce(ctx)
	t := time.NewTicker(w.cfg.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.runOnce(ctx)
		}
	}
}

func (w *Worker) runOnce(ctx context.Context) {
	summary, err := w.ProcessOnce(ctx)
	if err != nil {
		if ctx.Err() == nil {
			w.log.Error("subscription_worker_error", "error", err)
		}
		return
	}
	if summary.DowngradedAfterGrace > 0 || summary.DowngradedAfterCancel > 0 ||
		summary.MarkedPastDue > 0 || summary.ExpiringRemindersCreated > 0 {
		w.log.Info("subscription_worker_cycle",
			"downgraded_after_grace", summary.DowngradedAfterGrace,
			"downgraded_after_cancel", summary.DowngradedAfterCancel,
			"marked_past_due", summary.MarkedPastDue,
			"expiring_reminders", summary.ExpiringRemindersCreated,
		)
	}
}

// ProcessOnce mengeksekusi satu siklus penuh secara aman untuk multi-instance (FOR UPDATE SKIP LOCKED).
func (w *Worker) ProcessOnce(ctx context.Context) (CycleSummary, error) {
	var sum CycleSummary
	var err error
	if sum.DowngradedAfterGrace, err = w.downgradeExpiredGracePeriods(ctx); err != nil {
		return sum, err
	}
	if sum.DowngradedAfterCancel, sum.MarkedPastDue, err = w.processEndedPeriods(ctx); err != nil {
		return sum, err
	}
	if sum.ExpiringRemindersCreated, err = w.sendExpiringReminders(ctx); err != nil {
		return sum, err
	}
	return sum, nil
}

func (w *Worker) downgradeExpiredGracePeriods(ctx context.Context) (int, error) {
	now := w.svc.now().UTC()
	var count int
	err := w.svc.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT organization_id, plan_code
			FROM organization_subscriptions
			WHERE status = 'past_due' AND grace_period_ends_at IS NOT NULL AND grace_period_ends_at <= $1
			ORDER BY grace_period_ends_at ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED`, now, w.cfg.BatchSize)
		if err != nil {
			return err
		}
		type item struct{ orgID, plan string }
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.orgID, &it.plan); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, it := range items {
			if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
				SET plan_code = 'starter',
				    status = 'active',
				    current_period_start = $2,
				    current_period_end = NULL,
				    grace_period_ends_at = NULL,
				    cancel_at_period_end = false,
				    provider = NULL,
				    updated_at = now()
				WHERE organization_id = $1`, it.orgID, now); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{
				OrgID:      it.orgID,
				Action:     "subscription.plan_change",
				EntityType: "subscription",
				EntityID:   it.orgID,
				Metadata: map[string]any{
					"from_plan": it.plan,
					"to_plan":   PlanStarter,
					"reason":    "grace_period_expired",
				},
			}); err != nil {
				return err
			}
			if err := w.svc.notifyOrgManagers(ctx, tx, it.orgID,
				"subscription.downgraded",
				"Paket diturunkan otomatis ke Starter",
				"Masa tenggang pembayaran telah berakhir sehingga paket organisasi diturunkan ke Starter. Seluruh data historis tetap aman dan dapat diakses.",
				"subscription", it.orgID,
			); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	return count, err
}

func (w *Worker) processEndedPeriods(ctx context.Context) (downgraded int, pastDue int, err error) {
	now := w.svc.now().UTC()
	err = w.svc.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT organization_id, plan_code, status, cancel_at_period_end
			FROM organization_subscriptions
			WHERE plan_code <> 'starter'
			  AND status IN ('active', 'trialing')
			  AND current_period_end IS NOT NULL
			  AND current_period_end <= $1
			ORDER BY current_period_end ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED`, now, w.cfg.BatchSize)
		if err != nil {
			return err
		}
		type item struct {
			orgID, plan, status string
			cancelAtEnd         bool
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.orgID, &it.plan, &it.status, &it.cancelAtEnd); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, it := range items {
			if it.cancelAtEnd || it.status == "trialing" {
				if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
					SET plan_code = 'starter',
					    status = 'active',
					    current_period_start = $2,
					    current_period_end = NULL,
					    trial_ends_at = NULL,
					    grace_period_ends_at = NULL,
					    cancel_at_period_end = false,
					    provider = NULL,
					    updated_at = now()
					WHERE organization_id = $1`, it.orgID, now); err != nil {
					return err
				}
				reason := "period_ended_cancelled"
				if it.status == "trialing" {
					reason = "trial_ended"
				}
				if err := audit.Record(ctx, tx, audit.Entry{
					OrgID:      it.orgID,
					Action:     "subscription.plan_change",
					EntityType: "subscription",
					EntityID:   it.orgID,
					Metadata: map[string]any{
						"from_plan": it.plan,
						"to_plan":   PlanStarter,
						"reason":    reason,
					},
				}); err != nil {
					return err
				}
				if err := w.svc.notifyOrgManagers(ctx, tx, it.orgID,
					"subscription.downgraded",
					"Langganan berakhir — kembali ke paket Starter",
					"Periode paket berbayar Anda telah selesai dan organisasi kini menggunakan paket Starter. Seluruh data lama tetap aman.",
					"subscription", it.orgID,
				); err != nil {
					return err
				}
				downgraded++
			} else {
				graceEnd := now.Add(gracePeriodDuration)
				if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
					SET status = 'past_due',
					    grace_period_ends_at = $2,
					    updated_at = now()
					WHERE organization_id = $1`, it.orgID, graceEnd); err != nil {
					return err
				}
				if err := audit.Record(ctx, tx, audit.Entry{
					OrgID:      it.orgID,
					Action:     "subscription.past_due",
					EntityType: "subscription",
					EntityID:   it.orgID,
					Metadata: map[string]any{
						"plan_code":            it.plan,
						"grace_period_ends_at": graceEnd.Format(time.RFC3339),
						"reason":               "period_expired",
					},
				}); err != nil {
					return err
				}
				if err := w.svc.notifyOrgManagers(ctx, tx, it.orgID,
					"subscription.past_due",
					"Masa aktif langganan berakhir — masa tenggang 7 hari",
					fmt.Sprintf("Periode paket %s telah berakhir. Selesaikan pembayaran sebelum %s agar paket tidak turun otomatis ke Starter.",
						it.plan, graceEnd.Format("02 Jan 2006")),
					"subscription", it.orgID,
				); err != nil {
					return err
				}
				pastDue++
			}
		}
		return nil
	})
	return downgraded, pastDue, err
}

func (w *Worker) sendExpiringReminders(ctx context.Context) (int, error) {
	now := w.svc.now().UTC()
	horizon := now.Add(expiringSoonWindow)
	var count int
	err := w.svc.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT os.organization_id, p.name, os.current_period_end
			FROM organization_subscriptions os
			JOIN plans p ON p.code = os.plan_code
			WHERE os.plan_code <> 'starter'
			  AND os.status = 'active'
			  AND os.current_period_end IS NOT NULL
			  AND os.current_period_end > $1
			  AND os.current_period_end <= $2
			  AND NOT EXISTS (
			      SELECT 1 FROM notifications n
			      WHERE n.organization_id = os.organization_id
			        AND n.type = 'subscription.expiring_soon'
			        AND n.created_at >= os.current_period_start
			  )
			ORDER BY os.current_period_end ASC
			LIMIT $3
			FOR UPDATE OF os SKIP LOCKED`, now, horizon, w.cfg.BatchSize)
		if err != nil {
			return err
		}
		type item struct {
			orgID, planName string
			periodEnd       time.Time
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.orgID, &it.planName, &it.periodEnd); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, it := range items {
			if err := w.svc.notifyOrgManagers(ctx, tx, it.orgID,
				"subscription.expiring_soon",
				fmt.Sprintf("Langganan %s segera berakhir", it.planName),
				fmt.Sprintf("Masa aktif paket %s Anda akan berakhir pada %s. Perpanjang paket di halaman Langganan agar fitur lanjutan tetap aktif.",
					it.planName, it.periodEnd.UTC().Format("02 Jan 2006")),
				"subscription", it.orgID,
			); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	return count, err
}

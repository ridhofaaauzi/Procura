package notification_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

var year = time.Now().UTC().Year()

type world struct {
	e                  *testutil.Env
	owner, req, m1, m2 testutil.Actor
	proc, fin          testutil.Actor
	dept               string
}

// newWorld: workflow dua stage (m1 lalu m2), budget memadai.
func newWorld(t *testing.T, org string) *world {
	t.Helper()
	e := testutil.New(t, migrations)
	w := &world{e: e, owner: e.Register(t, org)}
	e.UpgradeToGrowth(t, w.owner) // notifikasi email & custom RBAC tersedia mulai paket Growth
	w.req = e.Invite(t, w.owner, "requester")
	w.m1, w.m2 = e.Invite(t, w.owner, "dept_manager"), e.Invite(t, w.owner, "dept_manager")
	w.proc = e.Invite(t, w.owner, "procurement")
	w.fin = e.Invite(t, w.owner, "finance")
	_, m, _ := e.Call(t, "POST", "/departments", w.owner.Token, map[string]string{"code": "OPS", "name": "Ops"})
	w.dept = m["id"].(string)
	e.Call(t, "PUT", "/departments/"+w.dept+"/members/"+w.req.Membership, w.owner.Token, nil)
	// Email undangan peserta tes dianggap sudah terkirim agar hitungan outbox tes ini hanya memuat notifikasi.
	if _, err := e.Pool.Exec(context.Background(), `UPDATE outbound_emails SET status='sent', sent_at=now() WHERE organization_id=$1`, w.owner.Org); err != nil {
		t.Fatal(err)
	}
	w.workflow(t, [][]testutil.Actor{{w.m1}, {w.m2}})
	if st, _, raw := e.Call(t, "POST", "/budgets", w.owner.Token, map[string]any{"fiscal_year": year, "department_id": w.dept, "amount": 100000}); st != 201 {
		t.Fatalf("budget: %d %s", st, raw)
	}
	return w
}

func (w *world) workflow(t *testing.T, stages [][]testutil.Actor) {
	t.Helper()
	var ss []any
	for i, st := range stages {
		var as []any
		for _, a := range st {
			as = append(as, map[string]any{"type": "membership", "membership_id": a.Membership})
		}
		ss = append(ss, map[string]any{"name": fmt.Sprint("Stage ", i+1), "approvers": as})
	}
	if st, _, raw := w.e.Call(t, "PUT", "/workflows/default", w.owner.Token, map[string]any{"stages": ss}); st != 200 {
		t.Fatalf("workflow: %d %s", st, raw)
	}
}

func (w *world) pr(t *testing.T, submit bool) (id, number string) {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests", w.req.Token, map[string]any{
		"department_id": w.dept, "title": "Pengadaan Laptop",
		"items": []map[string]any{{"description": "Laptop", "quantity": 2, "unit": "unit", "unit_price": "1000"}}})
	if st != 201 {
		t.Fatalf("pr: %d %s", st, raw)
	}
	id = m["id"].(string)
	if submit {
		st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil)
		if st != 200 {
			t.Fatalf("submit: %d %s", st, raw)
		}
		number = m["number"].(string)
	}
	return id, number
}

func (w *world) approve(t *testing.T, a testutil.Actor, id string) {
	t.Helper()
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/approve", a.Token, nil); st != 200 {
		t.Fatalf("approve: %d %s", st, raw)
	}
}

type notif struct {
	ID         string  `json:"id"`
	Type       string  `json:"type"`
	Title      string  `json:"title"`
	Body       string  `json:"body"`
	EntityType *string `json:"entity_type"`
	EntityID   *string `json:"entity_id"`
	ReadAt     *string `json:"read_at"`
}

func (w *world) notifs(t *testing.T, a testutil.Actor, query string) []notif {
	t.Helper()
	st, _, raw := w.e.Call(t, "GET", "/notifications"+query, a.Token, nil)
	if st != 200 {
		t.Fatalf("notifications: %d %s", st, raw)
	}
	var p struct{ Items []notif }
	_ = json.Unmarshal(raw, &p)
	return p.Items
}

func types(ns []notif) string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Type)
	}
	// terbaru dulu; balik agar urutan kronologis
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return strings.Join(out, ",")
}

func (w *world) emailOf(t *testing.T, a testutil.Actor) string {
	t.Helper()
	var em string
	if err := w.e.Pool.QueryRow(context.Background(), `SELECT u.email::text FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.id=$1`, a.Membership).Scan(&em); err != nil {
		t.Fatal(err)
	}
	return em
}

func TestApprovalFlowNotifications(t *testing.T) {
	w := newWorld(t, "Notif Flow Org")
	id, number := w.pr(t, true)

	// submit: hanya approver stage 1 yang diberi tahu
	ns := w.notifs(t, w.m1, "")
	if len(ns) != 1 || ns[0].Type != "approval.task_assigned" || !strings.Contains(ns[0].Title, number) ||
		!strings.Contains(ns[0].Body, "Pengadaan Laptop") || ns[0].EntityType == nil || *ns[0].EntityType != "purchase_request" ||
		*ns[0].EntityID != id || ns[0].ReadAt != nil {
		t.Fatalf("m1: %+v", ns)
	}
	for _, a := range []testutil.Actor{w.m2, w.req, w.proc, w.fin} {
		if got := w.notifs(t, a, ""); len(got) != 0 {
			t.Fatalf("penerima salah: %+v", got)
		}
	}

	// stage 1 selesai: stage 2 diberi tahu; m1 tidak mendapat notifikasi baru
	w.approve(t, w.m1, id)
	if types(w.notifs(t, w.m2, "")) != "approval.task_assigned" || len(w.notifs(t, w.m1, "")) != 1 {
		t.Fatalf("stage 2: m2=%s", types(w.notifs(t, w.m2, "")))
	}
	if len(w.notifs(t, w.req, "")) != 0 {
		t.Fatal("pemohon belum perlu diberi tahu di tengah proses")
	}

	// approval akhir: pemohon + pemegang po.manage (procurement dan owner), bukan finance
	w.approve(t, w.m2, id)
	if got := w.notifs(t, w.req, ""); types(got) != "pr.approved" || !strings.Contains(got[0].Title, number) {
		t.Fatalf("pemohon: %+v", got)
	}
	for _, a := range []testutil.Actor{w.proc, w.owner} {
		if got := w.notifs(t, a, ""); types(got) != "pr.ready_for_po" {
			t.Fatalf("po.manage: %+v", got)
		}
	}
	if got := w.notifs(t, w.fin, ""); len(got) != 0 {
		t.Fatalf("finance tanpa po.manage tidak boleh diberi tahu: %+v", got)
	}
	// deny override pada po.manage dihormati
	w2 := newWorld(t, "Notif Deny Org")
	w2.e.Call(t, "PUT", "/members/"+w2.proc.Membership+"/overrides/po.manage", w2.owner.Token, map[string]string{"effect": "deny"})
	id2, _ := w2.pr(t, true)
	w2.approve(t, w2.m1, id2)
	w2.approve(t, w2.m2, id2)
	if got := w2.notifs(t, w2.proc, ""); len(got) != 0 {
		t.Fatalf("deny po.manage harus dihormati: %+v", got)
	}
}

func TestRejectAndCancelNotifications(t *testing.T) {
	w := newWorld(t, "Notif Reject Org")
	w.workflow(t, [][]testutil.Actor{{w.m1, w.m2}})
	id, number := w.pr(t, true)
	if len(w.notifs(t, w.m1, "")) != 1 || len(w.notifs(t, w.m2, "")) != 1 {
		t.Fatal("kedua approver paralel diberi tahu saat submit")
	}
	st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/reject", w.m1.Token, map[string]string{"reason": "harga 50% terlalu mahal"})
	if st != 200 {
		t.Fatalf("reject: %d %s", st, raw)
	}
	got := w.notifs(t, w.req, "")
	if types(got) != "pr.rejected" || !strings.Contains(got[0].Title, number) || !strings.Contains(got[0].Body, "harga 50% terlalu mahal") ||
		!strings.Contains(got[0].Body, "dept_manager") {
		t.Fatalf("pemohon: %+v", got)
	}
	if got := w.notifs(t, w.m2, ""); types(got) != "approval.task_assigned,approval.task_cancelled" {
		t.Fatalf("approver paralel lain: %s", types(got))
	}
	if types(w.notifs(t, w.m1, "")) != "approval.task_assigned" {
		t.Fatal("penolak sendiri tidak perlu notifikasi pembatalan")
	}

	// cancel saat in_approval: approver yang tugasnya ditutup diberi tahu
	w.e.Call(t, "POST", "/purchase-requests/"+id+"/revise", w.req.Token, nil)
	w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil)
	if types(w.notifs(t, w.m1, "")) != "approval.task_assigned,approval.task_assigned" {
		t.Fatalf("pengajuan ulang harus memberi tahu lagi: %s", types(w.notifs(t, w.m1, "")))
	}
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/cancel", w.req.Token, nil); st != 200 {
		t.Fatalf("cancel: %d %s", st, raw)
	}
	for _, a := range []testutil.Actor{w.m1, w.m2} {
		ns := w.notifs(t, a, "")
		if ns[0].Type != "approval.task_cancelled" || !strings.Contains(ns[0].Body, "dibatalkan") {
			t.Fatalf("cancel: %+v", ns[0])
		}
	}
	if types(w.notifs(t, w.req, "")) != "pr.rejected" {
		t.Fatal("pemohon yang membatalkan sendiri tidak diberi tahu")
	}
}

func TestPONotifications(t *testing.T) {
	w := newWorld(t, "Notif PO Org")
	id, _ := w.pr(t, true)
	w.approve(t, w.m1, id)
	w.approve(t, w.m2, id)
	_, d, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.owner.Token, nil)
	item := d["revision"].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
	_, v, _ := w.e.Call(t, "POST", "/vendors", w.proc.Token, map[string]string{"code": "V1", "name": "PT Maju"})
	mk := func(qty int) string {
		_, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/purchase-orders", w.proc.Token, map[string]any{
			"vendor_id": v["id"], "items": []any{map[string]any{"pr_item_id": item, "quantity": qty, "unit_price": 900}}})
		if m["id"] == nil {
			t.Fatalf("po: %s", raw)
		}
		return m["id"].(string)
	}

	draft := mk(1)
	w.e.Call(t, "POST", "/purchase-orders/"+draft+"/cancel", w.proc.Token, map[string]string{"reason": "salah"})
	if types(w.notifs(t, w.req, "")) != "pr.approved" {
		t.Fatalf("pembatalan PO draft tidak boleh memberi notifikasi: %s", types(w.notifs(t, w.req, "")))
	}

	po := mk(2)
	w.e.Call(t, "POST", "/purchase-orders/"+po+"/issue", w.proc.Token, nil)
	ns := w.notifs(t, w.req, "")
	if ns[0].Type != "po.issued" || !strings.Contains(ns[0].Title, fmt.Sprintf("PO-%d-00001", year)) || !strings.Contains(ns[0].Body, "PT Maju") ||
		!strings.Contains(ns[0].Body, "1800.00") || *ns[0].EntityType != "purchase_order" || *ns[0].EntityID != po {
		t.Fatalf("po.issued: %+v", ns[0])
	}
	w.e.Call(t, "POST", "/purchase-orders/"+po+"/cancel", w.proc.Token, map[string]string{"reason": "diskon 100% batal"})
	ns = w.notifs(t, w.req, "")
	if ns[0].Type != "po.cancelled" || !strings.Contains(ns[0].Body, "diskon 100% batal") || strings.Contains(ns[0].Body, "%!") {
		t.Fatalf("po.cancelled: %+v", ns[0])
	}
}

func TestReadStateAccessAndGuards(t *testing.T) {
	w := newWorld(t, "Notif Read Org")
	other := newWorld(t, "Notif Read Org B")
	id, _ := w.pr(t, true)
	w.approve(t, w.m1, id)
	w.approve(t, w.m2, id) // owner dan proc mendapat ready_for_po; m1/m2 masing-masing 1 task_assigned

	if st, _, _ := w.e.Call(t, "GET", "/notifications", "", nil); st != 401 {
		t.Fatalf("tanpa token want 401, got %d", st)
	}
	m1n := w.notifs(t, w.m1, "")[0]
	// notifikasi orang lain / organisasi lain = tidak ditemukan
	if st, _, _ := w.e.Call(t, "POST", "/notifications/"+m1n.ID+"/read", w.m2.Token, nil); st != 404 {
		t.Fatalf("milik orang lain want 404, got %d", st)
	}
	if st, _, _ := other.e.Call(t, "POST", "/notifications/"+m1n.ID+"/read", other.m1.Token, nil); st != 404 {
		t.Fatalf("lintas organisasi want 404, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/notifications/bukan-uuid/read", w.m1.Token, nil); st != 404 {
		t.Fatalf("bukan uuid want 404, got %d", st)
	}
	if got := other.notifs(t, other.m1, ""); len(got) != 0 {
		t.Fatalf("organisasi lain tidak boleh melihat: %+v", got)
	}

	count := func(a testutil.Actor) int {
		_, m, _ := w.e.Call(t, "GET", "/notifications/unread-count", a.Token, nil)
		return int(m["unread"].(float64))
	}
	if count(w.m1) != 1 {
		t.Fatalf("unread: %d", count(w.m1))
	}
	st, m, raw := w.e.Call(t, "POST", "/notifications/"+m1n.ID+"/read", w.m1.Token, nil)
	readAt := m["read_at"]
	if st != 200 || readAt == nil || count(w.m1) != 0 {
		t.Fatalf("read: %d %s", st, raw)
	}
	_, m, _ = w.e.Call(t, "POST", "/notifications/"+m1n.ID+"/read", w.m1.Token, nil)
	if m["read_at"] != readAt {
		t.Fatalf("read idempoten: %v vs %v", m["read_at"], readAt)
	}
	if got := w.notifs(t, w.m1, "?unread=true"); len(got) != 0 {
		t.Fatalf("unread filter: %+v", got)
	}
	if got := w.notifs(t, w.m1, "?unread=false"); len(got) != 1 {
		t.Fatalf("semua: %+v", got)
	}

	// read-all hanya milik sendiri
	w.e.Call(t, "POST", "/notifications/read-all", w.owner.Token, nil)
	if count(w.owner) != 0 || count(w.m2) != 1 {
		t.Fatalf("read-all: owner=%d m2=%d", count(w.owner), count(w.m2))
	}
	for _, q := range []string{"?unread=maybe", "?limit=0", "?cursor=%25%25"} {
		if st, _, _ := w.e.Call(t, "GET", "/notifications"+q, w.m1.Token, nil); st != 422 {
			t.Fatalf("%s want 422, got %d", q, st)
		}
	}

	// pagination
	for i := 0; i < 2; i++ { // dua PR lagi -> m1 punya 3 notifikasi
		nid, _ := w.pr(t, true)
		_ = nid
	}
	var got []string
	cursor := ""
	for i := 0; i < 5; i++ {
		path := "/notifications?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		_, _, raw := w.e.Call(t, "GET", path, w.m1.Token, nil)
		var p struct {
			Items      []notif `json:"items"`
			NextCursor string  `json:"next_cursor"`
		}
		_ = json.Unmarshal(raw, &p)
		for _, it := range p.Items {
			got = append(got, it.ID)
		}
		if cursor = p.NextCursor; cursor == "" {
			break
		}
	}
	if len(got) != 3 {
		t.Fatalf("pagination: %v", got)
	}

	// pagar database: isi tidak berubah, tidak dihapus, read_at tidak di-reset
	ctx := context.Background()
	for name, q := range map[string]string{
		"ubah judul":    `UPDATE notifications SET title='x' WHERE id=$1`,
		"ubah penerima": `UPDATE notifications SET recipient_membership_id=(SELECT id FROM memberships WHERE id<>recipient_membership_id LIMIT 1) WHERE id=$1`,
		"hapus":         `DELETE FROM notifications WHERE id=$1`,
		"reset read_at": `UPDATE notifications SET read_at=NULL WHERE id=$1`,
		"ubah read_at":  `UPDATE notifications SET read_at=now() + interval '1 day' WHERE id=$1`,
	} {
		if _, err := w.e.Pool.Exec(ctx, q, m1n.ID); err == nil {
			t.Fatalf("%s harus ditolak trigger", name)
		}
	}
}

// ---------- outbox dan worker (AC-14, NFR-07) ----------

type fakeSender struct {
	mu       sync.Mutex
	calls    map[string]int    // to|subject -> jumlah panggilan
	failAll  map[string]string // email -> pesan error ("panic" = panic)
	failOnce map[string]bool   // email -> gagal sekali lalu sukses
	sent     int
}

func newFake() *fakeSender {
	return &fakeSender{calls: map[string]int{}, failAll: map[string]string{}, failOnce: map[string]bool{}}
}

func (f *fakeSender) Send(_ context.Context, to, subject, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[to+"|"+subject]++
	if msg, ok := f.failAll[to]; ok {
		if msg == "panic" {
			panic("sender meledak")
		}
		return errors.New(msg)
	}
	if f.failOnce[to] {
		delete(f.failOnce, to)
		return errors.New("timeout sementara")
	}
	f.sent++
	return nil
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func (w *world) worker(f *fakeSender, max int, backoff time.Duration, batch int) *notification.Worker {
	return notification.NewWorker(w.e.Pool, f, notification.WorkerConfig{
		Batch: batch, MaxAttempts: max, OnlyOrg: w.owner.Org, LockFor: time.Minute,
		Backoff: func(int) time.Duration { return backoff },
	}, quiet())
}

type delivery struct {
	ID, Status, LastError, RecipientName, Title string
	Attempts                                    int
}

func (w *world) deliveries(t *testing.T, status string) []delivery {
	t.Helper()
	st, _, raw := w.e.Call(t, "GET", "/notifications/deliveries?status="+status, w.owner.Token, nil)
	if st != 200 {
		t.Fatalf("deliveries: %d %s", st, raw)
	}
	var p struct {
		Items []struct {
			ID            string  `json:"id"`
			Status        string  `json:"status"`
			Attempts      int     `json:"attempts"`
			LastError     *string `json:"last_error"`
			RecipientName string  `json:"recipient_name"`
			Title         string  `json:"notification_title"`
		}
	}
	_ = json.Unmarshal(raw, &p)
	var out []delivery
	for _, i := range p.Items {
		d := delivery{ID: i.ID, Status: i.Status, Attempts: i.Attempts, RecipientName: i.RecipientName, Title: i.Title}
		if i.LastError != nil {
			d.LastError = *i.LastError
		}
		out = append(out, d)
	}
	return out
}

// runFlow menghasilkan 5 notifikasi (m1, m2, pemohon, proc, owner) dan karenanya 5 baris outbox pending.
func (w *world) runFlow(t *testing.T) {
	t.Helper()
	id, _ := w.pr(t, true)
	w.approve(t, w.m1, id)
	w.approve(t, w.m2, id)
}

func TestWorkerDeliversAndRecordsSuccess(t *testing.T) {
	w := newWorld(t, "Notif Worker OK Org")
	w.runFlow(t)
	if got := w.deliveries(t, "pending"); len(got) != 5 {
		t.Fatalf("outbox pending = %d, want 5", len(got))
	}
	f := newFake()
	n, err := w.worker(f, 3, 0, 20).RunOnce(context.Background())
	if err != nil || n != 5 {
		t.Fatalf("RunOnce: n=%d err=%v", n, err)
	}
	if f.sent != 5 || len(f.calls) != 5 {
		t.Fatalf("pengiriman: sent=%d calls=%v", f.sent, f.calls)
	}
	for k, c := range f.calls {
		if c != 1 {
			t.Fatalf("%s dikirim %d kali", k, c)
		}
	}
	if !strings.Contains(strings.Join(keys(f.calls), ";"), w.emailOf(t, w.req)+"|PR disetujui:") {
		t.Fatalf("alamat/subjek email salah: %v", keys(f.calls))
	}
	if got := w.deliveries(t, "sent"); len(got) != 5 || got[0].Attempts != 1 || got[0].LastError != "" {
		t.Fatalf("status sent: %+v", got)
	}
	// tidak ada pekerjaan tersisa
	if n, _ := w.worker(f, 3, 0, 20).RunOnce(context.Background()); n != 0 {
		t.Fatalf("seharusnya kosong, n=%d", n)
	}
}

func keys(m map[string]int) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestWorkerRetriesThenDeadAndManualRetry(t *testing.T) {
	w := newWorld(t, "Notif Worker Fail Org")
	w.runFlow(t)
	f := newFake()
	bad := w.emailOf(t, w.req)
	f.failAll[bad] = "smtp: 550 mailbox penuh"
	once := w.emailOf(t, w.m1)
	f.failOnce[once] = true
	wk := w.worker(f, 3, 0, 20)
	ctx := context.Background()

	// putaran 1: 3 sukses, m1 gagal sementara, pemohon gagal -> keduanya failed
	if n, _ := wk.RunOnce(ctx); n != 5 {
		t.Fatalf("n=%d", n)
	}
	failed := w.deliveries(t, "failed")
	if len(failed) != 2 || failed[0].Attempts != 1 || !strings.Contains(failed[0].LastError+failed[1].LastError, "mailbox penuh") {
		t.Fatalf("failed: %+v", failed)
	}
	// putaran 2: m1 sukses (last_error dibersihkan), pemohon gagal lagi
	wk.RunOnce(ctx)
	if got := w.deliveries(t, "sent"); len(got) != 4 {
		t.Fatalf("sent: %d", len(got))
	}
	for _, d := range w.deliveries(t, "sent") {
		if d.Attempts == 2 && d.LastError != "" {
			t.Fatalf("last_error harus bersih setelah sukses: %+v", d)
		}
	}
	// putaran 3: pemohon mencapai batas -> dead dengan jejak error
	wk.RunOnce(ctx)
	dead := w.deliveries(t, "dead")
	if len(dead) != 1 || dead[0].Attempts != 3 || !strings.Contains(dead[0].LastError, "550") || dead[0].RecipientName != "requester" ||
		!strings.Contains(dead[0].Title, "PR disetujui") {
		t.Fatalf("dead: %+v", dead)
	}
	if f.calls[bad+"|"+dead[0].Title] != 3 {
		t.Fatalf("percobaan = %d, want 3", f.calls[bad+"|"+dead[0].Title])
	}
	if n, _ := wk.RunOnce(ctx); n != 0 {
		t.Fatalf("dead tidak boleh diproses lagi, n=%d", n)
	}

	// hak akses pemantauan dan retry
	for _, a := range []testutil.Actor{w.req, w.m1, w.proc} {
		if st, _, _ := w.e.Call(t, "GET", "/notifications/deliveries", a.Token, nil); st != 403 {
			t.Fatalf("deliveries tanpa audit.read want 403, got %d", st)
		}
	}
	if st, _, _ := w.e.Call(t, "POST", "/notifications/deliveries/"+dead[0].ID+"/retry", w.m1.Token, nil); st != 403 {
		t.Fatalf("retry tanpa org.manage want 403, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/notifications/deliveries/bukan-uuid/retry", w.owner.Token, nil); st != 404 {
		t.Fatalf("retry bukan uuid want 404, got %d", st)
	}
	sent := w.deliveries(t, "sent")[0]
	if st, _, _ := w.e.Call(t, "POST", "/notifications/deliveries/"+sent.ID+"/retry", w.owner.Token, nil); st != 409 {
		t.Fatalf("retry yang sudah sent want 409, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "GET", "/notifications/deliveries?status=zzz", w.owner.Token, nil); st != 422 {
		t.Fatalf("status salah want 422, got %d", st)
	}

	// perbaiki penyebab, antrekan ulang, kirim sukses
	delete(f.failAll, bad)
	if st, _, raw := w.e.Call(t, "POST", "/notifications/deliveries/"+dead[0].ID+"/retry", w.owner.Token, nil); st != 204 {
		t.Fatalf("retry: %d %s", st, raw)
	}
	if got := w.deliveries(t, "pending"); len(got) != 1 || got[0].Attempts != 0 {
		t.Fatalf("setelah retry: %+v", got)
	}
	if n, _ := wk.RunOnce(ctx); n != 1 {
		t.Fatalf("n=%d", n)
	}
	if got := w.deliveries(t, "sent"); len(got) != 5 {
		t.Fatalf("akhir: %d sent", len(got))
	}
	_, _, raw := w.e.Call(t, "GET", "/audit-logs?action=notification.delivery_retry", w.owner.Token, nil)
	if !strings.Contains(string(raw), dead[0].ID) {
		t.Fatalf("retry harus tercatat di audit: %s", raw)
	}
}

func TestWorkerBackoffPanicAndCrashRecovery(t *testing.T) {
	w := newWorld(t, "Notif Worker Edge Org")
	w.runFlow(t)
	f := newFake()
	f.failAll[w.emailOf(t, w.req)] = "panic"
	wk := w.worker(f, 5, time.Hour, 20) // backoff 1 jam: percobaan ulang belum jatuh tempo
	ctx := context.Background()

	wk.RunOnce(ctx)
	failed := w.deliveries(t, "failed")
	if len(failed) != 1 || !strings.Contains(failed[0].LastError, "panic") {
		t.Fatalf("panic harus menjadi kegagalan tercatat: %+v", failed)
	}
	if n, _ := wk.RunOnce(ctx); n != 0 {
		t.Fatalf("belum jatuh tempo (backoff), n=%d", n)
	}
	// jatuh tempo -> diproses lagi
	if _, err := w.e.Pool.Exec(ctx, `UPDATE notification_deliveries SET next_attempt_at=now()-interval '1 second' WHERE id=$1`, failed[0].ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := wk.RunOnce(ctx); n != 1 {
		t.Fatalf("setelah jatuh tempo n=%d", n)
	}

	// crash recovery: 'sending' dengan kunci kedaluwarsa diklaim ulang; yang masih terkunci tidak
	delete(f.failAll, w.emailOf(t, w.req))
	if _, err := w.e.Pool.Exec(ctx, `UPDATE notification_deliveries SET status='sending', locked_until=now()+interval '1 hour' WHERE id=$1`, failed[0].ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := wk.RunOnce(ctx); n != 0 {
		t.Fatalf("kunci aktif tidak boleh dicuri, n=%d", n)
	}
	if _, err := w.e.Pool.Exec(ctx, `UPDATE notification_deliveries SET locked_until=now()-interval '1 minute' WHERE id=$1`, failed[0].ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := wk.RunOnce(ctx); n != 1 {
		t.Fatalf("kunci kedaluwarsa harus diklaim ulang, n=%d", n)
	}
	if got := w.deliveries(t, "sent"); len(got) != 5 {
		t.Fatalf("sent=%d", len(got))
	}
}

func TestWorkersNeverDoubleSend(t *testing.T) {
	w := newWorld(t, "Notif Worker Race Org")
	for i := 0; i < 3; i++ {
		w.runFlow(t) // 15 baris outbox
	}
	f := newFake()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ { // empat worker bersaing, batch kecil
		wg.Add(1)
		go func() {
			defer wg.Done()
			wk := w.worker(f, 3, 0, 3)
			for {
				n, err := wk.RunOnce(context.Background())
				if err != nil || n == 0 {
					return
				}
			}
		}()
	}
	wg.Wait()
	if f.sent != 15 {
		t.Fatalf("sent=%d, want 15", f.sent)
	}
	for k, c := range f.calls {
		if c != 1 {
			t.Fatalf("%s dikirim %d kali (harus sekali)", k, c)
		}
	}
	if got := w.deliveries(t, "sent"); len(got) != 15 {
		t.Fatalf("status sent = %d", len(got))
	}
}

func TestNoOutboxWhenEmailDisabled(t *testing.T) {
	w := newWorld(t, "Notif NoEmail Org")
	svc := notification.NewService(w.e.Pool, false)
	ctx := context.Background()
	tx, err := w.e.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Notify(ctx, tx, w.owner.Org, []string{w.req.Membership, w.req.Membership, "bukan-uuid"}, notification.Message{
		Type: "test.event", Title: "Halo", Body: "isi"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := w.notifs(t, w.req, ""); len(got) != 1 || got[0].Type != "test.event" {
		t.Fatalf("in-app tetap dibuat sekali (penerima ganda dibuang): %+v", got)
	}
	if got := w.deliveries(t, ""); len(got) != 0 {
		t.Fatalf("tanpa SMTP tidak boleh ada outbox: %+v", got)
	}
	// penerima lintas organisasi atau tidak aktif dilewati; rollback tidak meninggalkan notifikasi
	other := newWorld(t, "Notif NoEmail Org B")
	tx, _ = w.e.Pool.Begin(ctx)
	_ = svc.Notify(ctx, tx, w.owner.Org, []string{other.req.Membership}, notification.Message{Type: "x", Title: "lintas"})
	_ = tx.Rollback(ctx)
	tx, _ = w.e.Pool.Begin(ctx)
	_ = svc.Notify(ctx, tx, w.owner.Org, []string{other.req.Membership}, notification.Message{Type: "x", Title: "lintas"})
	_ = tx.Commit(ctx)
	if got := other.notifs(t, other.req, ""); len(got) != 0 {
		t.Fatalf("penerima organisasi lain harus dilewati: %+v", got)
	}
}

// Package budget: budget tahunan per departemen atau organization-wide (FR-BUD-*).
//
// Aturan (TBD-02): budget departemen adalah sumber utama tanpa fallback; budget organisasi
// untuk tahun yang sama, bila ada, menjadi batas atas tambahan. Reserve mengunci baris budget
// terkait (organisasi lebih dulu, lalu departemen, urutan tetap agar tidak deadlock), memeriksa
// ketersediaan, memperbarui saldo, dan menulis ledger dalam transaksi pemanggil.
package budget

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrNotFound         = errors.New("data tidak ditemukan")
	ErrInvalidInput     = errors.New("input tidak valid")
	ErrConflict         = errors.New("budget untuk tahun dan departemen ini sudah ada")
	ErrNoBudget         = errors.New("budget departemen untuk tahun tersebut belum ada")
	ErrInsufficient     = errors.New("budget tidak mencukupi")
	ErrAlreadyReserved  = errors.New("referensi ini sudah memiliki reservation")
	ErrBelowCommitments = errors.New("nominal di bawah total reserved dan terpakai")
)

type Budget struct {
	ID             string    `json:"id"`
	FiscalYear     int       `json:"fiscal_year"`
	DepartmentID   *string   `json:"department_id"` // null = budget organization-wide
	DepartmentName *string   `json:"department_name"`
	Amount         string    `json:"amount"`
	Reserved       string    `json:"reserved_amount"`
	Used           string    `json:"used_amount"`
	Available      string    `json:"available_amount"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Transaction struct {
	ID            string    `json:"id"`
	Type          string    `json:"type"`
	Amount        string    `json:"amount"`
	ReferenceType string    `json:"reference_type"`
	ReferenceID   string    `json:"reference_id"`
	CreatedBy     *string   `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
}

type Filter struct {
	FiscalYear   *int
	DepartmentID string
	Limit        int
	Cursor       string
}

type Page struct {
	Items      []Budget `json:"items"`
	NextCursor string   `json:"next_cursor,omitempty"`
}

type TxPage struct {
	Items      []Transaction `json:"items"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

// Amount diterima sebagai angka atau string desimal JSON, maksimal 2 digit pecahan.
type CreateInput struct {
	FiscalYear   int         `json:"fiscal_year"`
	DepartmentID *string     `json:"department_id"`
	Amount       json.Number `json:"amount"`
}

type UpdateInput struct {
	Amount json.Number `json:"amount"`
}

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

const cols = `b.id, b.fiscal_year, b.department_id, d.name, b.amount::text, b.reserved_amount::text,
	b.used_amount::text, (b.amount-b.reserved_amount-b.used_amount)::text, b.created_at, b.updated_at`
const from = ` FROM budgets b LEFT JOIN departments d ON d.organization_id=b.organization_id AND d.id=b.department_id`

func scan(row pgx.Row) (*Budget, error) {
	var b Budget
	if err := row.Scan(&b.ID, &b.FiscalYear, &b.DepartmentID, &b.DepartmentName, &b.Amount, &b.Reserved, &b.Used,
		&b.Available, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, err
	}
	return &b, nil
}

var moneyRe = regexp.MustCompile(`^\d{1,16}(\.\d{1,2})?$`)

// parseMoney memvalidasi nominal desimal non-negatif; mengembalikan string dan apakah nilainya nol.
func parseMoney(n json.Number) (string, bool, error) {
	s := n.String()
	if !moneyRe.MatchString(s) {
		return "", false, ErrInvalidInput
	}
	return s, strings.Trim(s, "0.") == "", nil
}

func validYear(y int) bool { return y >= 2000 && y <= 2100 }

func (s *Service) List(ctx context.Context, orgID string, f Filter) (*Page, error) {
	if f.DepartmentID != "" && !dbx.IsUUID(f.DepartmentID) {
		return nil, ErrInvalidInput
	}
	limit := dbx.ClampLimit(f.Limit)
	var dept any
	if f.DepartmentID != "" {
		dept = f.DepartmentID
	}
	q := `SELECT ` + cols + from + ` WHERE b.organization_id=$1
		AND ($2::int IS NULL OR b.fiscal_year=$2) AND ($3::uuid IS NULL OR b.department_id=$3)`
	args := []any{orgID, f.FiscalYear, dept}
	if f.Cursor != "" {
		parts, ok := dbx.DecodeCursor(f.Cursor, 2)
		year, err := strconv.Atoi(firstOr(parts, ""))
		if !ok || err != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		q += ` AND (b.fiscal_year, b.id) < ($4::int, $5::uuid)`
		args = append(args, year, parts[1])
	}
	q += ` ORDER BY b.fiscal_year DESC, b.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []Budget{}}
	for rows.Next() {
		b, err := scan(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = dbx.EncodeCursor(strconv.Itoa(last.FiscalYear), last.ID)
	}
	return page, nil
}

func firstOr(p []string, def string) string {
	if len(p) > 0 {
		return p[0]
	}
	return def
}

func (s *Service) Get(ctx context.Context, orgID, id string) (*Budget, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	b, err := scan(s.db.QueryRow(ctx, `SELECT `+cols+from+` WHERE b.id=$1 AND b.organization_id=$2`, id, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

func (s *Service) Create(ctx context.Context, p auth.Principal, in CreateInput) (*Budget, error) {
	if !validYear(in.FiscalYear) {
		return nil, ErrInvalidInput
	}
	amount, _, err := parseMoney(in.Amount)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if in.DepartmentID != nil {
		if !dbx.IsUUID(*in.DepartmentID) {
			return nil, ErrInvalidInput
		}
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM departments WHERE id=$1 AND organization_id=$2`, *in.DepartmentID, p.OrgID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "active") {
			return nil, ErrInvalidInput
		}
		if err != nil {
			return nil, err
		}
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO budgets (organization_id, fiscal_year, department_id, amount)
		VALUES ($1,$2,$3,$4) RETURNING id`, p.OrgID, in.FiscalYear, in.DepartmentID, amount).Scan(&id)
	if dbx.IsUniqueViolation(err) {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "budget.create", EntityType: "budget", EntityID: id,
		Metadata: map[string]any{"fiscal_year": in.FiscalYear, "department_id": in.DepartmentID, "amount": amount}}); err != nil {
		return nil, err
	}
	b, err := scan(tx.QueryRow(ctx, `SELECT `+cols+from+` WHERE b.id=$1`, id))
	if err != nil {
		return nil, err
	}
	return b, tx.Commit(ctx)
}

// Update mengubah nominal; tidak boleh lebih kecil dari reserved + terpakai.
func (s *Service) Update(ctx context.Context, p auth.Principal, id string, in UpdateInput) (*Budget, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	amount, _, err := parseMoney(in.Amount)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var old string
	err = tx.QueryRow(ctx, `SELECT amount::text FROM budgets WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, p.OrgID).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `UPDATE budgets SET amount=$3, updated_at=now()
		WHERE id=$1 AND organization_id=$2 AND reserved_amount+used_amount <= $3::numeric`, id, p.OrgID, amount)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrBelowCommitments
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "budget.update", EntityType: "budget", EntityID: id,
		Metadata: map[string]any{"amount": map[string]any{"from": old, "to": amount}}}); err != nil {
		return nil, err
	}
	b, err := scan(tx.QueryRow(ctx, `SELECT `+cols+from+` WHERE b.id=$1`, id))
	if err != nil {
		return nil, err
	}
	return b, tx.Commit(ctx)
}

func (s *Service) Transactions(ctx context.Context, orgID, id string, limit int, cursor string) (*TxPage, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	var x string
	if err := s.db.QueryRow(ctx, `SELECT id FROM budgets WHERE id=$1 AND organization_id=$2`, id, orgID).Scan(&x); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	limit = dbx.ClampLimit(limit)
	q := `SELECT t.id, t.type, t.amount::text, t.reference_type, t.reference_id, t.created_by, t.created_at
		FROM budget_transactions t WHERE t.budget_id=$1 AND t.organization_id=$2`
	args := []any{id, orgID}
	if cursor != "" {
		parts, ok := dbx.DecodeCursor(cursor, 2)
		ts, err := time.Parse(time.RFC3339Nano, firstOr(parts, ""))
		if !ok || err != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		q += ` AND (t.created_at, t.id) < ($3, $4::uuid)`
		args = append(args, ts, parts[1])
	}
	q += ` ORDER BY t.created_at DESC, t.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &TxPage{Items: []Transaction{}}
	for rows.Next() {
		var t Transaction
		if err := rows.Scan(&t.ID, &t.Type, &t.Amount, &t.ReferenceType, &t.ReferenceID, &t.CreatedBy, &t.CreatedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = dbx.EncodeCursor(last.CreatedAt.UTC().Format(time.RFC3339Nano), last.ID)
	}
	return page, nil
}

// ---------- reservation (dipakai modul PR/PO, bukan endpoint HTTP) ----------

type ReserveInput struct {
	Principal    auth.Principal
	DepartmentID string
	FiscalYear   int
	Amount       json.Number
	RefType      string // mis. "pr_revision"
	RefID        string // UUID entitas yang disetujui
}

type lockedBudget struct {
	id           string
	departmentID *string
}

// Reserve mereservasi Amount pada budget departemen dan, bila ada, budget organisasi tahun yang sama.
// Dipanggil dalam transaksi pemanggil supaya persetujuan akhir PR dan reservation commit bersama.
func (s *Service) Reserve(ctx context.Context, tx pgx.Tx, in ReserveInput) error {
	p := in.Principal
	amount, zero, err := parseMoney(in.Amount)
	if err != nil || zero || !validYear(in.FiscalYear) || in.RefType == "" ||
		!dbx.IsUUID(in.RefID) || !dbx.IsUUID(in.DepartmentID) {
		return ErrInvalidInput
	}
	// Urutan kunci tetap: organization-wide (department_id NULL) lebih dulu, lalu departemen.
	rows, err := tx.Query(ctx, `SELECT id, department_id FROM budgets
		WHERE organization_id=$1 AND fiscal_year=$2 AND (department_id IS NULL OR department_id=$3)
		ORDER BY department_id NULLS FIRST FOR UPDATE`, p.OrgID, in.FiscalYear, in.DepartmentID)
	if err != nil {
		return err
	}
	var locked []lockedBudget
	hasDept := false
	for rows.Next() {
		var lb lockedBudget
		if err := rows.Scan(&lb.id, &lb.departmentID); err != nil {
			rows.Close()
			return err
		}
		hasDept = hasDept || lb.departmentID != nil
		locked = append(locked, lb)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasDept {
		return ErrNoBudget
	}
	var deptBudgetID string
	for _, lb := range locked {
		tag, err := tx.Exec(ctx, `UPDATE budgets SET reserved_amount=reserved_amount+$2::numeric, updated_at=now()
			WHERE id=$1 AND reserved_amount+used_amount+$2::numeric <= amount`, lb.id, amount)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrInsufficient
		}
		if err := insertTx(ctx, tx, p, lb.id, "reserve", amount, in.RefType, in.RefID); err != nil {
			if dbx.IsUniqueViolation(err) {
				return ErrAlreadyReserved
			}
			return err
		}
		if lb.departmentID != nil {
			deptBudgetID = lb.id
		}
	}
	return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "budget.reserve", EntityType: "budget", EntityID: deptBudgetID,
		Metadata: map[string]any{"amount": amount, "reference_type": in.RefType, "reference_id": in.RefID, "fiscal_year": in.FiscalYear}})
}

// ReleaseAll melepas seluruh sisa reservation untuk sebuah referensi pada semua budget yang terkena.
// Idempoten: reservation yang sudah dilepas tidak diubah. ErrNotFound jika referensi tidak pernah direservasi.
func (s *Service) ReleaseAll(ctx context.Context, tx pgx.Tx, p auth.Principal, refType, refID string) error {
	if refType == "" || !dbx.IsUUID(refID) {
		return ErrInvalidInput
	}
	rows, err := tx.Query(ctx, `SELECT b.id FROM budgets b WHERE b.organization_id=$1 AND b.id IN
		(SELECT budget_id FROM budget_transactions WHERE organization_id=$1 AND reference_type=$2 AND reference_id=$3)
		ORDER BY b.department_id NULLS FIRST, b.id FOR UPDATE OF b`, p.OrgID, refType, refID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return ErrNotFound
	}
	released := map[string]string{}
	for _, id := range ids {
		var outstanding string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(CASE type WHEN 'reserve' THEN amount WHEN 'restore' THEN amount ELSE -amount END),0)::text
			FROM budget_transactions WHERE budget_id=$1 AND reference_type=$2 AND reference_id=$3`,
			id, refType, refID).Scan(&outstanding); err != nil {
			return err
		}
		if strings.Trim(outstanding, "0.") == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE budgets SET reserved_amount=reserved_amount-$2::numeric, updated_at=now() WHERE id=$1`,
			id, outstanding); err != nil {
			return err
		}
		if err := insertTx(ctx, tx, p, id, "release", outstanding, refType, refID); err != nil {
			return err
		}
		released[id] = outstanding
	}
	if len(released) == 0 {
		return nil
	}
	return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "budget.release", EntityType: "budget", EntityID: ids[len(ids)-1],
		Metadata: map[string]any{"reference_type": refType, "reference_id": refID, "released": released}})
}

func insertTx(ctx context.Context, tx pgx.Tx, p auth.Principal, budgetID, typ, amount, refType, refID string) error {
	return insertTxDoc(ctx, tx, p, budgetID, typ, amount, refType, refID, "", "")
}

// insertTxDoc menambahkan baris ledger; docType/docID menunjuk dokumen yang menggerakkan saldo (mis. PO).
func insertTxDoc(ctx context.Context, tx pgx.Tx, p auth.Principal, budgetID, typ, amount, refType, refID, docType, docID string) error {
	var by, dt, di any
	if p.MembershipID != "" {
		by = p.MembershipID
	}
	if docID != "" {
		dt, di = docType, docID
	}
	_, err := tx.Exec(ctx, `INSERT INTO budget_transactions
		(organization_id, budget_id, type, amount, reference_type, reference_id, created_by, document_type, document_id)
		VALUES ($1,$2,$3,$4::numeric,$5,$6,$7,$8,$9)`, p.OrgID, budgetID, typ, amount, refType, refID, by, dt, di)
	return err
}

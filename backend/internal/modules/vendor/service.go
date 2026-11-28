// Package vendor: data vendor per organisasi (FR-VEN-01/02). Vendor tidak pernah dihapus;
// status "inactive" dan "blocked" mencegah pemakaian baru (ditegakkan di modul Quotation/PO)
// tanpa merusak histori.
package vendor

import (
	"context"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrConflict     = errors.New("kode atau NPWP vendor sudah dipakai")
)

type Vendor struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	TaxID       *string   `json:"tax_id"`
	ContactName *string   `json:"contact_name"`
	Email       *string   `json:"email"`
	Phone       *string   `json:"phone"`
	Address     *string   `json:"address"`
	Notes       *string   `json:"notes"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Filter struct {
	Status, Q string
	Limit     int
	Cursor    string
}

type Page struct {
	Items      []Vendor `json:"items"`
	NextCursor string   `json:"next_cursor,omitempty"`
}

type CreateInput struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	TaxID       *string `json:"tax_id"`
	ContactName *string `json:"contact_name"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
	Address     *string `json:"address"`
	Notes       *string `json:"notes"`
}

// UpdateInput: field yang tidak dikirim tidak diubah; string kosong pada field opsional mengosongkannya.
type UpdateInput struct {
	Name        *string `json:"name"`
	TaxID       *string `json:"tax_id"`
	ContactName *string `json:"contact_name"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
	Address     *string `json:"address"`
	Notes       *string `json:"notes"`
	Status      *string `json:"status"`
}

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

const cols = `v.id, v.code, v.name, v.tax_id, v.contact_name, v.email::text, v.phone, v.address, v.notes, v.status, v.created_at, v.updated_at`

func scan(row pgx.Row) (*Vendor, error) {
	var v Vendor
	if err := row.Scan(&v.ID, &v.Code, &v.Name, &v.TaxID, &v.ContactName, &v.Email, &v.Phone, &v.Address, &v.Notes,
		&v.Status, &v.CreatedAt, &v.UpdatedAt); err != nil {
		return nil, err
	}
	return &v, nil
}

func validStatus(s string) bool { return s == "active" || s == "inactive" || s == "blocked" }

func required(s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > max {
		return "", ErrInvalidInput
	}
	return s, nil
}

// optional: nil = tidak diubah; kosong = NULL. Mengembalikan (nilai, diubah?, error).
func optional(in *string, max int) (*string, bool, error) {
	if in == nil {
		return nil, false, nil
	}
	s := strings.TrimSpace(*in)
	if s == "" {
		return nil, true, nil
	}
	if utf8.RuneCountInString(s) > max {
		return nil, false, ErrInvalidInput
	}
	return &s, true, nil
}

func optionalEmail(in *string) (*string, bool, error) {
	v, set, err := optional(in, 254)
	if err != nil || v == nil {
		return v, set, err
	}
	a, perr := mail.ParseAddress(*v)
	if perr != nil || a.Address != *v {
		return nil, false, ErrInvalidInput
	}
	return v, true, nil
}

func (s *Service) List(ctx context.Context, orgID string, f Filter) (*Page, error) {
	if f.Status != "" && !validStatus(f.Status) {
		return nil, ErrInvalidInput
	}
	limit := dbx.ClampLimit(f.Limit)
	q := `SELECT ` + cols + ` FROM vendors v WHERE v.organization_id=$1
		AND ($2='' OR v.status=$2)
		AND ($3='' OR v.name ILIKE '%'||$3||'%' OR v.code::text ILIKE '%'||$3||'%' OR v.tax_id ILIKE '%'||$3||'%')`
	args := []any{orgID, f.Status, escapeLike(f.Q)}
	if f.Cursor != "" {
		parts, ok := dbx.DecodeCursor(f.Cursor, 2)
		if !ok || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		q += ` AND (v.code, v.id) > ($4::citext, $5::uuid)`
		args = append(args, parts[0], parts[1])
	}
	q += ` ORDER BY v.code, v.id LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []Vendor{}}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = dbx.EncodeCursor(last.Code, last.ID)
	}
	return page, nil
}

func (s *Service) Get(ctx context.Context, orgID, id string) (*Vendor, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	v, err := scan(s.db.QueryRow(ctx, `SELECT `+cols+` FROM vendors v WHERE v.id=$1 AND v.organization_id=$2`, id, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return v, err
}

func (s *Service) Create(ctx context.Context, p auth.Principal, in CreateInput) (*Vendor, error) {
	code, err := required(in.Code, 32)
	if err != nil {
		return nil, err
	}
	name, err := required(in.Name, 200)
	if err != nil {
		return nil, err
	}
	taxID, _, err := optional(in.TaxID, 64)
	if err != nil {
		return nil, err
	}
	contact, _, err := optional(in.ContactName, 200)
	if err != nil {
		return nil, err
	}
	email, _, err := optionalEmail(in.Email)
	if err != nil {
		return nil, err
	}
	phone, _, err := optional(in.Phone, 64)
	if err != nil {
		return nil, err
	}
	address, _, err := optional(in.Address, 1000)
	if err != nil {
		return nil, err
	}
	notes, _, err := optional(in.Notes, 2000)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	v, err := scan(tx.QueryRow(ctx, `INSERT INTO vendors AS v
		(organization_id, code, name, tax_id, contact_name, email, phone, address, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+cols,
		p.OrgID, code, name, taxID, contact, email, phone, address, notes))
	if dbx.IsUniqueViolation(err) {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "vendor.create", EntityType: "vendor", EntityID: v.ID,
		Metadata: map[string]any{"code": v.Code, "name": v.Name}}); err != nil {
		return nil, err
	}
	return v, tx.Commit(ctx)
}

func (s *Service) Update(ctx context.Context, p auth.Principal, id string, in UpdateInput) (*Vendor, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	// Validasi seluruh input dulu agar tidak menahan lock baris untuk request yang pasti ditolak.
	var name *string
	if in.Name != nil {
		n, err := required(*in.Name, 200)
		if err != nil {
			return nil, err
		}
		name = &n
	}
	if in.Status != nil && !validStatus(*in.Status) {
		return nil, ErrInvalidInput
	}
	taxID, taxSet, err := optional(in.TaxID, 64)
	if err != nil {
		return nil, err
	}
	contact, contactSet, err := optional(in.ContactName, 200)
	if err != nil {
		return nil, err
	}
	email, emailSet, err := optionalEmail(in.Email)
	if err != nil {
		return nil, err
	}
	phone, phoneSet, err := optional(in.Phone, 64)
	if err != nil {
		return nil, err
	}
	address, addressSet, err := optional(in.Address, 1000)
	if err != nil {
		return nil, err
	}
	notes, notesSet, err := optional(in.Notes, 2000)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	cur, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM vendors v WHERE v.id=$1 AND v.organization_id=$2 FOR UPDATE`, id, p.OrgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	changed := []string{}
	meta := map[string]any{}
	if name != nil && *name != cur.Name {
		cur.Name = *name
		changed = append(changed, "name")
	}
	if in.Status != nil && *in.Status != cur.Status {
		meta["status"] = map[string]any{"from": cur.Status, "to": *in.Status}
		cur.Status = *in.Status
		changed = append(changed, "status")
	}
	apply := func(field string, set bool, val *string, dst **string) {
		if set && !equalPtr(val, *dst) {
			*dst = val
			changed = append(changed, field)
		}
	}
	apply("tax_id", taxSet, taxID, &cur.TaxID)
	apply("contact_name", contactSet, contact, &cur.ContactName)
	apply("email", emailSet, email, &cur.Email)
	apply("phone", phoneSet, phone, &cur.Phone)
	apply("address", addressSet, address, &cur.Address)
	apply("notes", notesSet, notes, &cur.Notes)
	if len(changed) == 0 {
		return cur, nil
	}
	out, err := scan(tx.QueryRow(ctx, `UPDATE vendors v SET name=$3, tax_id=$4, contact_name=$5, email=$6, phone=$7,
		address=$8, notes=$9, status=$10, updated_at=now()
		WHERE v.id=$1 AND v.organization_id=$2 RETURNING `+cols,
		id, p.OrgID, cur.Name, cur.TaxID, cur.ContactName, cur.Email, cur.Phone, cur.Address, cur.Notes, cur.Status))
	if dbx.IsUniqueViolation(err) {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, err
	}
	meta["fields"] = changed
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "vendor.update", EntityType: "vendor", EntityID: id, Metadata: meta}); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

func equalPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
}

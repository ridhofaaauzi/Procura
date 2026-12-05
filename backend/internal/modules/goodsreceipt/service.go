// Package goodsreceipt: Goods Receipt Note (GRN / Penerimaan Barang) untuk Purchase Order berstatus issued.
// Satu PO dapat menerima barang dalam beberapa kali pengiriman (parsial/penuh) selama kuantitas kumulatif
// pada GRN berstatus recorded tidak melebihi kuantitas PO per item. GRN bersifat immutable dan hanya dapat
// dibatalkan (void) dengan alasan wajib untuk mengembalikan kuota penerimaan.
package goodsreceipt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
	"github.com/procura/procura/backend/internal/platform/docnum"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrInvalidState = errors.New("status tidak mengizinkan aksi ini")
	ErrQuantity     = errors.New("kuantitas penerimaan melebihi sisa kuantitas PO")
)

const (
	StatusRecorded = "recorded"
	StatusVoided   = "voided"

	ConditionGood    = "good"
	ConditionDamaged = "damaged"
	ConditionPartial = "partial"

	maxItems = 200
)

type Service struct {
	db     *pgxpool.Pool
	notify *notification.Service
	now    func() time.Time
}

func NewService(db *pgxpool.Pool, n *notification.Service) *Service {
	return &Service{db: db, notify: n, now: time.Now}
}

type GoodsReceipt struct {
	ID                 string     `json:"id"`
	Number             string     `json:"number"`
	Status             string     `json:"status"`
	PurchaseOrderID    string     `json:"purchase_order_id"`
	PONumber           *string    `json:"po_number"`
	VendorID           string     `json:"vendor_id"`
	VendorName         string     `json:"vendor_name"`
	ReceivedDate       string     `json:"received_date"`
	DeliveryNoteNumber *string    `json:"delivery_note_number"`
	Notes              *string    `json:"notes"`
	VoidReason         *string    `json:"void_reason"`
	ReceivedBy         string     `json:"received_by"`
	ReceivedByName     string     `json:"received_by_name"`
	VoidedAt           *time.Time `json:"voided_at"`
	ItemCount          int        `json:"item_count"`
	TotalQuantity      string     `json:"total_quantity"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type Item struct {
	ID               string  `json:"id"`
	POItemID         string  `json:"po_item_id"`
	LineNo           int     `json:"line_no"`
	Description      string  `json:"description"`
	Unit             string  `json:"unit"`
	OrderedQuantity  string  `json:"ordered_quantity"`
	QuantityReceived string  `json:"quantity_received"`
	Condition        string  `json:"condition"`
	Notes            *string `json:"notes"`
}

type Detail struct {
	GoodsReceipt
	Items []Item `json:"items"`
}

type ItemInput struct {
	POItemID         string      `json:"po_item_id"`
	QuantityReceived json.Number `json:"quantity_received"`
	Condition        string      `json:"condition"`
	Notes            *string     `json:"notes"`
}

type CreateInput struct {
	ReceivedDate       string      `json:"received_date"`
	DeliveryNoteNumber *string     `json:"delivery_note_number"`
	Notes              *string     `json:"notes"`
	Items              []ItemInput `json:"items"`
}

type Filter struct {
	POID, Status, Q string
	Limit           int
	Cursor          string
}

type Page struct {
	Items      []GoodsReceipt `json:"items"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

type ReceiptLine struct {
	POItemID          string `json:"po_item_id"`
	PRItemID          string `json:"pr_item_id"`
	LineNo            int    `json:"line_no"`
	Description       string `json:"description"`
	Unit              string `json:"unit"`
	OrderedQuantity   string `json:"ordered_quantity"`
	ReceivedQuantity  string `json:"received_quantity"`
	RemainingQuantity string `json:"remaining_quantity"`
}

type ReceiptStatus struct {
	Lines             []ReceiptLine `json:"lines"`
	FullyReceived     bool          `json:"fully_received"`
	PartiallyReceived bool          `json:"partially_received"`
}

const grnCols = `g.id, g.number, g.status, g.purchase_order_id, o.number, o.vendor_id, v.name,
	g.received_date::text, g.delivery_note_number, g.notes, g.void_reason,
	g.received_by, u.full_name, g.voided_at,
	agg.item_count, agg.total_quantity, g.created_at, g.updated_at`

const grnFrom = ` FROM goods_receipts g
	JOIN purchase_orders o ON o.organization_id=g.organization_id AND o.id=g.purchase_order_id
	JOIN vendors v ON v.organization_id=o.organization_id AND v.id=o.vendor_id
	JOIN memberships m ON m.organization_id=g.organization_id AND m.id=g.received_by
	JOIN users u ON u.id=m.user_id
	LEFT JOIN LATERAL (
		SELECT count(*)::int AS item_count, COALESCE(SUM(gi.quantity_received),0)::text AS total_quantity
		FROM goods_receipt_items gi WHERE gi.goods_receipt_id=g.id
	) agg ON true`

func scanGRN(row pgx.Row) (*GoodsReceipt, error) {
	var g GoodsReceipt
	err := row.Scan(
		&g.ID, &g.Number, &g.Status, &g.PurchaseOrderID, &g.PONumber, &g.VendorID, &g.VendorName,
		&g.ReceivedDate, &g.DeliveryNoteNumber, &g.Notes, &g.VoidReason,
		&g.ReceivedBy, &g.ReceivedByName, &g.VoidedAt,
		&g.ItemCount, &g.TotalQuantity, &g.CreatedAt, &g.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (s *Service) POExists(ctx context.Context, orgID, poID string) error {
	if !dbx.IsUUID(poID) {
		return ErrNotFound
	}
	var ok bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM purchase_orders WHERE organization_id=$1 AND id=$2)`, orgID, poID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (s *Service) List(ctx context.Context, orgID string, f Filter) (*Page, error) {
	if f.Status != "" && f.Status != StatusRecorded && f.Status != StatusVoided {
		return nil, ErrInvalidInput
	}
	if f.POID != "" && !dbx.IsUUID(f.POID) {
		return nil, ErrInvalidInput
	}
	limit := dbx.ClampLimit(f.Limit)
	where := []string{"g.organization_id=$1"}
	args := []any{orgID}
	add := func(cond string, v ...any) {
		for _, x := range v {
			args = append(args, x)
			cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), 1)
		}
		where = append(where, cond)
	}
	if f.POID != "" {
		add("g.purchase_order_id=?", f.POID)
	}
	if f.Status != "" {
		add("g.status=?", f.Status)
	}
	if q := escapeLike(f.Q); q != "" {
		add("(g.number ILIKE '%'||?||'%' OR o.number ILIKE '%'||?||'%' OR COALESCE(g.delivery_note_number,'') ILIKE '%'||?||'%' OR v.name ILIKE '%'||?||'%')", q, q, q, q)
	}
	if f.Cursor != "" {
		parts, ok := dbx.DecodeCursor(f.Cursor, 2)
		if !ok || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		ts, err := time.Parse(time.RFC3339Nano, parts[0])
		if err != nil {
			return nil, ErrInvalidInput
		}
		add("(g.created_at, g.id) < (?, ?::uuid)", ts, parts[1])
	}

	query := `SELECT ` + grnCols + grnFrom + ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY g.created_at DESC, g.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page := &Page{Items: []GoodsReceipt{}}
	for rows.Next() {
		g, err := scanGRN(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *g)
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

func (s *Service) Get(ctx context.Context, orgID, id string) (*Detail, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	g, err := scanGRN(s.db.QueryRow(ctx, `SELECT `+grnCols+grnFrom+` WHERE g.organization_id=$1 AND g.id=$2`, orgID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT gi.id, gi.po_item_id, pi.line_no, pri.description, pri.unit,
		pi.quantity::text, gi.quantity_received::text, gi.condition, gi.notes
		FROM goods_receipt_items gi
		JOIN po_items pi ON pi.id=gi.po_item_id
		JOIN pr_items pri ON pri.id=pi.pr_item_id
		WHERE gi.organization_id=$1 AND gi.goods_receipt_id=$2
		ORDER BY pi.line_no ASC`, orgID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.POItemID, &it.LineNo, &it.Description, &it.Unit,
			&it.OrderedQuantity, &it.QuantityReceived, &it.Condition, &it.Notes); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &Detail{GoodsReceipt: *g, Items: items}, nil
}

func (s *Service) ReceiptStatus(ctx context.Context, orgID, poID string) (*ReceiptStatus, error) {
	if err := s.POExists(ctx, orgID, poID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT pi.id, pi.pr_item_id, pi.line_no, pri.description, pri.unit,
		pi.quantity::text,
		COALESCE(rec.qty, 0)::text,
		(pi.quantity - COALESCE(rec.qty, 0))::text
		FROM po_items pi
		JOIN pr_items pri ON pri.id=pi.pr_item_id
		LEFT JOIN LATERAL (
			SELECT SUM(gi.quantity_received) AS qty
			FROM goods_receipt_items gi
			JOIN goods_receipts gr ON gr.organization_id=gi.organization_id AND gr.id=gi.goods_receipt_id
			WHERE gi.po_item_id=pi.id AND gr.status='recorded'
		) rec ON true
		WHERE pi.organization_id=$1 AND pi.purchase_order_id=$2
		ORDER BY pi.line_no ASC`, orgID, poID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	lines := []ReceiptLine{}
	fully := true
	anyReceived := false
	for rows.Next() {
		var l ReceiptLine
		if err := rows.Scan(&l.POItemID, &l.PRItemID, &l.LineNo, &l.Description, &l.Unit,
			&l.OrderedQuantity, &l.ReceivedQuantity, &l.RemainingQuantity); err != nil {
			return nil, err
		}
		rem, ok := parseRat(l.RemainingQuantity)
		if ok && rem.Sign() > 0 {
			fully = false
		}
		rec, ok := parseRat(l.ReceivedQuantity)
		if ok && rec.Sign() > 0 {
			anyReceived = true
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		fully = false
	}
	return &ReceiptStatus{
		Lines:             lines,
		FullyReceived:     fully,
		PartiallyReceived: anyReceived && !fully,
	}, nil
}

type cleanItem struct {
	poItemID  string
	qty       string
	qtyRat    *big.Rat
	condition string
	notes     *string
}

func (s *Service) Create(ctx context.Context, p auth.Principal, poID string, in CreateInput) (*Detail, error) {
	if !dbx.IsUUID(poID) {
		return nil, ErrNotFound
	}
	receivedDate := strings.TrimSpace(in.ReceivedDate)
	if receivedDate == "" {
		receivedDate = s.now().UTC().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", receivedDate); err != nil {
		return nil, ErrInvalidInput
	}
	deliveryNote, err := optionalText(in.DeliveryNoteNumber, 120)
	if err != nil {
		return nil, err
	}
	notes, err := optionalText(in.Notes, 2000)
	if err != nil {
		return nil, err
	}
	items, err := cleanItems(in.Items)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Kunci baris PO untuk menserialisasi penerimaan barang dan pembatalan PO secara konkuren.
	var poStatus, prID, revisionID, vendorID string
	var poNumber *string
	err = tx.QueryRow(ctx, `SELECT status, number, purchase_request_id, revision_id, vendor_id
		FROM purchase_orders WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrgID, poID).
		Scan(&poStatus, &poNumber, &prID, &revisionID, &vendorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if poStatus != "issued" {
		return nil, ErrInvalidState
	}

	// Muat kuantitas ordered dan kuantitas yang sudah diterima untuk seluruh item PO.
	poRows, err := tx.Query(ctx, `SELECT pi.id, pi.quantity::text, COALESCE(rec.qty, 0)::text
		FROM po_items pi
		LEFT JOIN LATERAL (
			SELECT SUM(gi.quantity_received) AS qty
			FROM goods_receipt_items gi
			JOIN goods_receipts gr ON gr.organization_id=gi.organization_id AND gr.id=gi.goods_receipt_id
			WHERE gi.po_item_id=pi.id AND gr.status='recorded'
		) rec ON true
		WHERE pi.organization_id=$1 AND pi.purchase_order_id=$2`, p.OrgID, poID)
	if err != nil {
		return nil, err
	}
	remainingByItem := map[string]*big.Rat{}
	for poRows.Next() {
		var itemID, ordStr, recStr string
		if err := poRows.Scan(&itemID, &ordStr, &recStr); err != nil {
			poRows.Close()
			return nil, err
		}
		ord, ok1 := parseRat(ordStr)
		rec, ok2 := parseRat(recStr)
		if !ok1 || !ok2 {
			poRows.Close()
			return nil, errors.New("gagal membaca kuantitas PO")
		}
		remainingByItem[itemID] = new(big.Rat).Sub(ord, rec)
	}
	if err := poRows.Err(); err != nil {
		poRows.Close()
		return nil, err
	}
	poRows.Close()

	for _, it := range items {
		rem, ok := remainingByItem[it.poItemID]
		if !ok {
			return nil, ErrInvalidInput
		}
		if it.qtyRat.Cmp(rem) > 0 {
			return nil, ErrQuantity
		}
	}

	number, err := docnum.Next(ctx, tx, p.OrgID, "GRN", s.now().UTC().Year())
	if err != nil {
		return nil, err
	}

	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO goods_receipts (
			organization_id, purchase_order_id, number, received_date, delivery_note_number, notes, received_by
		) VALUES ($1,$2,$3,$4::date,$5,$6,$7) RETURNING id`,
		p.OrgID, poID, number, receivedDate, deliveryNote, notes, p.MembershipID).Scan(&id); err != nil {
		return nil, err
	}

	for _, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO goods_receipt_items (
				organization_id, goods_receipt_id, purchase_order_id, po_item_id, quantity_received, condition, notes
			) VALUES ($1,$2,$3,$4,$5::numeric,$6,$7)`,
			p.OrgID, id, poID, it.poItemID, it.qty, it.condition, it.notes); err != nil {
			return nil, err
		}
	}

	if err := audit.Record(ctx, tx, audit.Entry{
		OrgID:             p.OrgID,
		ActorUserID:       p.UserID,
		ActorMembershipID: p.MembershipID,
		Action:            "grn.create",
		EntityType:        "goods_receipt",
		EntityID:          id,
		Metadata: map[string]any{
			"number":            number,
			"purchase_order_id": poID,
			"items":             len(items),
		},
	}); err != nil {
		return nil, err
	}

	if s.notify != nil {
		if err := s.notifyRequester(ctx, tx, p.OrgID, prID, revisionID, vendorID, poID, number, deref(poNumber)); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

func (s *Service) Void(ctx context.Context, p auth.Principal, id, reason string) (*Detail, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > 1000 {
		return nil, ErrInvalidInput
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var status, poID, number string
	err = tx.QueryRow(ctx, `SELECT status, purchase_order_id, number
		FROM goods_receipts WHERE organization_id=$1 AND id=$2 FOR UPDATE`, p.OrgID, id).
		Scan(&status, &poID, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != StatusRecorded {
		return nil, ErrInvalidState
	}

	// Kunci PO juga untuk menjaga serialisasi terhadap operasi PO Cancel / GRN Create konkuren.
	var poExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM purchase_orders WHERE organization_id=$1 AND id=$2 FOR UPDATE)`, p.OrgID, poID).
		Scan(&poExists); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `UPDATE goods_receipts
		SET status='voided', void_reason=$2, voided_at=now(), voided_by=$3, updated_at=now()
		WHERE id=$1`, id, reason, p.MembershipID); err != nil {
		return nil, err
	}

	if err := audit.Record(ctx, tx, audit.Entry{
		OrgID:             p.OrgID,
		ActorUserID:       p.UserID,
		ActorMembershipID: p.MembershipID,
		Action:            "grn.void",
		EntityType:        "goods_receipt",
		EntityID:          id,
		Metadata: map[string]any{
			"number":            number,
			"purchase_order_id": poID,
			"reason":            reason,
		},
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

func (s *Service) Export(ctx context.Context, orgID string, f Filter) ([]GoodsReceipt, error) {
	f.Limit = 100
	return httpx.CollectAll(func(cursor string) ([]GoodsReceipt, string, error) {
		f.Cursor = cursor
		page, err := s.List(ctx, orgID, f)
		if err != nil {
			return nil, "", err
		}
		return page.Items, page.NextCursor, nil
	})
}

func (s *Service) RecordExport(ctx context.Context, p auth.Principal, f Filter, rows int) error {
	return audit.Record(ctx, s.db, audit.Entry{
		OrgID:             p.OrgID,
		ActorUserID:       p.UserID,
		ActorMembershipID: p.MembershipID,
		Action:            "grn.export",
		EntityType:        "goods_receipt",
		Metadata: map[string]any{
			"rows":              rows,
			"status":            f.Status,
			"purchase_order_id": f.POID,
			"q":                 f.Q,
		},
	})
}

func CSVHeader() []string {
	return []string{"Nomor GRN", "Nomor PO", "Vendor", "Status", "Tanggal Terima", "No. Surat Jalan", "Jumlah Item", "Total Qty", "Diterima Oleh", "Dibatalkan", "Alasan Pembatalan", "Dibuat"}
}

func CSVRows(items []GoodsReceipt) [][]string {
	rows := make([][]string, 0, len(items))
	for _, g := range items {
		rows = append(rows, []string{
			httpx.CSVSafe(g.Number),
			httpx.CSVSafe(deref(g.PONumber)),
			httpx.CSVSafe(g.VendorName),
			g.Status,
			g.ReceivedDate,
			httpx.CSVSafe(deref(g.DeliveryNoteNumber)),
			strconv.Itoa(g.ItemCount),
			g.TotalQuantity,
			httpx.CSVSafe(g.ReceivedByName),
			formatTime(g.VoidedAt),
			httpx.CSVSafe(deref(g.VoidReason)),
			g.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return rows
}

func (s *Service) notifyRequester(ctx context.Context, tx pgx.Tx, orgID, prID, revisionID, vendorID, poID, grnNumber, poNumber string) error {
	var requester, prNumber, prTitle, vendor string
	err := tx.QueryRow(ctx, `SELECT pr.requester_membership_id, COALESCE(pr.number,''), r.title, v.name
		FROM purchase_requests pr
		JOIN pr_revisions r ON r.organization_id=pr.organization_id AND r.id=$3
		JOIN vendors v ON v.organization_id=pr.organization_id AND v.id=$4
		WHERE pr.id=$1 AND pr.organization_id=$2`, prID, orgID, revisionID, vendorID).
		Scan(&requester, &prNumber, &prTitle, &vendor)
	if err != nil {
		return err
	}
	return s.notify.Notify(ctx, tx, orgID, []string{requester}, notification.Message{
		Type:       "grn.recorded",
		Title:      "Barang diterima: " + grnNumber,
		Body:       fmt.Sprintf("Penerimaan barang %s untuk PO %s (PR %s \"%s\") dari vendor %s telah dicatat.", grnNumber, poNumber, prNumber, prTitle, vendor),
		EntityType: "purchase_order",
		EntityID:   poID,
	})
}

func cleanItems(in []ItemInput) ([]cleanItem, error) {
	if len(in) == 0 || len(in) > maxItems {
		return nil, ErrInvalidInput
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]cleanItem, 0, len(in))
	for _, it := range in {
		if !dbx.IsUUID(it.POItemID) {
			return nil, ErrInvalidInput
		}
		if _, dup := seen[it.POItemID]; dup {
			return nil, ErrInvalidInput
		}
		seen[it.POItemID] = struct{}{}

		qtyStr := strings.TrimSpace(it.QuantityReceived.String())
		qtyRat, ok := parseRat(qtyStr)
		if !ok || qtyRat.Sign() <= 0 {
			return nil, ErrInvalidInput
		}
		cond := strings.TrimSpace(it.Condition)
		if cond == "" {
			cond = ConditionGood
		}
		if cond != ConditionGood && cond != ConditionDamaged && cond != ConditionPartial {
			return nil, ErrInvalidInput
		}
		notes, err := optionalText(it.Notes, 1000)
		if err != nil {
			return nil, err
		}
		out = append(out, cleanItem{
			poItemID:  it.POItemID,
			qty:       qtyStr,
			qtyRat:    qtyRat,
			condition: cond,
			notes:     notes,
		})
	}
	return out, nil
}

func optionalText(s *string, maxLen int) (*string, error) {
	if s == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(v) > maxLen {
		return nil, ErrInvalidInput
	}
	return &v, nil
}

func parseRat(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "eE ") {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

func escapeLike(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return ""
	}
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(q)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

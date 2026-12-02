// Package po: Purchase Order (FR-PO-*). Satu PO = satu vendor dengan item dari satu PR yang sudah approved;
// satu PR dapat menghasilkan banyak PO selama kuantitas kumulatif per item tidak melebihi kuantitas PR.
// Draft menahan kuantitas; issue memberi nomor, membekukan PO, dan memindahkan nilainya dari reservation PR
// ke used; cancel mengembalikan kuantitas dan budget. Operasi tulis mengunci baris PR (serial per PR).
package po

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/modules/notification"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrInvalidState = errors.New("status tidak mengizinkan aksi ini")
	ErrQuantity     = errors.New("kuantitas melebihi sisa kuantitas PR")
	ErrBudget       = errors.New("budget tidak dapat dikonsumsi")
)

const (
	StatusDraft     = "draft"
	StatusIssued    = "issued"
	StatusCancelled = "cancelled"
	maxItems        = 200
	refPR           = "pr_revision"
	docPO           = "purchase_order"
)

type Service struct {
	db     *pgxpool.Pool
	budget *budget.Service
	notify *notification.Service
	now    func() time.Time
}

func NewService(db *pgxpool.Pool, b *budget.Service, n *notification.Service) *Service {
	return &Service{db: db, budget: b, notify: n, now: time.Now}
}

type PO struct {
	ID                string     `json:"id"`
	Number            *string    `json:"number"`
	Status            string     `json:"status"`
	PurchaseRequestID string     `json:"purchase_request_id"`
	PRNumber          *string    `json:"pr_number"`
	RevisionNo        int        `json:"revision_no"`
	VendorID          string     `json:"vendor_id"`
	VendorName        string     `json:"vendor_name"`
	QuotationID       *string    `json:"quotation_id"`
	ExpectedDelivery  *string    `json:"expected_delivery"`
	Notes             *string    `json:"notes"`
	TotalAmount       string     `json:"total_amount"`
	ItemCount         int        `json:"item_count"`
	IssuedAt          *time.Time `json:"issued_at"`
	CancelledAt       *time.Time `json:"cancelled_at"`
	CancelReason      *string    `json:"cancel_reason"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type Item struct {
	PRItemID    string  `json:"pr_item_id"`
	LineNo      int     `json:"line_no"`
	Description string  `json:"description"`
	Unit        string  `json:"unit"`
	Quantity    string  `json:"quantity"`
	UnitPrice   string  `json:"unit_price"`
	LineTotal   string  `json:"line_total"`
	PRQuantity  string  `json:"pr_quantity"`
	PRUnitPrice string  `json:"pr_estimated_unit_price"`
	Notes       *string `json:"notes"`
}

type Detail struct {
	PO
	Items []Item `json:"items"`
}

type ItemInput struct {
	PRItemID  string      `json:"pr_item_id"`
	Quantity  json.Number `json:"quantity"`
	UnitPrice json.Number `json:"unit_price"`
	Notes     *string     `json:"notes"`
}

type CreateInput struct {
	VendorID         string      `json:"vendor_id"`
	QuotationID      *string     `json:"quotation_id"`
	ExpectedDelivery *string     `json:"expected_delivery"`
	Notes            *string     `json:"notes"`
	Items            []ItemInput `json:"items"`
}

// UpdateInput: field yang tidak dikirim tidak diubah; string kosong mengosongkan field opsional;
// Items (bila dikirim) mengganti seluruh baris. Hanya untuk PO draft.
type UpdateInput struct {
	VendorID         *string      `json:"vendor_id"`
	QuotationID      *string      `json:"quotation_id"`
	ExpectedDelivery *string      `json:"expected_delivery"`
	Notes            *string      `json:"notes"`
	Items            *[]ItemInput `json:"items"`
}

type Filter struct {
	VendorID, Status, PRID, Q string
	Limit                     int
	Cursor                    string
}

type Page struct {
	Items      []PO   `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type OrderLine struct {
	PRItemID          string `json:"pr_item_id"`
	LineNo            int    `json:"line_no"`
	Description       string `json:"description"`
	Unit              string `json:"unit"`
	Quantity          string `json:"quantity"`
	OrderedQuantity   string `json:"ordered_quantity"` // PO draft + issued
	IssuedQuantity    string `json:"issued_quantity"`
	RemainingQuantity string `json:"remaining_quantity"`
}

type OrderStatus struct {
	Lines        []OrderLine `json:"lines"`
	FullyOrdered bool        `json:"fully_ordered"`
}

// ---------- baca ----------

const cols = `o.id, o.number, o.status, o.purchase_request_id, p.number, r.revision_no, o.vendor_id, v.name, o.quotation_id,
	o.expected_delivery::text, o.notes,
	agg.total_amount, agg.item_count,
	o.issued_at, o.cancelled_at, o.cancel_reason, o.created_at, o.updated_at`
const from = ` FROM purchase_orders o
	JOIN purchase_requests p ON p.organization_id=o.organization_id AND p.id=o.purchase_request_id
	JOIN pr_revisions r ON r.organization_id=o.organization_id AND r.id=o.revision_id
	JOIN vendors v ON v.organization_id=o.organization_id AND v.id=o.vendor_id
	LEFT JOIN LATERAL (
		SELECT COALESCE(SUM(ROUND(i.quantity*i.unit_price,2)),0)::text AS total_amount, count(*) AS item_count
		FROM po_items i WHERE i.purchase_order_id=o.id
	) agg ON true`

func scan(row pgx.Row) (*PO, error) {
	var o PO
	err := row.Scan(&o.ID, &o.Number, &o.Status, &o.PurchaseRequestID, &o.PRNumber, &o.RevisionNo, &o.VendorID, &o.VendorName,
		&o.QuotationID, &o.ExpectedDelivery, &o.Notes, &o.TotalAmount, &o.ItemCount, &o.IssuedAt, &o.CancelledAt, &o.CancelReason,
		&o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

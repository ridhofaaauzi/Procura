package attachment

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

const (
	EntityPR        = "purchase_request"
	EntityQuotation = "quotation"
	EntityPO        = "purchase_order"
)

var (
	ErrNotFound        = errors.New("data tidak ditemukan")
	ErrForbidden       = errors.New("akses ditolak")
	ErrInvalidInput    = errors.New("berkas tidak valid atau kosong")
	ErrUnsupportedType = errors.New("tipe berkas tidak diizinkan; hanya PDF, JPG, dan PNG")
	ErrFileTooLarge    = errors.New("ukuran berkas melebihi batas maksimal 10 MB")
	ErrLimitExceeded   = errors.New("maksimal 10 lampiran per dokumen")
	ErrInvalidState    = errors.New("status dokumen tidak mengizinkan perubahan lampiran")
)

// Permissions dipenuhi oleh *access.Service.
type Permissions interface {
	Has(ctx context.Context, p auth.Principal, code string) (bool, error)
}

type Attachment struct {
	ID           string    `json:"id"`
	EntityType   string    `json:"entity_type"`
	EntityID     string    `json:"entity_id"`
	FileName     string    `json:"file_name"`
	ContentType  string    `json:"content_type"`
	SizeBytes    int64     `json:"size_bytes"`
	SHA256       string    `json:"sha256"`
	UploadedBy   string    `json:"uploaded_by_membership_id"`
	UploaderName string    `json:"uploader_name"`
	CreatedAt    time.Time `json:"created_at"`
}

type DownloadResult struct {
	Attachment Attachment
	Body       io.ReadCloser
}

type Service struct {
	db    *pgxpool.Pool
	perms Permissions
	store Store
}

func NewService(db *pgxpool.Pool, perms Permissions, store Store) *Service {
	return &Service{db: db, perms: perms, store: store}
}

func validEntityType(t string) bool {
	return t == EntityPR || t == EntityQuotation || t == EntityPO
}

// List mengembalikan daftar lampiran untuk dokumen induk setelah memeriksa izin baca dan isolasi tenant.
func (s *Service) List(ctx context.Context, p auth.Principal, entityType, entityID string) ([]Attachment, error) {
	if !validEntityType(entityType) || !dbx.IsUUID(entityID) {
		return nil, ErrNotFound
	}
	if err := s.checkRead(ctx, p, entityType, entityID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT a.id, a.entity_type, a.entity_id, a.file_name, a.content_type,
		a.size_bytes, a.sha256, a.uploaded_by_membership_id, u.full_name, a.created_at
		FROM attachments a
		JOIN memberships m ON m.organization_id=a.organization_id AND m.id=a.uploaded_by_membership_id
		JOIN users u ON u.id=m.user_id
		WHERE a.organization_id=$1 AND a.entity_type=$2 AND a.entity_id=$3
		ORDER BY a.created_at DESC, a.id DESC`, p.OrgID, entityType, entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Attachment{}
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.EntityType, &a.EntityID, &a.FileName, &a.ContentType,
			&a.SizeBytes, &a.SHA256, &a.UploadedBy, &a.UploaderName, &a.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

// Upload memvalidasi isi berkas (magic bytes, ukuran <= 10 MB), izin & status dokumen induk, batas 10 berkas (row lock),
// menyimpan biner ke store, lalu mencatat metadata dan audit dalam satu transaksi.
func (s *Service) Upload(ctx context.Context, p auth.Principal, entityType, entityID, rawFilename string, body io.Reader) (*Attachment, error) {
	if !validEntityType(entityType) || !dbx.IsUUID(entityID) {
		return nil, ErrNotFound
	}
	// Periksa izin awal sebelum membaca seluruh berkas.
	if err := s.checkWritePermission(ctx, p, entityType); err != nil {
		return nil, err
	}

	// Baca maksimal MaxFileSize+1 byte untuk mendeteksi kelebihan ukuran tanpa menghabiskan memori.
	data, err := io.ReadAll(io.LimitReader(body, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, ErrInvalidInput
	}
	if len(data) > MaxFileSize {
		return nil, ErrFileTooLarge
	}

	headLen := min(len(data), 512)
	contentType, ok := DetectAllowedContentType(data[:headLen])
	if !ok {
		return nil, ErrUnsupportedType
	}
	fileName := SanitizeFilename(rawFilename, contentType)
	sum := sha256.Sum256(data)
	hashHex := hex.EncodeToString(sum[:])

	storageKey, err := newStorageKey(p.OrgID)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Kunci baris dokumen induk agar status dan kuota 10 berkas aman terhadap upload bersamaan.
	if err := s.lockAndCheckWritable(ctx, tx, p, entityType, entityID); err != nil {
		return nil, err
	}

	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM attachments
		WHERE organization_id=$1 AND entity_type=$2 AND entity_id=$3`, p.OrgID, entityType, entityID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= MaxFilesPerDocument {
		return nil, ErrLimitExceeded
	}

	if err := s.store.Put(ctx, storageKey, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = s.store.Delete(context.Background(), storageKey)
		}
	}()

	var att Attachment
	err = tx.QueryRow(ctx, `INSERT INTO attachments
		(organization_id, entity_type, entity_id, file_name, content_type, size_bytes, sha256, storage_key, uploaded_by_membership_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, entity_type, entity_id, file_name, content_type, size_bytes, sha256, uploaded_by_membership_id, created_at`,
		p.OrgID, entityType, entityID, fileName, contentType, int64(len(data)), hashHex, storageKey, p.MembershipID).
		Scan(&att.ID, &att.EntityType, &att.EntityID, &att.FileName, &att.ContentType,
			&att.SizeBytes, &att.SHA256, &att.UploadedBy, &att.CreatedAt)
	if err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT u.full_name FROM memberships m JOIN users u ON u.id=m.user_id
		WHERE m.organization_id=$1 AND m.id=$2`, p.OrgID, p.MembershipID).Scan(&att.UploaderName); err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "attachment.upload", EntityType: entityType, EntityID: entityID,
		Metadata: map[string]any{
			"attachment_id": att.ID,
			"file_name":     att.FileName,
			"content_type":  att.ContentType,
			"size_bytes":    att.SizeBytes,
			"sha256":        att.SHA256,
		},
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	committed = true
	return &att, nil
}

// Download membuka berkas lampiran setelah memeriksa isolasi tenant dan izin baca dokumen induknya.
func (s *Service) Download(ctx context.Context, p auth.Principal, id string) (*DownloadResult, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	var att Attachment
	var storageKey string
	err := s.db.QueryRow(ctx, `SELECT id, entity_type, entity_id, file_name, content_type, size_bytes, sha256, storage_key, uploaded_by_membership_id, created_at
		FROM attachments WHERE id=$1 AND organization_id=$2`, id, p.OrgID).
		Scan(&att.ID, &att.EntityType, &att.EntityID, &att.FileName, &att.ContentType,
			&att.SizeBytes, &att.SHA256, &storageKey, &att.UploadedBy, &att.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := s.checkRead(ctx, p, att.EntityType, att.EntityID); err != nil {
		return nil, err
	}
	rc, err := s.store.Open(ctx, storageKey)
	if err != nil {
		return nil, err
	}
	return &DownloadResult{Attachment: att, Body: rc}, nil
}

// Delete menghapus lampiran jika pengguna berhak mengubah dokumen induk dan status dokumen masih mengizinkan.
func (s *Service) Delete(ctx context.Context, p auth.Principal, id string) error {
	if !dbx.IsUUID(id) {
		return ErrNotFound
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var entityType, entityID, fileName, storageKey string
	err = tx.QueryRow(ctx, `SELECT entity_type, entity_id, file_name, storage_key
		FROM attachments WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, p.OrgID).
		Scan(&entityType, &entityID, &fileName, &storageKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := s.checkWritePermission(ctx, p, entityType); err != nil {
		return err
	}
	if err := s.lockAndCheckWritable(ctx, tx, p, entityType, entityID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM attachments WHERE id=$1 AND organization_id=$2`, id, p.OrgID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "attachment.delete", EntityType: entityType, EntityID: entityID,
		Metadata: map[string]any{"attachment_id": id, "file_name": fileName},
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_ = s.store.Delete(context.Background(), storageKey)
	return nil
}

func (s *Service) checkRead(ctx context.Context, p auth.Principal, entityType, entityID string) error {
	switch entityType {
	case EntityPR:
		hasReadAll, err := s.perms.Has(ctx, p, "pr.read_all")
		if err != nil {
			return err
		}
		hasRead, err := s.perms.Has(ctx, p, "pr.read")
		if err != nil {
			return err
		}
		hasApprove, err := s.perms.Has(ctx, p, "pr.approve")
		if err != nil {
			return err
		}
		if !hasReadAll && !hasRead && !hasApprove {
			return ErrForbidden
		}
		var requesterID string
		err = s.db.QueryRow(ctx, `SELECT requester_membership_id FROM purchase_requests WHERE id=$1 AND organization_id=$2`,
			entityID, p.OrgID).Scan(&requesterID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if hasReadAll || requesterID == p.MembershipID {
			return nil
		}
		var involved bool
		err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval_tasks t JOIN approval_cycles c
			ON c.organization_id=t.organization_id AND c.id=t.cycle_id
			WHERE c.purchase_request_id=$1 AND t.membership_id=$2 AND t.organization_id=$3)`,
			entityID, p.MembershipID, p.OrgID).Scan(&involved)
		if err != nil {
			return err
		}
		if !involved {
			return ErrNotFound
		}
		return nil

	case EntityQuotation:
		ok, err := s.perms.Has(ctx, p, "quotation.read")
		if err != nil {
			return err
		}
		if !ok {
			return ErrForbidden
		}
		var exists bool
		err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM quotations WHERE id=$1 AND organization_id=$2)`,
			entityID, p.OrgID).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return nil

	case EntityPO:
		ok, err := s.perms.Has(ctx, p, "po.read")
		if err != nil {
			return err
		}
		if !ok {
			return ErrForbidden
		}
		var exists bool
		err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM purchase_orders WHERE id=$1 AND organization_id=$2)`,
			entityID, p.OrgID).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return nil
	}
	return ErrNotFound
}

func (s *Service) checkWritePermission(ctx context.Context, p auth.Principal, entityType string) error {
	var code string
	switch entityType {
	case EntityPR:
		code = "pr.create"
	case EntityQuotation:
		code = "quotation.manage"
	case EntityPO:
		code = "po.manage"
	default:
		return ErrNotFound
	}
	ok, err := s.perms.Has(ctx, p, code)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

func (s *Service) lockAndCheckWritable(ctx context.Context, tx pgx.Tx, p auth.Principal, entityType, entityID string) error {
	switch entityType {
	case EntityPR:
		var status, requesterID string
		err := tx.QueryRow(ctx, `SELECT status, requester_membership_id FROM purchase_requests
			WHERE id=$1 AND organization_id=$2 FOR UPDATE`, entityID, p.OrgID).Scan(&status, &requesterID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if requesterID != p.MembershipID {
			hasReadAll, err := s.perms.Has(ctx, p, "pr.read_all")
			if err != nil {
				return err
			}
			if hasReadAll {
				return ErrForbidden
			}
			return ErrNotFound
		}
		if status != "draft" {
			return ErrInvalidState
		}
		return nil

	case EntityQuotation:
		var qStatus, prStatus string
		err := tx.QueryRow(ctx, `SELECT q.status, pr.status
			FROM quotations q
			JOIN purchase_requests pr ON pr.organization_id=q.organization_id AND pr.id=q.purchase_request_id
			WHERE q.id=$1 AND q.organization_id=$2 FOR UPDATE OF q`, entityID, p.OrgID).Scan(&qStatus, &prStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if qStatus == "withdrawn" || (prStatus != "in_approval" && prStatus != "approved") {
			return ErrInvalidState
		}
		return nil

	case EntityPO:
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM purchase_orders
			WHERE id=$1 AND organization_id=$2 FOR UPDATE`, entityID, p.OrgID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "draft" {
			return ErrInvalidState
		}
		return nil
	}
	return ErrNotFound
}

func newStorageKey(orgID string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s", orgID, hex.EncodeToString(b)), nil
}

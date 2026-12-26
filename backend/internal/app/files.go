package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"

	"cateringapp/internal/models"
	"cateringapp/internal/storage"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const MaxUpload = 10 << 20

var fileTypes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "application/pdf": ".pdf"}

// fileAccess checks the business record behind a file; the file itself has no
// permissions of its own.
func (s *App) fileAccess(tx *gorm.DB, a *Actor, kind string, id uuid.UUID, write bool) (*uuid.UUID, error) {
	switch kind {
	case "expense":
		if write {
			x, err := expenseForChange(tx, a, id, "expenses.create")
			if err != nil {
				return nil, err
			}
			return x.EventID, nil
		}
		var x models.Expense
		err := visibleExpenses(tx, a).First(&x, "expenses.id = ?", id).Error
		return x.EventID, orNotFound(err, "Expense")
	case "payment":
		perm := "payments.view"
		if write {
			perm = "payments.create"
		}
		if err := a.Require(perm); err != nil {
			return nil, err
		}
		var p models.Payment
		if err := tx.First(&p, "id = ?", id).Error; err != nil {
			return nil, orNotFound(err, "Payment")
		}
		_, err := findEvent(tx, a, p.EventID)
		return &p.EventID, err
	case "event":
		if write && !a.Can("events.update") && !a.Can("events.update_assigned") {
			return nil, forbidden()
		}
		_, err := findEvent(tx, a, id)
		return &id, err
	}
	return nil, Invalid("Files can be added to an expense, payment or event")
}

func TypeOf(data []byte) string { return http.DetectContentType(data) }

func (s *App) Attach(ctx context.Context, a *Actor, kind string, id uuid.UUID, name string, r io.Reader) (*models.Attachment, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxUpload+1))
	if err != nil {
		return nil, Invalid("The upload was interrupted")
	}
	if len(data) > MaxUpload {
		return nil, Invalid("Files can be at most 10 MB")
	}
	// Trust the bytes, not the name or type the client claims.
	ct := TypeOf(data)
	ext, ok := fileTypes[ct]
	if !ok {
		return nil, Invalid("Only photos (JPG, PNG, WebP) and PDFs can be attached")
	}
	f := models.Attachment{EntityType: kind, EntityID: id, Filename: safeName(name, ext), ContentType: ct, Size: int64(len(data)),
		StorageKey: uuid.NewString() + ext, UploadedBy: a.ID()}
	// Check first, then store, then record: nothing is uploaded for someone who
	// may not, and no transaction stays open during a slow upload.
	if _, err := s.fileAccess(s.db(ctx), a, kind, id, true); err != nil {
		return nil, err
	}
	if err := s.Store.Put(ctx, f.StorageKey, ct, data); err != nil {
		slog.Error("file storage: save failed", "error", err)
		return nil, &Error{http.StatusServiceUnavailable, "storage_unavailable", "The file could not be saved right now. Please try again."}
	}
	err = s.tx(ctx, func(tx *gorm.DB) error {
		if f.EventID, err = s.fileAccess(tx, a, kind, id, true); err != nil {
			return err
		}
		if err := tx.Create(&f).Error; err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: "attach", Type: kind, ID: id, EventID: f.EventID, Summary: "Attached " + f.Filename, After: f})
	})
	if err != nil {
		// Not recorded, so nothing refers to it.
		if err := s.Store.Delete(context.WithoutCancel(ctx), f.StorageKey); err != nil {
			slog.Error("file storage: cleanup failed", "key", f.StorageKey, "error", err)
		}
		return nil, err
	}
	return &f, nil
}

func safeName(n, ext string) string {
	n = n[strings.LastIndexAny(n, `/\`)+1:]
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\"<>|:*?`, r) {
			return -1
		}
		return r
	}, n)
	n = strings.TrimSpace(strings.TrimSuffix(n, filepath.Ext(n)))
	if r := []rune(n); len(r) > 80 {
		n = string(r[:80])
	}
	if n == "" {
		n = "file"
	}
	return n + ext
}

// File returns the record and its contents, after checking access. The caller closes it.
func (s *App) File(ctx context.Context, a *Actor, id uuid.UUID) (*models.Attachment, io.ReadCloser, error) {
	var f models.Attachment
	db := s.db(ctx)
	if err := db.First(&f, "id = ?", id).Error; err != nil {
		return nil, nil, orNotFound(err, "File")
	}
	if _, err := s.fileAccess(db, a, f.EntityType, f.EntityID, false); err != nil {
		return nil, nil, NotFound("File")
	}
	r, err := s.Store.Get(ctx, f.StorageKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil, &Error{http.StatusGone, "file_lost", "This file is no longer on the server"}
	}
	if err != nil {
		slog.Error("file storage: read failed", "error", err)
		return nil, nil, &Error{http.StatusServiceUnavailable, "storage_unavailable", "The file can't be opened right now. Please try again."}
	}
	return &f, r, nil
}

func (s *App) Files(ctx context.Context, a *Actor, kind string, id uuid.UUID) ([]models.Attachment, error) {
	db := s.db(ctx)
	if _, err := s.fileAccess(db, a, kind, id, false); err != nil {
		return nil, err
	}
	out := []models.Attachment{}
	return out, db.Where("entity_type = ? AND entity_id = ?", kind, id).Order("created_at").Find(&out).Error
}

// Detach hides the file; the stored copy is kept so history stays complete.
func (s *App) Detach(ctx context.Context, a *Actor, id uuid.UUID) error {
	return s.tx(ctx, func(tx *gorm.DB) error {
		var f models.Attachment
		if err := tx.First(&f, "id = ?", id).Error; err != nil {
			return orNotFound(err, "File")
		}
		if _, err := s.fileAccess(tx, a, f.EntityType, f.EntityID, true); err != nil {
			return err
		}
		if err := tx.Delete(&f).Error; err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: "detach", Type: f.EntityType, ID: f.EntityID, EventID: f.EventID, Summary: "Removed attachment " + f.Filename, Before: f})
	})
}

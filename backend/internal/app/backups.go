package app

import (
	"context"
	"fmt"
	"time"

	"cateringapp/internal/models"

	"gorm.io/gorm"
)

const permBackup = "backups.download"

type BackupStatus struct {
	LastAt         *time.Time `json:"last_at"`
	LastBy         string     `json:"last_by"`
	Files          int64      `json:"files"`
	FileBytes      int64      `json:"file_bytes"`
	FilesPermanent bool       `json:"files_permanent"`
}

func (s *App) CanBackup(a *Actor) error { return a.Require(permBackup) }

func lastBackup(db *gorm.DB) (*models.AuditLog, error) {
	var l []models.AuditLog
	err := db.Where("action = 'backup'").Order("id DESC").Limit(1).Find(&l).Error
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

func (s *App) BackupStatus(ctx context.Context, a *Actor) (*BackupStatus, error) {
	if err := s.CanBackup(a); err != nil {
		return nil, err
	}
	db := s.db(ctx)
	var out BackupStatus
	if err := db.Raw(`SELECT count(*) AS files, coalesce(sum(size), 0) AS file_bytes FROM attachments WHERE deleted_at IS NULL`).Scan(&out).Error; err != nil {
		return nil, err
	}
	out.FilesPermanent = s.Store.Permanent() // after Scan, which clears the struct
	l, err := lastBackup(db)
	if l != nil {
		out.LastAt, out.LastBy = &l.CreatedAt, l.UserName
	}
	return &out, err
}

// RecordBackup notes who took a copy of everything, and when.
func (s *App) RecordBackup(ctx context.Context, a *Actor, meta any) error {
	return s.tx(ctx, func(tx *gorm.DB) error {
		return audit(tx, a, Entry{Action: "backup", Type: "settings", ID: "backup", Summary: "Made a backup of all business data", Meta: meta})
	})
}

// remindBackup nudges once a week while no recent backup exists.
func (s *App) remindBackup(tx *gorm.DB) error {
	var events int64
	if err := tx.Model(&models.Event{}).Count(&events).Error; err != nil || events == 0 {
		return err
	}
	l, err := lastBackup(tx)
	if err != nil {
		return err
	}
	now := s.Now()
	body := "No backup has been made yet. Open More, then Backup."
	if l != nil {
		if now.Sub(l.CreatedAt) < 7*24*time.Hour {
			return nil
		}
		body = fmt.Sprintf("The last one was %d days ago. Open More, then Backup.", int(now.Sub(l.CreatedAt).Hours()/24))
	}
	y, w := now.ISOWeek()
	key := fmt.Sprintf("backup:%d-%d", y, w)
	return notifyMoney(tx, nil, permBackup, models.Notification{Type: "backup_due", Title: "Time for a backup", Body: body, DedupeKey: &key})
}

// SetPassword is for the command line: a restored backup has no passwords.
func (s *App) SetPassword(ctx context.Context, email, password string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *gorm.DB) error {
		var u models.User
		if err := tx.Where("lower(email) = lower(?)", email).First(&u).Error; err != nil {
			return orNotFound(err, "User")
		}
		if err := tx.Model(&u).Update("password_hash", hash).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, s.Now(), u.ID).Error; err != nil {
			return err
		}
		return audit(tx, nil, Entry{Action: "update", Type: "user", ID: u.ID, Summary: "Password of " + u.Name + " reset from the server"})
	})
}

// RecordDrive changes a Google Drive connection and notes it in the history.
func (s *App) RecordDrive(ctx context.Context, a *Actor, summary string, change func(tx *gorm.DB) error) error {
	return s.tx(ctx, func(tx *gorm.DB) error {
		if err := change(tx); err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: "update", Type: "settings", ID: "backup", Summary: summary})
	})
}

// Tell sends one notification from the system.
func (s *App) Tell(ctx context.Context, n models.Notification) error { return notify(s.db(ctx), n) }

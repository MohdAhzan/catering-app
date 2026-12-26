package backup

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"cateringapp/internal/app"
	"cateringapp/internal/config"
	"cateringapp/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// drive.file reaches only files this app created, never the rest of the Drive.
const scopes = "openid email https://www.googleapis.com/auth/drive.file"

const callbackPath = "/api/v1/google/callback"

// Copies kept on Drive by the automatic backup; older ones go to the bin.
const keepData, keepFull = 14, 4

// Google holds the addresses, so tests can stand in for the real service.
type Google struct{ Auth, Token, Revoke, API, ID, Secret, Redirect string }

func defaultGoogle(c config.Config) Google {
	return Google{Auth: "https://accounts.google.com/o/oauth2/v2/auth", Token: "https://oauth2.googleapis.com/token",
		Revoke: "https://oauth2.googleapis.com/revoke", API: "https://www.googleapis.com",
		ID: c.GoogleClientID, Secret: c.GoogleClientSecret, Redirect: c.PublicURL + callbackPath}
}

func (g Google) ready() bool {
	return g.ID != "" && g.Secret != "" && !strings.HasPrefix(g.Redirect, "/")
}

var web = &http.Client{Timeout: 10 * time.Minute}

type Link struct {
	UserID        uuid.UUID  `gorm:"primaryKey" json:"-"`
	Email         string     `json:"email"`
	Token         []byte     `json:"-"`
	Automatic     bool       `json:"automatic"`
	LastAt        *time.Time `json:"last_at"`
	LastFullAt    *time.Time `json:"last_full_at"`
	LastAttemptAt *time.Time `json:"-"`
	LastError     string     `json:"last_error"`
	CreatedAt     time.Time  `json:"-"`
}

func (Link) TableName() string { return "google_drive_links" }

type connecting struct {
	user  uuid.UUID
	until time.Time
}

type Status struct {
	*app.BackupStatus
	DriveAvailable bool  `json:"drive_available"`
	Drive          *Link `json:"drive"`
}

func (s *Service) Status(ctx context.Context, a *app.Actor) (*Status, error) {
	b, err := s.App.BackupStatus(ctx, a)
	if err != nil {
		return nil, err
	}
	l, err := s.link(ctx, a.ID())
	return &Status{BackupStatus: b, DriveAvailable: s.Google.ready(), Drive: l}, err
}

func (s *Service) db(ctx context.Context) *gorm.DB { return s.App.DB.WithContext(ctx) }

func (s *Service) link(ctx context.Context, user uuid.UUID) (*Link, error) {
	var l []Link
	if err := s.db(ctx).Where("user_id = ?", user).Limit(1).Find(&l).Error; err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// ── Connecting ──────────────────────────────────────────────────────────────

// Connect returns Google's consent page. The random state ties the answer to
// this person, works once and expires, so nobody can attach another account.
func (s *Service) Connect(a *app.Actor) (string, error) {
	if err := s.App.CanBackup(a); err != nil {
		return "", err
	}
	if !s.Google.ready() {
		return "", app.Conflict("Google Drive has not been set up on the server yet")
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	state := hex.EncodeToString(b)
	s.mu.Lock()
	for k, c := range s.states {
		if time.Now().After(c.until) || c.user == a.ID() {
			delete(s.states, k)
		}
	}
	s.states[state] = connecting{a.ID(), time.Now().Add(10 * time.Minute)}
	s.mu.Unlock()
	return s.Google.Auth + "?" + url.Values{"client_id": {s.Google.ID}, "redirect_uri": {s.Google.Redirect}, "response_type": {"code"},
		"scope": {scopes}, "access_type": {"offline"}, "prompt": {"consent select_account"}, "state": {state}}.Encode(), nil
}

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
	Error   string `json:"error"`
}

var errRevoked = &app.Error{Status: 409, Code: "drive_disconnected", Message: "Google Drive access has ended. Disconnect and connect it again."}

func (s *Service) token(ctx context.Context, v url.Values) (*tokens, error) {
	v.Set("client_id", s.Google.ID)
	v.Set("client_secret", s.Google.Secret)
	req, err := http.NewRequestWithContext(ctx, "POST", s.Google.Token, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r, err := web.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var t tokens
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&t); err != nil {
		return nil, fmt.Errorf("google token: status %d", r.StatusCode)
	}
	if t.Error == "invalid_grant" {
		return nil, errRevoked
	}
	if r.StatusCode != 200 || t.Access == "" {
		return nil, fmt.Errorf("google token: status %d %s", r.StatusCode, t.Error)
	}
	return &t, nil
}

// Finish handles Google sending the person back after they agreed.
func (s *Service) Finish(ctx context.Context, state, code string) error {
	s.mu.Lock()
	c, ok := s.states[state]
	delete(s.states, state)
	s.mu.Unlock()
	if !ok || time.Now().After(c.until) {
		return app.Invalid("This link has expired. Start again from the app.")
	}
	if code == "" {
		return app.Invalid("Google Drive was not connected.")
	}
	a, err := s.App.LoadActor(s.db(ctx), c.user)
	if err != nil {
		return err
	}
	if err := s.App.CanBackup(a); err != nil {
		return err
	}
	t, err := s.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {s.Google.Redirect}})
	if err != nil {
		return err
	}
	if !strings.Contains(t.Scope, "drive.file") {
		return app.Invalid("Please try again and tick the box that lets the app save files to Google Drive.")
	}
	if t.Refresh == "" {
		return app.Invalid("Google did not give lasting access. Please try again.")
	}
	var who struct {
		Email string `json:"email"`
	}
	if err := s.api(ctx, t.Access, "GET", "/oauth2/v3/userinfo", nil, &who); err != nil {
		return err
	}
	sealed, err := s.seal([]byte(t.Refresh))
	if err != nil {
		return err
	}
	l := Link{UserID: c.user, Email: who.Email, Token: sealed, Automatic: true, CreatedAt: time.Now()}
	return s.App.RecordDrive(ctx, a, "Connected Google Drive ("+who.Email+") for backups", func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&l).Error
	})
}

func (s *Service) Disconnect(ctx context.Context, a *app.Actor) error {
	if err := s.App.CanBackup(a); err != nil {
		return err
	}
	l, err := s.link(ctx, a.ID())
	if err != nil || l == nil {
		return err
	}
	if t, err := s.open(l.Token); err == nil {
		// Best effort: forgetting our copy below is what counts.
		req, _ := http.NewRequestWithContext(ctx, "POST", s.Google.Revoke, strings.NewReader(url.Values{"token": {string(t)}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if r, err := web.Do(req); err == nil {
			r.Body.Close()
		}
	}
	return s.App.RecordDrive(ctx, a, "Disconnected Google Drive ("+l.Email+")", func(tx *gorm.DB) error {
		return tx.Delete(&Link{}, "user_id = ?", a.ID()).Error
	})
}

func (s *Service) SetAutomatic(ctx context.Context, a *app.Actor, on bool) error {
	if err := s.App.CanBackup(a); err != nil {
		return err
	}
	say := "Turned off automatic Google Drive backups"
	if on {
		say = "Turned on automatic Google Drive backups"
	}
	return s.App.RecordDrive(ctx, a, say, func(tx *gorm.DB) error {
		r := tx.Model(&Link{}).Where("user_id = ?", a.ID()).Update("automatic", on)
		if r.Error == nil && r.RowsAffected == 0 {
			return app.Conflict("Connect your Google Drive first")
		}
		return r.Error
	})
}

// ── Token encryption ────────────────────────────────────────────────────────

func (s *Service) gcm() (cipher.AEAD, error) {
	k := sha256.Sum256([]byte("google-drive|" + s.App.Cfg.JWTSecret))
	b, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func (s *Service) seal(v []byte) ([]byte, error) {
	g, err := s.gcm()
	if err != nil {
		return nil, err
	}
	n := make([]byte, g.NonceSize())
	if _, err := rand.Read(n); err != nil {
		return nil, err
	}
	return g.Seal(n, n, v, nil), nil
}

func (s *Service) open(v []byte) ([]byte, error) {
	g, err := s.gcm()
	if err != nil {
		return nil, err
	}
	if len(v) < g.NonceSize() {
		return nil, errRevoked
	}
	out, err := g.Open(nil, v[:g.NonceSize()], v[g.NonceSize():], nil)
	if err != nil { // JWT_SECRET was changed
		return nil, errRevoked
	}
	return out, nil
}

// ── Talking to Drive ────────────────────────────────────────────────────────

func driveError(r *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	switch {
	case bytes.Contains(b, []byte("storageQuotaExceeded")):
		return &app.Error{Status: 409, Code: "drive_full", Message: "Your Google Drive is full. Free some space and try again."}
	case r.StatusCode == 401:
		return errRevoked
	}
	return fmt.Errorf("google drive: status %d: %s", r.StatusCode, b)
}

func (s *Service) api(ctx context.Context, access, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.Google.API+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	r, err := web.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode >= 300 {
		return driveError(r)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(out)
}

type driveFile struct {
	ID   string `json:"id"`
	Size string `json:"size"`
	MD5  string `json:"md5Checksum"`
}

func (s *Service) list(ctx context.Context, access, q string) ([]driveFile, error) {
	var out struct {
		Files []driveFile `json:"files"`
	}
	err := s.api(ctx, access, "GET", "/drive/v3/files?"+url.Values{"q": {q + " and trashed = false"}, "orderBy": {"createdTime desc"}, "pageSize": {"100"}, "fields": {"files(id)"}}.Encode(), nil, &out)
	return out.Files, err
}

const folderName = "Catering backups"

func (s *Service) folder(ctx context.Context, access string) (string, error) {
	fs, err := s.list(ctx, access, "mimeType = 'application/vnd.google-apps.folder' and appProperties has { key='catering' and value='folder' }")
	if err != nil {
		return "", err
	}
	if len(fs) > 0 {
		return fs[0].ID, nil
	}
	var f driveFile
	err = s.api(ctx, access, "POST", "/drive/v3/files?fields=id", map[string]any{"name": folderName, "mimeType": "application/vnd.google-apps.folder",
		"appProperties": map[string]string{"catering": "folder"}}, &f)
	return f.ID, err
}

const chunk = 8 << 20 // Google wants multiples of 256 KB

func (s *Service) upload(ctx context.Context, l *Link, f *os.File, name string, size int64, full bool) error {
	secret, err := s.open(l.Token)
	if err != nil {
		return err
	}
	t, err := s.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {string(secret)}})
	if err != nil {
		return err
	}
	parent, err := s.folder(ctx, t.Access)
	if err != nil {
		return err
	}
	kind := "data"
	if full {
		kind = "full"
	}
	meta, _ := json.Marshal(map[string]any{"name": name, "parents": []string{parent}, "appProperties": map[string]string{"catering": kind}})
	req, err := http.NewRequestWithContext(ctx, "POST", s.Google.API+"/upload/drive/v3/files?uploadType=resumable&fields=id,size,md5Checksum", bytes.NewReader(meta))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+t.Access)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("X-Upload-Content-Type", "application/zip")
	r, err := web.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return driveError(r)
	}
	done, err := send(ctx, r.Header.Get("Location"), f, size)
	if err != nil {
		return err
	}
	// Only call it a backup if Google has exactly what we made.
	sum, err := md5Of(f)
	if err != nil {
		return err
	}
	if done.MD5 != sum {
		return errors.New("google drive: the uploaded copy does not match")
	}
	now := s.App.Now()
	up := map[string]any{"last_at": now, "last_error": ""}
	if full {
		up["last_full_at"] = now
	}
	if err := s.db(ctx).Model(&Link{}).Where("user_id = ?", l.UserID).Updates(up).Error; err != nil {
		return err
	}
	if l.Automatic {
		if err := s.prune(ctx, t.Access, kind); err != nil {
			slog.Warn("old backups could not be tidied", "error", err)
		}
	}
	return nil
}

func md5Of(f io.ReadSeeker) (string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := md5.New() // what Google reports; only guards against accidents
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// send uploads in pieces and continues from where Google says it got to.
func send(ctx context.Context, to string, f io.ReaderAt, size int64) (*driveFile, error) {
	var at int64
	failures := 0
	ask := false // after a failure, first ask how much arrived
	for {
		var body io.Reader
		n := min(chunk, size-at)
		header := fmt.Sprintf("bytes */%d", size)
		if !ask {
			body, header = io.NewSectionReader(f, at, n), fmt.Sprintf("bytes %d-%d/%d", at, at+n-1, size)
		} else {
			n = 0
		}
		req, err := http.NewRequestWithContext(ctx, "PUT", to, body)
		if err != nil {
			return nil, err
		}
		req.ContentLength = n
		req.Header.Set("Content-Range", header)
		r, err := web.Do(req)
		if err == nil {
			switch {
			case r.StatusCode == 200 || r.StatusCode == 201:
				var d driveFile
				err := json.NewDecoder(r.Body).Decode(&d)
				r.Body.Close()
				return &d, err
			case r.StatusCode == 308:
				var from, last int64
				next := int64(0)
				if _, e := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &last); e == nil {
					next = last + 1
				}
				r.Body.Close()
				if next > at {
					failures = 0
				} else {
					failures++
				}
				at, ask = next, false
				if failures < 5 {
					continue
				}
				return nil, errors.New("google drive: upload is not moving")
			case r.StatusCode < 500 && r.StatusCode != 429:
				err = driveError(r)
				r.Body.Close()
				return nil, err
			}
			err = fmt.Errorf("google drive: status %d", r.StatusCode)
			r.Body.Close()
		}
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err // the upload address works like a password; keep it out of the log
		}
		if failures++; failures >= 5 {
			return nil, err
		}
		ask = true
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(1<<failures) * retryUnit):
		}
	}
}

var retryUnit = time.Second

// prune bins (never erases) copies beyond the newest few.
func (s *Service) prune(ctx context.Context, access, kind string) error {
	keep := keepData
	if kind == "full" {
		keep = keepFull
	}
	fs, err := s.list(ctx, access, "appProperties has { key='catering' and value='"+kind+"' }")
	if err != nil {
		return err
	}
	for i := keep; i < len(fs); i++ {
		if err := s.api(ctx, access, "PATCH", "/drive/v3/files/"+url.PathEscape(fs[i].ID), map[string]any{"trashed": true}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) failed(ctx context.Context, l *Link, cause error) {
	ctx = context.WithoutCancel(ctx)
	if err := s.db(ctx).Model(&Link{}).Where("user_id = ?", l.UserID).Update("last_error", say(cause)).Error; err != nil {
		slog.Error("backup status could not be saved", "error", err)
	}
}

// ── Automatic backups ───────────────────────────────────────────────────────

// RunAutomatic is called hourly: data and invoices every day, and everything
// including photos once a week, to each connected person's own Drive.
func (s *Service) RunAutomatic(ctx context.Context) {
	s.expire()
	if !s.Google.ready() {
		return
	}
	var ls []Link
	if err := s.db(ctx).Where("automatic").Find(&ls).Error; err != nil {
		slog.Error("automatic backup", "error", err)
		return
	}
	now := s.App.Now()
	older := func(t *time.Time, d time.Duration) bool { return t == nil || now.Sub(*t) >= d }
	for _, l := range ls {
		// A failure is tried again after 6 hours, not every hour.
		if !older(l.LastAt, 23*time.Hour) || !older(l.LastAttemptAt, 6*time.Hour) {
			continue
		}
		// Access is checked now, not when Drive was connected.
		a, err := s.App.LoadActor(s.db(ctx), l.UserID)
		if err != nil || s.App.CanBackup(a) != nil {
			continue
		}
		j, err := s.begin(l.UserID, "drive")
		if err != nil {
			return // one is running; next hour will do
		}
		if err := s.db(ctx).Model(&Link{}).Where("user_id = ?", l.UserID).Update("last_attempt_at", now).Error; err != nil {
			s.set(j, func() { j.State = "failed" })
			return
		}
		run, cancel := context.WithTimeout(ctx, maxTime)
		err = s.run(run, j, a, &l, older(l.LastFullAt, 7*24*time.Hour-time.Hour))
		cancel()
		if err != nil {
			key := "drive-failed:" + now.Format("2006-01-02")
			if err := s.App.Tell(ctx, models.Notification{UserID: l.UserID, Type: "backup_failed", Title: "Google Drive backup failed", Body: say(err), DedupeKey: &key}); err != nil {
				slog.Error("automatic backup", "error", err)
			}
		}
	}
}

package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"cateringapp/internal/models"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type Session struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         Me     `json:"user"`
}

type Me struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	Role        string    `json:"role"`
	RoleKey     string    `json:"role_key"`
	Permissions []string  `json:"permissions"`
}

func (a *Actor) Me() Me {
	return Me{a.User.ID, a.User.Name, a.User.Email, a.User.Phone, a.Role.Name, a.Role.Key, a.Permissions()}
}

// throttle slows password guessing: 8 failures per key per 15 minutes.
type throttle struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

var logins = throttle{hits: map[string][]time.Time{}}

func (t *throttle) blocked(key string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	keep := t.hits[key][:0]
	for _, h := range t.hits[key] {
		if now.Sub(h) < 15*time.Minute {
			keep = append(keep, h)
		}
	}
	if len(keep) == 0 {
		delete(t.hits, key)
		return false
	}
	t.hits[key] = keep
	return len(keep) >= 8
}
func (t *throttle) fail(key string, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.hits) > 10000 { // bound memory under attack
		t.hits = map[string][]time.Time{}
	}
	t.hits[key] = append(t.hits[key], now)
}
func (t *throttle) clear(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.hits, key)
}

// Compared against when the email is unknown, so timing does not reveal it.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("no such user"), bcrypt.DefaultCost)

func (s *App) Login(ctx context.Context, email, password, ip string) (*Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	key := email + "|" + ip
	if logins.blocked(key, s.Now()) {
		return nil, &Error{429, "too_many_attempts", "Too many attempts. Try again in 15 minutes."}
	}
	var u models.User
	err := s.db(ctx).Where("lower(email) = ?", email).First(&u).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	hash := []byte(u.PasswordHash)
	if err != nil {
		hash = dummyHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || err != nil || !u.IsActive {
		logins.fail(key, s.Now())
		return nil, Unauthorized("Wrong email or password")
	}
	logins.clear(key)
	return s.newSession(s.db(ctx), u.ID, uuid.New())
}

func (s *App) newSession(tx *gorm.DB, userID, family uuid.UUID) (*Session, error) {
	actor, err := s.LoadActor(tx, userID)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: userID.String(), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(s.Cfg.AccessTTL)),
	}).SignedString([]byte(s.Cfg.JWTSecret))
	if err != nil {
		return nil, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	refresh := hex.EncodeToString(raw)
	err = tx.Create(&models.RefreshToken{UserID: userID, FamilyID: family, TokenHash: hashToken(refresh),
		ExpiresAt: now.Add(s.Cfg.RefreshTTL), CreatedAt: now}).Error
	return &Session{access, refresh, actor.Me()}, err
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// Refresh swaps a refresh token for a new pair. Re-using an old token means it
// may have been stolen, so the whole login is revoked.
func (s *App) Refresh(ctx context.Context, token string) (*Session, error) {
	var out *Session
	expired := false
	err := s.tx(ctx, func(tx *gorm.DB) error {
		var t models.RefreshToken
		if err := forUpdate(tx).Where("token_hash = ?", hashToken(token)).First(&t).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return Unauthorized("Please sign in again")
			}
			return err
		}
		now := s.Now()
		if t.RevokedAt != nil || now.After(t.ExpiresAt) {
			expired = true // commit the revocation, then report failure
			// A lost response on a flaky phone connection also replays a token;
			// allow a short grace before treating it as theft.
			if t.RevokedAt != nil && now.Sub(*t.RevokedAt) < 30*time.Second {
				return nil
			}
			return tx.Model(&models.RefreshToken{}).Where("family_id = ? AND revoked_at IS NULL", t.FamilyID).
				Update("revoked_at", now).Error
		}
		if err := tx.Model(&t).Update("revoked_at", now).Error; err != nil {
			return err
		}
		var err error
		out, err = s.newSession(tx, t.UserID, t.FamilyID)
		return err
	})
	if err == nil && expired {
		return nil, Unauthorized("Please sign in again")
	}
	return out, err
}

func (s *App) Logout(ctx context.Context, token string) error {
	return s.db(ctx).Exec(`UPDATE refresh_tokens SET revoked_at = ? WHERE revoked_at IS NULL AND family_id =
		(SELECT family_id FROM refresh_tokens WHERE token_hash = ?)`, s.Now(), hashToken(token)).Error
}

// Authenticate checks an access token and loads its user fresh, so disabling an
// account or changing a role takes effect on the very next request.
func (s *App) Authenticate(ctx context.Context, token string) (*Actor, error) {
	var c jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return []byte(s.Cfg.JWTSecret), nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithTimeFunc(s.Now))
	if err != nil {
		return nil, Unauthorized("Please sign in again")
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return nil, Unauthorized("Please sign in again")
	}
	return s.LoadActor(s.db(ctx), id)
}

func (s *App) LoadActor(tx *gorm.DB, id uuid.UUID) (*Actor, error) {
	var u models.User
	if err := tx.Preload("Role").First(&u, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, Unauthorized("Please sign in again")
		}
		return nil, err
	}
	if !u.IsActive {
		return nil, Unauthorized("This account has been deactivated")
	}
	role := *u.Role
	u.Role = nil
	perms, err := rolePermissions(tx, role)
	if err != nil {
		return nil, err
	}
	role.Permissions = perms
	a := &Actor{User: u, Role: role, perms: map[string]bool{}}
	for _, p := range perms {
		a.perms[p] = true
	}
	return a, nil
}

func rolePermissions(tx *gorm.DB, r models.Role) ([]string, error) {
	perms := []string{}
	q := tx.Model(&models.Permission{}).Order("sort")
	if !r.IsOwner { // owners hold everything, including permissions added later
		q = q.Where("key IN (SELECT permission_key FROM role_permissions WHERE role_id = ?)", r.ID)
	}
	err := q.Pluck("key", &perms).Error
	return perms, err
}

func hashPassword(p string) (string, error) {
	if len(p) < 8 {
		return "", Invalid("Password must be at least 8 characters")
	}
	if len(p) > 72 {
		return "", Invalid("Password must be at most 72 characters")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(h), err
}

func (s *App) ChangePassword(ctx context.Context, a *Actor, current, next string) error {
	if bcrypt.CompareHashAndPassword([]byte(a.User.PasswordHash), []byte(current)) != nil {
		return Invalid("Current password is wrong")
	}
	h, err := hashPassword(next)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).Where("id = ?", a.ID()).Update("password_hash", h).Error; err != nil {
			return err
		}
		if err := s.revokeSessions(tx, a.ID()); err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: "password_changed", Type: "user", ID: a.ID(), Summary: "Changed their password"})
	})
}

func (s *App) revokeSessions(tx *gorm.DB, userID uuid.UUID) error {
	return tx.Model(&models.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", s.Now()).Error
}

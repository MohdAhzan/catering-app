package app

import (
	"context"
	"net/mail"
	"slices"
	"strings"

	"cateringapp/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UserInput struct {
	Name     string    `json:"name" binding:"required,max=120"`
	Email    string    `json:"email" binding:"required,max=200"`
	Phone    string    `json:"phone" binding:"max=40"`
	RoleID   uuid.UUID `json:"role_id" binding:"required"`
	Password string    `json:"password"` // required on create; optional reset on update
	IsActive *bool     `json:"is_active"`
}

func (in *UserInput) clean() error {
	in.Name, in.Email = strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Email))
	if in.Name == "" {
		return Invalid("Name is required")
	}
	if m, err := mail.ParseAddress(in.Email); err != nil || m.Address != in.Email {
		return Invalid("Enter a valid email address")
	}
	return nil
}

func (s *App) Users(ctx context.Context, a *Actor) ([]models.User, error) {
	if err := a.Require("users.view"); err != nil {
		return nil, err
	}
	out := []models.User{}
	return out, s.db(ctx).Preload("Role").Order("is_active DESC, lower(name)").Find(&out).Error
}

// Assignable lists people an event can be given to: names only.
func (s *App) Assignable(ctx context.Context, a *Actor) ([]map[string]any, error) {
	if err := a.Require("events.assign"); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	return out, s.db(ctx).Raw(`
		SELECT u.id, u.name, r.name AS role, (
			SELECT count(*) FROM event_assignments ea JOIN events e ON e.id = ea.event_id
			WHERE ea.user_id = u.id AND ea.unassigned_at IS NULL AND e.deleted_at IS NULL
			  AND e.status NOT IN ('completed','cancelled')) AS open_events
		FROM users u JOIN roles r ON r.id = u.role_id WHERE u.is_active ORDER BY lower(u.name)`).Scan(&out).Error
}

// grantable stops anyone handing out, or editing someone who has, more power
// than they hold themselves.
func (s *App) grantable(tx *gorm.DB, a *Actor, roleID uuid.UUID) (models.Role, error) {
	var r models.Role
	if err := tx.First(&r, "id = ?", roleID).Error; err != nil {
		return r, orNotFound(err, "Role")
	}
	if a == nil {
		return r, nil
	}
	if r.IsOwner && !a.Role.IsOwner {
		return r, forbidden()
	}
	perms, err := rolePermissions(tx, r)
	if err != nil {
		return r, err
	}
	for _, p := range perms {
		if !a.Can(p) && p != "events.view_assigned" && p != "events.update_assigned" {
			return r, &Error{403, "forbidden", "That role has permissions you don't have yourself"}
		}
	}
	return r, nil
}

// CreateUser with a nil actor is the command-line bootstrap of the first partner.
func (s *App) CreateUser(ctx context.Context, a *Actor, in UserInput) (*models.User, error) {
	if a != nil {
		if err := a.Require("users.create"); err != nil {
			return nil, err
		}
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	u := models.User{Name: in.Name, Email: in.Email, Phone: in.Phone, PasswordHash: hash, RoleID: in.RoleID, IsActive: true}
	err = s.tx(ctx, func(tx *gorm.DB) error {
		r, err := s.grantable(tx, a, in.RoleID)
		if err != nil {
			return err
		}
		if err := tx.Create(&u).Error; err != nil {
			return orDuplicate(err, "Someone already uses that email")
		}
		u.Role = &r
		return audit(tx, a, Entry{Action: "create", Type: "user", ID: u.ID, Summary: "Added " + u.Name + " as " + r.Name, After: u})
	})
	return &u, err
}

func (s *App) UpdateUser(ctx context.Context, a *Actor, id uuid.UUID, in UserInput) (*models.User, error) {
	if err := a.Require("users.update"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	var u models.User
	err := s.tx(ctx, func(tx *gorm.DB) error {
		// Serialises the last-partner check below.
		if err := tx.Exec(`SELECT id FROM roles WHERE is_owner FOR UPDATE`).Error; err != nil {
			return err
		}
		if err := forUpdate(tx).First(&u, "id = ?", id).Error; err != nil {
			return orNotFound(err, "User")
		}
		before := u
		oldRole, err := s.grantable(tx, a, u.RoleID)
		if err != nil {
			return err
		}
		newRole, err := s.grantable(tx, a, in.RoleID)
		if err != nil {
			return err
		}
		if id == a.ID() && in.RoleID != u.RoleID {
			return Invalid("You can't change your own role")
		}
		u.Name, u.Email, u.Phone, u.RoleID = in.Name, in.Email, in.Phone, in.RoleID
		if in.IsActive != nil && *in.IsActive != u.IsActive {
			if err := a.Require("users.delete"); err != nil {
				return err
			}
			if id == a.ID() {
				return Invalid("You can't deactivate yourself")
			}
			u.IsActive = *in.IsActive
		}
		if in.Password != "" {
			if u.PasswordHash, err = hashPassword(in.Password); err != nil {
				return err
			}
		}
		if err := tx.Omit("Role").Save(&u).Error; err != nil {
			return orDuplicate(err, "Someone already uses that email")
		}
		if oldRole.IsOwner {
			var n int64
			if err := tx.Model(&models.User{}).Where("is_active AND role_id IN (SELECT id FROM roles WHERE is_owner)").Count(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				return Invalid("There must always be at least one active partner")
			}
		}
		if !u.IsActive || in.Password != "" {
			if err := s.revokeSessions(tx, u.ID); err != nil {
				return err
			}
		}
		u.Role = &newRole
		return audit(tx, a, Entry{Action: "update", Type: "user", ID: u.ID, Summary: "Updated " + u.Name, Before: before, After: u,
			Meta: map[string]any{"password_reset": in.Password != ""}})
	})
	return &u, err
}

// ── Roles ───────────────────────────────────────────────────────────────────

type RoleList struct {
	Roles       []models.Role       `json:"roles"`
	Permissions []models.Permission `json:"permissions"`
}

func (s *App) Roles(ctx context.Context, a *Actor) (*RoleList, error) {
	if !a.Can("users.view") && !a.Can("roles.manage") {
		return nil, forbidden()
	}
	db := s.db(ctx)
	var out RoleList
	if err := db.Order("is_owner DESC, is_system DESC, created_at, name").Find(&out.Roles).Error; err != nil {
		return nil, err
	}
	for i := range out.Roles {
		p, err := rolePermissions(db, out.Roles[i])
		if err != nil {
			return nil, err
		}
		out.Roles[i].Permissions = p
	}
	return &out, db.Order("sort").Find(&out.Permissions).Error
}

type RoleInput struct {
	Name        string   `json:"name" binding:"required,max=60"`
	Description string   `json:"description" binding:"max=200"`
	Permissions []string `json:"permissions"`
}

// SaveRole creates a role when id is nil.
func (s *App) SaveRole(ctx context.Context, a *Actor, id *uuid.UUID, in RoleInput) (*models.Role, error) {
	if err := a.Require("roles.manage"); err != nil {
		return nil, err
	}
	var r models.Role
	err := s.tx(ctx, func(tx *gorm.DB) error {
		action, before := "create", any(nil)
		if id != nil {
			if err := forUpdate(tx).First(&r, "id = ?", *id).Error; err != nil {
				return orNotFound(err, "Role")
			}
			if r.IsOwner {
				return Invalid("The partner role always has every permission")
			}
			if r.ID == a.Role.ID {
				return Invalid("You can't change the permissions of your own role")
			}
			old, err := rolePermissions(tx, r)
			if err != nil {
				return err
			}
			b := r
			b.Permissions = old
			action, before = "update", b
		}
		var known []string
		if err := tx.Model(&models.Permission{}).Order("sort").Pluck("key", &known).Error; err != nil {
			return err
		}
		perms := []string{}
		for _, k := range known {
			if slices.Contains(in.Permissions, k) {
				if !a.Can(k) {
					return &Error{403, "forbidden", "You can only grant permissions you have yourself"}
				}
				perms = append(perms, k)
			}
		}
		r.Name, r.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
		if id == nil {
			r.Key = "custom_" + uuid.NewString()[:8]
		}
		if err := tx.Save(&r).Error; err != nil {
			return err
		}
		if err := tx.Exec(`DELETE FROM role_permissions WHERE role_id = ?`, r.ID).Error; err != nil {
			return err
		}
		for _, k := range perms {
			if err := tx.Exec(`INSERT INTO role_permissions VALUES (?, ?)`, r.ID, k).Error; err != nil {
				return err
			}
		}
		r.Permissions = perms
		return audit(tx, a, Entry{Action: action, Type: "role", ID: r.ID, Summary: "Set permissions for " + r.Name, Before: before, After: r})
	})
	return &r, err
}

// ── Settings ────────────────────────────────────────────────────────────────

func (s *App) Settings(ctx context.Context) (*models.BusinessSettings, error) {
	var st models.BusinessSettings
	return &st, s.db(ctx).First(&st, 1).Error
}

func (s *App) SaveSettings(ctx context.Context, a *Actor, in models.BusinessSettings) (*models.BusinessSettings, error) {
	if err := a.Require("settings.manage"); err != nil {
		return nil, err
	}
	if in.Timezone == "Local" {
		return nil, Invalid("Unknown timezone")
	}
	if _, err := timeLocation(in.Timezone); err != nil {
		return nil, Invalid("Unknown timezone")
	}
	in.ID = 1
	err := s.tx(ctx, func(tx *gorm.DB) error {
		var before models.BusinessSettings
		if err := forUpdate(tx).First(&before, 1).Error; err != nil {
			return err
		}
		in.GSTEnabled, in.GSTRate, in.GSTInclusive, in.GSTSAC = before.GSTEnabled, before.GSTRate, before.GSTInclusive, before.GSTSAC
		if in.InvoiceLayout == "" {
			in.InvoiceLayout = before.InvoiceLayout
		}
		if in.PaymentDetails == nil {
			in.PaymentDetails = before.PaymentDetails
		}
		if in.Signatory == nil {
			in.Signatory = before.Signatory
		}
		if err := oneOf("Invoice layout", in.InvoiceLayout, InvoiceLayouts...); err != nil {
			return err
		}
		if err := gstReady(in); err != nil {
			return err
		}
		if err := tx.Save(&in).Error; err != nil {
			return err
		}
		return audit(tx, a, Entry{Action: "update", Type: "settings", ID: "1", Summary: "Changed business settings", Before: before, After: in})
	})
	return &in, err
}

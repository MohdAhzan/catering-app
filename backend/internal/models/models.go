// Package models maps the database tables.
package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Base struct {
	ID uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
}

type Permission struct {
	Key         string `gorm:"primaryKey" json:"key"`
	Grp         string `json:"group"`
	Description string `json:"description"`
	Sort        int    `json:"-"`
}

type Role struct {
	Base
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"is_system"`
	IsOwner     bool      `json:"is_owner"`
	CreatedAt   time.Time `json:"-"`
	UpdatedAt   time.Time `json:"-"`
	Permissions []string  `gorm:"-" json:"permissions"`
}

type User struct {
	Base
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	PasswordHash string    `json:"-"`
	RoleID       uuid.UUID `json:"role_id"`
	Role         *Role     `json:"role,omitempty"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type RefreshToken struct {
	Base
	UserID    uuid.UUID
	FamilyID  uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

type BusinessSettings struct {
	ID            int       `gorm:"primaryKey" json:"-"`
	BusinessName  string    `json:"business_name" binding:"required,max=120"`
	Address       string    `json:"address" binding:"max=500"`
	Phone         string    `json:"phone" binding:"max=40"`
	Email         string    `json:"email" binding:"max=200"`
	TaxID         string    `json:"tax_id" binding:"max=40"`
	Timezone      string    `json:"timezone" binding:"required"`
	WeekStartsOn  int       `json:"week_starts_on" binding:"min=0,max=6"`
	InvoicePrefix string    `json:"invoice_prefix" binding:"required,alphanum,max=8"`
	PaymentTerms  string    `json:"payment_terms" binding:"max=1000"`
	InvoiceFooter string    `json:"invoice_footer" binding:"max=300"`
	UpdatedAt     time.Time `json:"updated_at"`
	// Changed only through the GST settings, never by saving the fields above.
	GSTEnabled   bool            `json:"gst_enabled"`
	GSTRate      decimal.Decimal `json:"gst_rate"`
	GSTInclusive bool            `json:"gst_inclusive"`
	GSTSAC       string          `gorm:"column:gst_sac" json:"gst_sac"`
	// Absent when saving = leave as it is; older apps don't send these.
	InvoiceLayout  string  `json:"invoice_layout"`
	PaymentDetails *string `json:"payment_details" binding:"omitempty,max=500"`
	Signatory      *string `json:"signatory" binding:"omitempty,max=120"`
}

type Reminder struct {
	Base
	UserID    uuid.UUID  `json:"-"`
	EventID   *uuid.UUID `json:"event_id"`
	Title     string     `json:"title"`
	Note      string     `json:"note"`
	RemindAt  time.Time  `json:"remind_at"`
	DoneAt    *time.Time `json:"done_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type ReminderSettings struct {
	UserID     uuid.UUID `gorm:"primaryKey" json:"-"`
	AtTime     string    `json:"at_time"`
	WeekBefore bool      `json:"week_before"`
	DayBefore  bool      `json:"day_before"`
	SameDay    bool      `json:"same_day"`
	Payments   bool      `json:"payments"`
	Completion bool      `json:"completion"`
	Bills      bool      `json:"bills"`
}

type Customer struct {
	Base
	Name      string         `json:"name"`
	Phone     string         `json:"phone"`
	Email     string         `json:"email"`
	Address   string         `json:"address"`
	Notes     string         `json:"notes"`
	TaxID     string         `json:"tax_id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"-"`
}

type ItemCategory struct {
	Base
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
	Sort     int    `json:"sort"`
}

type Unit struct {
	Base
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
	Sort     int    `json:"sort"`
}

type ExpenseCategory struct {
	Base
	Name        string `json:"name"`
	Scope       string `json:"scope"`
	ReportGroup string `json:"report_group"`
	IsActive    bool   `json:"is_active"`
	Sort        int    `json:"sort"`
}

type CatalogItem struct {
	Base
	Name         string           `json:"name"`
	CategoryID   uuid.UUID        `json:"category_id"`
	Category     *ItemCategory    `json:"category,omitempty"`
	UnitID       uuid.UUID        `json:"unit_id"`
	Unit         *Unit            `json:"unit,omitempty"`
	Description  string           `json:"description"`
	SellingPrice decimal.Decimal  `json:"selling_price"`
	CostPrice    *decimal.Decimal `json:"cost_price"`
	IsActive     bool             `json:"is_active"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
}

type Event struct {
	Base
	Name              string           `json:"name"`
	CustomerID        uuid.UUID        `json:"customer_id"`
	Customer          *Customer        `json:"-"`
	EventDate         Date             `json:"event_date"`
	EventTime         string           `json:"event_time"`
	Location          string           `json:"location"`
	EventType         string           `json:"event_type"`
	Guests            int              `json:"guests"`
	Description       string           `json:"description"`
	Notes             string           `json:"notes"`
	AdminID           *uuid.UUID       `json:"admin_id"`
	AgreedAmount      *decimal.Decimal `json:"agreed_amount"`
	Discount          decimal.Decimal  `json:"discount"`
	AdditionalCharges decimal.Decimal  `json:"additional_charges"`
	CancellationFee   decimal.Decimal  `json:"cancellation_fee"`
	GSTRate           *decimal.Decimal `json:"gst_rate"`
	GSTInclusive      bool             `json:"gst_inclusive"`
	GSTState          string           `json:"gst_state"`
	GSTInterstate     bool             `json:"gst_interstate"`
	Status            string           `json:"status"`
	Version           int              `json:"version"`
	CreatedBy         uuid.UUID        `json:"created_by"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	DeletedAt         gorm.DeletedAt   `json:"-"`
}

type EventAssignment struct {
	Base
	EventID      uuid.UUID
	UserID       uuid.UUID
	AssignedBy   uuid.UUID
	AssignedAt   time.Time `gorm:"default:now()"`
	UnassignedAt *time.Time
	UnassignedBy *uuid.UUID
	Reason       string
}

type EventItem struct {
	Base
	EventID       uuid.UUID       `json:"event_id"`
	CatalogItemID uuid.UUID       `json:"catalog_item_id"`
	Name          string          `json:"name"`
	Unit          string          `json:"unit"`
	CatalogPrice  decimal.Decimal `json:"catalog_price"`
	Quantity      decimal.Decimal `json:"quantity"`
	UnitPrice     decimal.Decimal `json:"unit_price"`
	Total         decimal.Decimal `json:"total"`
	Notes         string          `json:"notes"`
	CreatedBy     uuid.UUID       `json:"created_by"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type RecurringExpense struct {
	Base
	CategoryID  uuid.UUID        `json:"category_id"`
	Category    *ExpenseCategory `json:"category,omitempty"`
	Title       string           `json:"title"`
	Amount      decimal.Decimal  `json:"amount"`
	Frequency   string           `json:"frequency"`
	StartDate   Date             `json:"start_date"`
	Occurrences int              `json:"occurrences"`
	NextDue     Date             `json:"next_due"`
	IsActive    bool             `json:"is_active"`
	Notes       string           `json:"notes"`
	CreatedBy   uuid.UUID        `json:"created_by"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

type Expense struct {
	Base
	EventID       *uuid.UUID       `json:"event_id"`
	CategoryID    uuid.UUID        `json:"category_id"`
	Category      *ExpenseCategory `json:"category,omitempty"`
	Title         string           `json:"title"`
	Description   string           `json:"description"`
	Amount        decimal.Decimal  `json:"amount"`
	Quantity      *decimal.Decimal `json:"quantity"`
	ExpenseDate   Date             `json:"expense_date"`
	PaidDate      *Date            `json:"paid_date"`
	PaymentMethod string           `json:"payment_method"`
	PaidBy        string           `json:"paid_by"`
	Notes         string           `json:"notes"`
	RecurringID   *uuid.UUID       `json:"recurring_id"`
	ClientKey     *uuid.UUID       `json:"-"`
	RecordedBy    uuid.UUID        `json:"recorded_by"`
	Recorder      *User            `gorm:"foreignKey:RecordedBy" json:"-"`
	RecordedName  string           `gorm:"-" json:"recorded_by_name"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
	DeletedAt     gorm.DeletedAt   `json:"-"`
	Attachments   []Attachment     `gorm:"-" json:"attachments"`
}

type Payment struct {
	Base
	EventID     uuid.UUID       `json:"event_id"`
	Kind        string          `json:"kind"`
	Amount      decimal.Decimal `json:"amount"`
	Signed      decimal.Decimal `json:"signed"`
	PaymentDate Date            `json:"payment_date"`
	Method      string          `json:"method"`
	Reference   string          `json:"reference"`
	Notes       string          `json:"notes"`
	ReversesID  *uuid.UUID      `json:"reverses_id"`
	ClientKey   *uuid.UUID      `json:"-"`
	ReceivedBy  uuid.UUID       `json:"received_by"`
	CreatedAt   time.Time       `json:"created_at"`
}

type Invoice struct {
	Base
	EventID         uuid.UUID       `json:"event_id"`
	Number          string          `json:"number"`
	Status          string          `json:"status"`
	CurrentRevision int             `json:"current_revision"`
	Total           decimal.Decimal `json:"total"`
	CancelReason    string          `json:"cancel_reason"`
	IssuedAt        *time.Time      `json:"issued_at"`
	CreatedBy       uuid.UUID       `json:"created_by"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type InvoiceRevision struct {
	Base
	InvoiceID uuid.UUID       `json:"invoice_id"`
	EventID   uuid.UUID       `json:"event_id"`
	Revision  int             `json:"revision"`
	Status    string          `json:"status"`
	Total     decimal.Decimal `json:"total"`
	Snapshot  JSON            `json:"snapshot"`
	Changes   JSON            `json:"changes"`
	Reason    string          `json:"reason"`
	UserID    uuid.UUID       `json:"user_id"`
	UserName  string          `json:"user_name"`
	UserRole  string          `json:"user_role"`
	CreatedAt time.Time       `json:"created_at"`
}

type AuditLog struct {
	ID         int64      `gorm:"primaryKey" json:"id"`
	UserID     *uuid.UUID `json:"user_id"`
	UserName   string     `json:"user_name"`
	UserRole   string     `json:"user_role"`
	Action     string     `json:"action"`
	EntityType string     `json:"entity_type"`
	EntityID   string     `json:"entity_id"`
	EventID    *uuid.UUID `json:"event_id"`
	Summary    string     `json:"summary"`
	Before     JSON       `json:"before"`
	After      JSON       `json:"after"`
	Reason     string     `json:"reason"`
	Metadata   JSON       `json:"metadata"`
	CreatedAt  time.Time  `json:"created_at"`
}

type Notification struct {
	Base
	UserID    uuid.UUID  `json:"-"`
	Type      string     `json:"type"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	EventID   *uuid.UUID `json:"event_id"`
	DedupeKey *string    `json:"-"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type Attachment struct {
	Base
	EntityType  string         `json:"entity_type"`
	EntityID    uuid.UUID      `json:"entity_id"`
	EventID     *uuid.UUID     `json:"event_id"`
	Filename    string         `json:"filename"`
	ContentType string         `json:"content_type"`
	Size        int64          `json:"size"`
	StorageKey  string         `json:"-"`
	UploadedBy  uuid.UUID      `json:"uploaded_by"`
	CreatedAt   time.Time      `json:"created_at"`
	DeletedAt   gorm.DeletedAt `json:"-"`
}

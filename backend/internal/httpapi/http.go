// Package httpapi is the thin HTTP layer: parse, call a service, reply.
package httpapi

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"cateringapp/internal/app"
	"cateringapp/internal/backup"
	"cateringapp/internal/models"
	"cateringapp/internal/pdf"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func fail(c *gin.Context, err error) {
	var e *app.Error
	if !errors.As(err, &e) {
		// Details go to the log only; users get a reference they can quote.
		ref := uuid.NewString()[:8]
		slog.Error("request failed", "ref", ref, "method", c.Request.Method, "path", c.FullPath(), "error", err)
		e = &app.Error{Status: 500, Code: "internal", Message: "Something went wrong (ref " + ref + ")"}
	}
	c.AbortWithStatusJSON(e.Status, gin.H{"error": gin.H{"code": e.Code, "message": e.Message}})
}

func badInput(err error) error {
	var v validator.ValidationErrors
	var big *http.MaxBytesError
	switch {
	case errors.As(err, &big):
		return &app.Error{Status: 413, Code: "too_large", Message: "That is too large"}
	case errors.As(err, &v):
		f := strings.ReplaceAll(v[0].Field(), "_", " ")
		switch v[0].Tag() {
		case "required":
			return app.Invalid(f + " is required")
		case "max":
			return app.Invalid(f + " is too long or too large")
		}
		return app.Invalid(f + " is not valid")
	}
	return app.Invalid("Some of that information isn't in the right format")
}

type handler func(c *gin.Context, a *app.Actor) (any, error)

func wrap(h handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		out, err := h(c, c.MustGet("actor").(*app.Actor))
		switch {
		case err != nil:
			fail(c, err)
		case c.Writer.Written():
		case out == nil:
			c.Status(http.StatusNoContent)
		default:
			c.JSON(http.StatusOK, out)
		}
	}
}

func body[T any](c *gin.Context) (T, error) {
	var v T
	if err := c.ShouldBindJSON(&v); err != nil {
		return v, badInput(err)
	}
	return v, nil
}

func query[T any](c *gin.Context) (T, error) {
	var v T
	if err := c.ShouldBindQuery(&v); err != nil {
		return v, badInput(err)
	}
	return v, nil
}

func pathID(c *gin.Context, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		return id, app.NotFound("Record")
	}
	return id, nil
}

// The four shapes almost every route has.

func withQuery[Q any](f func(*gin.Context, *app.Actor, Q) (any, error)) handler {
	return func(c *gin.Context, a *app.Actor) (any, error) {
		q, err := query[Q](c)
		if err != nil {
			return nil, err
		}
		return f(c, a, q)
	}
}

func withBody[B any](f func(*gin.Context, *app.Actor, B) (any, error)) handler {
	return func(c *gin.Context, a *app.Actor) (any, error) {
		b, err := body[B](c)
		if err != nil {
			return nil, err
		}
		return f(c, a, b)
	}
}

func withID(f func(*gin.Context, *app.Actor, uuid.UUID) (any, error)) handler {
	return func(c *gin.Context, a *app.Actor) (any, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return nil, err
		}
		return f(c, a, id)
	}
}

func withIDBody[B any](f func(*gin.Context, *app.Actor, uuid.UUID, B) (any, error)) handler {
	return withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		b, err := body[B](c)
		if err != nil {
			return nil, err
		}
		return f(c, a, id, b)
	})
}

type reasonBody struct {
	Reason string `json:"reason" binding:"max=500"`
}

func init() { // the validator is global to gin, so set it up once
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		v.RegisterTagNameFunc(jsonName)
	}
}

func New(s *app.App, b *backup.Service) *gin.Engine {
	if s.Cfg.Env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	if err := r.SetTrustedProxies(s.Cfg.TrustedProxies); err != nil {
		slog.Error("TRUSTED_PROXIES is not valid; ignoring it", "err", err)
		_ = r.SetTrustedProxies(nil)
	}
	r.Use(requestLog, gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, p any) { fail(c, fmt.Errorf("panic: %v", p)) }), cors(s.Cfg.CORSOrigins), func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, app.MaxUpload+1<<20)
	})
	r.NoRoute(func(c *gin.Context) { fail(c, app.NotFound("Page")) })

	// Is the process up? Pinged every few minutes to keep the host awake, so it
	// must never touch the database: that would stop a serverless one sleeping
	// and use up its monthly allowance.
	health := func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) }
	// Can it serve requests? Wakes a sleeping database, so check it sparingly.
	ready := func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		d, err := s.DB.DB()
		if err == nil {
			err = d.PingContext(ctx)
		}
		if err != nil {
			slog.Error("not ready", "error", err)
			c.JSON(503, gin.H{"status": "database unavailable"})
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	}
	// Some uptime monitors send HEAD.
	for _, m := range []string{http.MethodGet, http.MethodHead} {
		r.Handle(m, "/health", health)
		r.Handle(m, "/ready", ready)
	}

	v1 := r.Group("/api/v1")
	public(v1, s)
	private(v1.Group("", authenticate(s)), s)
	backups(v1, v1.Group("", authenticate(s)), b)
	return r
}

func public(g *gin.RouterGroup, s *app.App) {
	type token struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	g.POST("/auth/login", func(c *gin.Context) {
		b, err := body[struct {
			Email    string `json:"email" binding:"required"`
			Password string `json:"password" binding:"required"`
		}](c)
		if err == nil {
			var out *app.Session
			if out, err = s.Login(c.Request.Context(), b.Email, b.Password, c.ClientIP()); err == nil {
				c.JSON(200, out)
				return
			}
		}
		fail(c, err)
	})
	g.POST("/auth/refresh", func(c *gin.Context) {
		b, err := body[token](c)
		if err == nil {
			var out *app.Session
			if out, err = s.Refresh(c.Request.Context(), b.RefreshToken); err == nil {
				c.JSON(200, out)
				return
			}
		}
		fail(c, err)
	})
	g.POST("/auth/logout", func(c *gin.Context) {
		b, err := body[token](c)
		if err == nil {
			err = s.Logout(c.Request.Context(), b.RefreshToken)
		}
		if err != nil {
			fail(c, err)
			return
		}
		c.Status(204)
	})
}

func private(g *gin.RouterGroup, s *app.App) {
	get := func(p string, h handler) { g.GET(p, wrap(h)) }
	post := func(p string, h handler) { g.POST(p, wrap(h)) }
	put := func(p string, h handler) { g.PUT(p, wrap(h)) }
	del := func(p string, h handler) { g.DELETE(p, wrap(h)) }

	// Me
	get("/me", func(c *gin.Context, a *app.Actor) (any, error) { return a.Me(), nil })
	post("/me/password", withBody(func(c *gin.Context, a *app.Actor, b struct {
		Current string `json:"current" binding:"required"`
		New     string `json:"new" binding:"required"`
	}) (any, error) {
		return nil, s.ChangePassword(c.Request.Context(), a, b.Current, b.New)
	}))
	get("/lookups", func(c *gin.Context, a *app.Actor) (any, error) { return s.Lookups(c.Request.Context()) })
	get("/notifications", withQuery(func(c *gin.Context, a *app.Actor, q app.Page) (any, error) {
		return s.Notifications(c.Request.Context(), a, q)
	}))
	post("/notifications/read", func(c *gin.Context, a *app.Actor) (any, error) {
		return nil, s.ReadNotifications(c.Request.Context(), a, nil)
	})
	post("/notifications/:id/read", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return nil, s.ReadNotifications(c.Request.Context(), a, &id)
	}))

	get("/reminders", func(c *gin.Context, a *app.Actor) (any, error) { return s.Reminders(c.Request.Context(), a) })
	put("/reminders/settings", withBody(func(c *gin.Context, a *app.Actor, b models.ReminderSettings) (any, error) {
		return s.SaveReminderSettings(c.Request.Context(), a, b)
	}))
	post("/reminders", withBody(func(c *gin.Context, a *app.Actor, b app.ReminderInput) (any, error) {
		return s.SaveReminder(c.Request.Context(), a, nil, b)
	}))
	put("/reminders/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.ReminderInput) (any, error) {
		return s.SaveReminder(c.Request.Context(), a, &id, b)
	}))
	del("/reminders/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return nil, s.DeleteReminder(c.Request.Context(), a, id)
	}))

	// Team
	get("/users", func(c *gin.Context, a *app.Actor) (any, error) { return s.Users(c.Request.Context(), a) })
	get("/users/assignable", func(c *gin.Context, a *app.Actor) (any, error) { return s.Assignable(c.Request.Context(), a) })
	post("/users", withBody(func(c *gin.Context, a *app.Actor, b app.UserInput) (any, error) {
		return s.CreateUser(c.Request.Context(), a, b)
	}))
	put("/users/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.UserInput) (any, error) {
		return s.UpdateUser(c.Request.Context(), a, id, b)
	}))
	get("/roles", func(c *gin.Context, a *app.Actor) (any, error) { return s.Roles(c.Request.Context(), a) })
	post("/roles", withBody(func(c *gin.Context, a *app.Actor, b app.RoleInput) (any, error) {
		return s.SaveRole(c.Request.Context(), a, nil, b)
	}))
	put("/roles/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.RoleInput) (any, error) {
		return s.SaveRole(c.Request.Context(), a, &id, b)
	}))

	// System
	get("/settings", func(c *gin.Context, a *app.Actor) (any, error) { return s.Settings(c.Request.Context()) })
	put("/settings/gst", withBody(func(c *gin.Context, a *app.Actor, b app.GSTInput) (any, error) {
		return s.SaveGST(c.Request.Context(), a, b)
	}))
	put("/settings", withBody(func(c *gin.Context, a *app.Actor, b models.BusinessSettings) (any, error) {
		return s.SaveSettings(c.Request.Context(), a, b)
	}))
	post("/settings/logo", func(c *gin.Context, a *app.Actor) (any, error) {
		h, err := c.FormFile("file")
		if err != nil {
			return nil, app.Invalid("No file was sent")
		}
		f, err := h.Open()
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return nil, s.SaveLogo(c.Request.Context(), a, f)
	})
	del("/settings/logo", func(c *gin.Context, a *app.Actor) (any, error) { return nil, s.SaveLogo(c.Request.Context(), a, nil) })
	get("/audit-logs", withQuery(func(c *gin.Context, a *app.Actor, q app.AuditFilter) (any, error) {
		return s.AuditLogs(c.Request.Context(), a, q)
	}))

	// Master data
	post("/lookups/:kind", withBody(func(c *gin.Context, a *app.Actor, b app.LookupInput) (any, error) {
		return s.SaveLookup(c.Request.Context(), a, c.Param("kind"), nil, b)
	}))
	put("/lookups/:kind/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.LookupInput) (any, error) {
		return s.SaveLookup(c.Request.Context(), a, c.Param("kind"), &id, b)
	}))
	get("/items", withQuery(func(c *gin.Context, a *app.Actor, q app.ItemFilter) (any, error) {
		return s.Items(c.Request.Context(), a, q)
	}))
	post("/items", withBody(func(c *gin.Context, a *app.Actor, b app.ItemInput) (any, error) {
		return s.SaveItem(c.Request.Context(), a, nil, b)
	}))
	post("/items/bill-book", func(c *gin.Context, a *app.Actor) (any, error) {
		n, err := s.AddBillItems(c.Request.Context(), a)
		return gin.H{"added": n}, err
	})
	put("/items/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.ItemInput) (any, error) {
		return s.SaveItem(c.Request.Context(), a, &id, b)
	}))
	get("/customers", withQuery(func(c *gin.Context, a *app.Actor, q struct {
		app.Page
		Search string `form:"search"`
	}) (any, error) {
		return s.Customers(c.Request.Context(), a, q.Search, q.Page)
	}))
	get("/customers/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return s.Customer(c.Request.Context(), a, id)
	}))
	post("/customers", withBody(func(c *gin.Context, a *app.Actor, b app.CustomerInput) (any, error) {
		return s.SaveCustomer(c.Request.Context(), a, nil, b)
	}))
	put("/customers/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.CustomerInput) (any, error) {
		return s.SaveCustomer(c.Request.Context(), a, &id, b)
	}))

	// Events
	get("/events", withQuery(func(c *gin.Context, a *app.Actor, q app.EventFilter) (any, error) {
		return s.Events(c.Request.Context(), a, q)
	}))
	post("/events", withBody(func(c *gin.Context, a *app.Actor, b app.EventInput) (any, error) {
		return s.CreateEvent(c.Request.Context(), a, b)
	}))
	get("/events/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return s.Event(c.Request.Context(), a, id)
	}))
	put("/events/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.EventInput) (any, error) {
		return s.UpdateEvent(c.Request.Context(), a, id, b)
	}))
	del("/events/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return nil, s.DeleteEvent(c.Request.Context(), a, id, c.Query("reason"))
	}))
	post("/events/:id/status", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.StatusInput) (any, error) {
		return s.SetEventStatus(c.Request.Context(), a, id, b)
	}))
	post("/events/:id/assign", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.AssignInput) (any, error) {
		return s.AssignEvent(c.Request.Context(), a, id, b)
	}))
	get("/events/:id/activity", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		q, err := query[app.Page](c)
		if err != nil {
			return nil, err
		}
		return s.EventActivity(c.Request.Context(), a, id, q)
	}))
	get("/events/:id/items", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return s.EventItems(c.Request.Context(), a, id)
	}))
	post("/events/:id/items", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b struct {
		Items []app.EventItemInput `json:"items" binding:"required"`
	}) (any, error) {
		return s.AddEventItems(c.Request.Context(), a, id, b.Items)
	}))
	put("/events/:id/items/:itemId", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.EventItemInput) (any, error) {
		item, err := pathID(c, "itemId")
		if err != nil {
			return nil, err
		}
		return s.ChangeEventItem(c.Request.Context(), a, id, item, &b)
	}))
	del("/events/:id/items/:itemId", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		item, err := pathID(c, "itemId")
		if err == nil {
			_, err = s.ChangeEventItem(c.Request.Context(), a, id, item, nil)
		}
		return nil, err
	}))

	// Money
	get("/events/:id/payments", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return s.Payments(c.Request.Context(), a, id)
	}))
	post("/events/:id/payments", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.PaymentInput) (any, error) {
		return s.RecordPayment(c.Request.Context(), a, id, b)
	}))
	post("/events/:id/payments/:paymentId/correct", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.CorrectionInput) (any, error) {
		p, err := pathID(c, "paymentId")
		if err != nil {
			return nil, err
		}
		return s.CorrectPayment(c.Request.Context(), a, id, p, b)
	}))
	get("/expenses", withQuery(func(c *gin.Context, a *app.Actor, q app.ExpenseFilter) (any, error) {
		return s.Expenses(c.Request.Context(), a, q)
	}))
	post("/expenses", withBody(func(c *gin.Context, a *app.Actor, b app.ExpenseInput) (any, error) {
		return s.CreateExpense(c.Request.Context(), a, b)
	}))
	get("/expenses/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return s.Expense(c.Request.Context(), a, id)
	}))
	put("/expenses/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.ExpenseInput) (any, error) {
		return s.UpdateExpense(c.Request.Context(), a, id, b)
	}))
	del("/expenses/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return nil, s.DeleteExpense(c.Request.Context(), a, id, c.Query("reason"))
	}))
	get("/recurring-expenses", func(c *gin.Context, a *app.Actor) (any, error) { return s.Recurring(c.Request.Context(), a) })
	post("/recurring-expenses", withBody(func(c *gin.Context, a *app.Actor, b app.RecurringInput) (any, error) {
		return s.SaveRecurring(c.Request.Context(), a, nil, b)
	}))
	put("/recurring-expenses/:id", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.RecurringInput) (any, error) {
		return s.SaveRecurring(c.Request.Context(), a, &id, b)
	}))

	// Invoices
	get("/invoices", withQuery(func(c *gin.Context, a *app.Actor, q app.InvoiceFilter) (any, error) {
		return s.Invoices(c.Request.Context(), a, q)
	}))
	post("/events/:id/invoice", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.InvoiceInput) (any, error) {
		return s.CreateInvoice(c.Request.Context(), a, id, b)
	}))
	get("/invoices/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return s.Invoice(c.Request.Context(), a, id)
	}))
	post("/invoices/:id/revise", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b app.InvoiceInput) (any, error) {
		return s.ReviseInvoice(c.Request.Context(), a, id, b)
	}))
	post("/invoices/:id/finalize", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return s.FinalizeInvoice(c.Request.Context(), a, id)
	}))
	post("/invoices/:id/cancel", withIDBody(func(c *gin.Context, a *app.Actor, id uuid.UUID, b reasonBody) (any, error) {
		return s.CancelInvoice(c.Request.Context(), a, id, b.Reason)
	}))
	get("/invoices/:id/compare", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		q, err := query[struct {
			From int `form:"from" binding:"required"`
			To   int `form:"to" binding:"required"`
		}](c)
		if err != nil {
			return nil, err
		}
		return s.CompareInvoice(c.Request.Context(), a, id, q.From, q.To)
	}))
	// The same drawing as a PDF, or as marks for the app to show on screen.
	drawn := func(c *gin.Context, a *app.Actor, id uuid.UUID) (*app.InvoiceDoc, *pdf.Sheet, app.Look, int, error) {
		n, _ := strconv.Atoi(c.Query("revision"))
		d, rev, err := s.InvoiceForPrint(c.Request.Context(), a, id, n)
		if err != nil {
			return nil, nil, app.Look{}, 0, err
		}
		l, err := s.InvoiceLook(c.Request.Context(), c.Query("layout"))
		if err != nil {
			return nil, nil, l, 0, err
		}
		return d, pdf.Invoice(d, rev.Status, rev.Revision, l), l, rev.Revision, nil
	}
	get("/invoices/:id/pdf", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		d, sheet, l, rev, err := drawn(c, a, id)
		if err != nil {
			return nil, err
		}
		b, err := sheet.PDF(l.Logo)
		if err != nil {
			return nil, err
		}
		download(c, fmt.Sprintf("%s-v%d.pdf", d.Number, rev), "application/pdf", b)
		return nil, nil
	}))
	get("/invoices/:id/preview", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		_, sheet, l, _, err := drawn(c, a, id)
		return preview(sheet, l), err
	}))
	get("/settings/invoice-preview", func(c *gin.Context, a *app.Actor) (any, error) {
		d, err := s.SampleInvoice(c.Request.Context(), a)
		if err != nil {
			return nil, err
		}
		l, err := s.InvoiceLook(c.Request.Context(), c.Query("layout"))
		return preview(pdf.Invoice(d, "issued", 1, l), l), err
	})

	// Reports
	get("/reports/financial", withQuery(func(c *gin.Context, a *app.Actor, q app.ReportQuery) (any, error) {
		return s.Report(c.Request.Context(), a, q)
	}))
	get("/reports/financial/expenses", withQuery(func(c *gin.Context, a *app.Actor, q struct {
		app.ReportQuery
		Category string `form:"category"`
	}) (any, error) {
		return s.ReportExpenses(c.Request.Context(), a, q.ReportQuery, q.Category)
	}))
	get("/reports/insights", withQuery(func(c *gin.Context, a *app.Actor, q app.ReportQuery) (any, error) {
		return s.Insights(c.Request.Context(), a, q)
	}))
	export := func(ext, ct string, render func(*app.Report, string) ([]byte, error)) handler {
		return withQuery(func(c *gin.Context, a *app.Actor, q app.ReportQuery) (any, error) {
			if err := a.RequireExport(); err != nil {
				return nil, err
			}
			r, err := s.Report(c.Request.Context(), a, q)
			if err != nil {
				return nil, err
			}
			st, err := s.Settings(c.Request.Context())
			if err != nil {
				return nil, err
			}
			b, err := render(r, st.BusinessName)
			if err != nil {
				return nil, err
			}
			download(c, fmt.Sprintf("report-%s-to-%s.%s", r.From, r.To, ext), ct, b)
			return nil, nil
		})
	}
	get("/reports/financial/pdf", export("pdf", "application/pdf", pdf.Report))
	get("/reports/financial/csv", export("csv", "text/csv; charset=utf-8", reportCSV))

	// Files
	get("/files", withQuery(func(c *gin.Context, a *app.Actor, q struct {
		Type string `form:"entity_type" binding:"required"`
		ID   string `form:"entity_id" binding:"required,uuid"`
	}) (any, error) {
		return s.Files(c.Request.Context(), a, q.Type, uuid.MustParse(q.ID))
	}))
	post("/files", func(c *gin.Context, a *app.Actor) (any, error) {
		id, err := uuid.Parse(c.PostForm("entity_id"))
		if err != nil {
			return nil, app.Invalid("Choose what to attach the file to")
		}
		h, err := c.FormFile("file")
		if err != nil {
			return nil, app.Invalid("No file was sent")
		}
		f, err := h.Open()
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return s.Attach(c.Request.Context(), a, c.PostForm("entity_type"), id, c.DefaultPostForm("filename", h.Filename), f)
	})
	get("/files/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		f, r, err := s.File(c.Request.Context(), a, id)
		if err != nil {
			return nil, err
		}
		defer r.Close()
		c.DataFromReader(200, f.Size, f.ContentType, r, map[string]string{"Content-Disposition": mime.FormatMediaType("attachment", map[string]string{"filename": f.Filename})})
		return nil, nil
	}))
	del("/files/:id", withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		return nil, s.Detach(c.Request.Context(), a, id)
	}))
}

type previewBody struct {
	*pdf.Sheet
	Layout string `json:"layout"`
	Logo   []byte `json:"logo"` // base64 PNG
}

func preview(s *pdf.Sheet, l app.Look) previewBody { return previewBody{s, l.Layout, l.Logo} }

func download(c *gin.Context, name, ct string, b []byte) {
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	c.Data(200, ct, b)
}

func reportCSV(r *app.Report, business string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("\ufeff") // so Excel reads UTF-8
	w := csv.NewWriter(&b)
	amt := func(d decimal.Decimal) string { return d.StringFixed(2) }
	row := func(cells ...string) { _ = w.Write(cells) }
	row("Business", text(business))
	row("Period", r.From.String(), r.To.String())
	row("Basis", r.Labels["basis"])
	row("Includes estimates", strconv.FormatBool(r.IncludeUpcoming))
	row()
	row("Summary", "Amount", "Previous period")
	row(r.Labels["income"], amt(r.Totals.Income), amt(r.Previous.Income))
	row("Event expenses", amt(r.Totals.EventExpenses), amt(r.Previous.EventExpenses))
	row("Business-wide expenses", amt(r.Totals.BusinessExpenses), amt(r.Previous.BusinessExpenses))
	row("Total "+strings.ToLower(r.Labels["expenses"]), amt(r.Totals.TotalExpenses), amt(r.Previous.TotalExpenses))
	row(r.Labels["net"], amt(r.Totals.Net), amt(r.Previous.Net))
	row("Additional charges", amt(r.Additional))
	row("Discounts", amt(r.Discounts))
	row("Collected in period", amt(r.Payments.Collected))
	row("Outstanding on events in period", amt(r.EventsDue))
	row("Outstanding today", amt(r.ReceivableNow))
	row()
	row("Expense category", "Amount", "Share %")
	for _, c := range r.Categories {
		row(text(c.Name), amt(c.Amount), c.Share.String())
	}
	row()
	row("From", "To", r.Labels["income"], r.Labels["expenses"], r.Labels["net"])
	for _, t := range r.Trend {
		row(t.From.String(), t.To.String(), amt(t.Income), amt(t.Expenses), amt(t.Net))
	}
	row()
	row("Event date", "Event", "Customer", "Status", "Revenue", "GST", "Customer total", "Expenses", "Profit", "Collected", "Outstanding", "Payment status", "Counted in totals")
	for _, e := range r.Events {
		row(e.Date.String(), text(e.Name), text(e.Customer), e.Status, amt(e.NetRevenue), amt(e.GST), amt(e.Total), amt(e.Expenses), amt(e.Profit), amt(e.Collected),
			amt(e.Outstanding), e.PaymentStatus, strconv.FormatBool(e.Counted))
	}
	if g := r.GST; g != nil {
		row()
		row("GST invoices by invoice date")
		row("Invoice", "Date", "Customer", "GSTIN", "Place of supply", "Rate %", "Taxable value", "CGST", "SGST/UTGST", "IGST", "Total GST", "Invoice value")
		for _, i := range g.Invoices {
			row(i.Number, i.Date.String(), text(i.Customer), i.GSTIN, i.Place, i.Rate.String(), amt(i.Taxable), amt(i.CGST), amt(i.SGST), amt(i.IGST), amt(i.Tax.Total), amt(i.Value))
		}
		row("Total", "", "", "", "", "", amt(g.Taxable), amt(g.CGST), amt(g.SGST), amt(g.IGST), amt(g.Tax.Total), amt(g.Value))
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

// text stops a name like "=cmd()" from running as a spreadsheet formula.
func text(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func authenticate(s *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		t, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			fail(c, app.Unauthorized("Please sign in"))
			return
		}
		a, err := s.Authenticate(c.Request.Context(), t)
		if err != nil {
			fail(c, err)
			return
		}
		c.Set("actor", a)
	}
}

// cors is needed only by the web build; phone apps don't use it.
func cors(origins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if o := c.GetHeader("Origin"); o != "" && slices.Contains(origins, o) {
			c.Header("Access-Control-Allow-Origin", o)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
			c.Header("Access-Control-Expose-Headers", "Content-Disposition")
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(204)
			}
		}
	}
}

func requestLog(c *gin.Context) {
	t := time.Now()
	c.Next()
	if c.FullPath() != "/health" {
		slog.Info("request", "method", c.Request.Method, "path", c.Request.URL.Path, "status", c.Writer.Status(), "ms", time.Since(t).Milliseconds())
	}
}

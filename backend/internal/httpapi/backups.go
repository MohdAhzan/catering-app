package httpapi

import (
	"errors"
	html "html/template"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"cateringapp/internal/app"
	"cateringapp/internal/backup"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var connected = html.Must(html.New("").Parse(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>Google Drive</title><body style="font:18px system-ui;max-width:26em;margin:20vh auto;padding:0 1.5em;text-align:center">
<h1 style="font-size:1.4em">{{.Title}}</h1><p>{{.Body}}</p>`))

func backups(open, g *gin.RouterGroup, b *backup.Service) {
	g.GET("/backups", wrap(func(c *gin.Context, a *app.Actor) (any, error) { return b.Status(c.Request.Context(), a) }))
	g.POST("/backups", wrap(withBody(func(c *gin.Context, a *app.Actor, in struct {
		To        string `json:"to" binding:"required"`
		WithFiles bool   `json:"with_files"`
	}) (any, error) {
		return b.Start(c.Request.Context(), a, in.To, in.WithFiles)
	})))
	g.GET("/backups/:id", wrap(withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) { return b.Job(a, id) })))
	g.GET("/backups/:id/file", wrap(withID(func(c *gin.Context, a *app.Actor, id uuid.UUID) (any, error) {
		f, j, err := b.Open(a, id)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		// Large files over mobile data need longer than an ordinary answer.
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(time.Hour))
		c.Header("Content-Type", "application/zip")
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": j.Name}))
		http.ServeContent(c.Writer, c.Request, j.Name, j.CreatedAt, f)
		return nil, nil
	})))
	g.POST("/backups/google/connect", wrap(func(c *gin.Context, a *app.Actor) (any, error) {
		u, err := b.Connect(a)
		return gin.H{"url": u}, err
	}))
	g.PUT("/backups/google", wrap(withBody(func(c *gin.Context, a *app.Actor, in struct {
		Automatic bool `json:"automatic"`
	}) (any, error) {
		return nil, b.SetAutomatic(c.Request.Context(), a, in.Automatic)
	})))
	g.DELETE("/backups/google", wrap(func(c *gin.Context, a *app.Actor) (any, error) {
		return nil, b.Disconnect(c.Request.Context(), a)
	}))
	// Google sends the browser here, without a sign-in; the state proves who asked.
	open.GET("/google/callback", func(c *gin.Context) {
		v, status := struct{ Title, Body string }{"Google Drive is connected", "You can close this page and go back to the app."}, 200
		if err := b.Finish(c.Request.Context(), c.Query("state"), c.Query("code")); err != nil {
			v.Title, v.Body, status = "Not connected", "Something went wrong. Go back to the app and try again.", 400
			var e *app.Error
			if errors.As(err, &e) {
				v.Body = e.Message
			} else {
				slog.Error("google connect failed", "error", err)
			}
		}
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		c.Status(status)
		c.Header("Content-Type", "text/html; charset=utf-8")
		_ = connected.Execute(c.Writer, v)
	})
}

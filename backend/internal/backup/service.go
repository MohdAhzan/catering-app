package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"cateringapp/internal/app"

	"github.com/google/uuid"
)

const (
	keepFor = time.Hour
	maxTime = 30 * time.Minute
)

// Job is one backup being made, or ready to download. Everything is written to
// a temporary file first: a failure can then never look like a whole backup.
type Job struct {
	ID        uuid.UUID `json:"id"`
	State     string    `json:"state"` // working, ready, failed
	To        string    `json:"to"`    // phone, drive
	Step      string    `json:"step"`
	Error     string    `json:"error"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Manifest  *Manifest `json:"manifest"`
	CreatedAt time.Time `json:"created_at"`

	user uuid.UUID
	path string
}

type Service struct {
	App    *app.App
	Google Google

	mu     sync.Mutex
	job    *Job
	states map[string]connecting // Google sign-ins in progress
}

func New(s *app.App) *Service {
	return &Service{App: s, Google: defaultGoogle(s.Cfg), states: map[string]connecting{}}
}

func gone() error { return app.NotFound("Backup") }

// Start makes a backup in the background. One runs at a time, which keeps a
// small server responsive.
func (s *Service) Start(ctx context.Context, a *app.Actor, to string, withFiles bool) (*Job, error) {
	if err := s.App.CanBackup(a); err != nil {
		return nil, err
	}
	var link *Link
	switch to {
	case "phone":
	case "drive":
		var err error
		if link, err = s.link(ctx, a.ID()); err != nil {
			return nil, err
		}
		if link == nil {
			return nil, app.Conflict("Connect your Google Drive first")
		}
	default:
		return nil, app.Invalid("Choose where the backup should go")
	}
	j, err := s.begin(a.ID(), to)
	if err != nil {
		return nil, err
	}
	out := s.view(j)
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), maxTime)
		defer cancel()
		_ = s.run(ctx, j, a, link, withFiles)
	}()
	return out, nil
}

func (s *Service) begin(user uuid.UUID, to string) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil && s.job.State == "working" {
		return nil, app.Conflict("A backup is already being made. Try again in a few minutes.")
	}
	s.dropLocked()
	s.job = &Job{ID: uuid.New(), State: "working", Step: "Collecting your data", To: to, CreatedAt: time.Now(), user: user}
	return s.job, nil
}

func (s *Service) dropLocked() {
	if s.job != nil && s.job.path != "" {
		_ = os.Remove(s.job.path)
	}
	s.job = nil
}

func (s *Service) view(j *Job) *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := *j
	return &v
}

func (s *Service) set(j *Job, fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn()
}

func (s *Service) run(ctx context.Context, j *Job, a *app.Actor, link *Link, withFiles bool) (err error) {
	defer func() {
		// One bad backup must not take the server down.
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
		s.set(j, func() {
			if err == nil {
				j.State, j.Step = "ready", ""
			} else {
				j.State, j.Error = "failed", say(err)
			}
			if (err != nil || j.To == "drive") && j.path != "" {
				_ = os.Remove(j.path)
				j.path = ""
			}
		})
		if err != nil {
			slog.Error("backup failed", "to", j.To, "error", err)
		}
	}()
	f, err := os.CreateTemp("", "backup-*.zip")
	if err != nil {
		return err
	}
	defer f.Close()
	s.set(j, func() { j.path = f.Name() })
	m, err := Write(ctx, s.App.DB, s.App.Store, f, withFiles)
	if err != nil {
		return err
	}
	size, err := f.Seek(0, 1)
	if err != nil {
		return err
	}
	s.set(j, func() {
		j.Name, j.Size, j.Manifest = fileName(m, s.App.Now()), size, m
		if link != nil {
			j.Step = "Sending to Google Drive"
		}
	})
	meta := map[string]any{"to": j.To, "with_files": withFiles, "size": size, "missing_files": len(m.MissingFiles)}
	if link != nil {
		meta["drive_account"] = link.Email
		if err := s.upload(ctx, link, f, j.Name, size, withFiles); err != nil {
			s.failed(ctx, link, err)
			return err
		}
	}
	return s.App.RecordBackup(ctx, a, meta)
}

// say turns a failure into something useful without leaking internals.
func say(err error) string {
	var e *app.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return "The backup could not be finished. Please try again."
}

func fileName(m *Manifest, now time.Time) string {
	n := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) && r < unicode.MaxASCII || unicode.IsDigit(r) && r < unicode.MaxASCII {
			return r
		}
		return '-'
	}, m.Business)
	n = strings.Join(strings.FieldsFunc(n, func(r rune) bool { return r == '-' }), "-")
	if n == "" {
		n = "Catering"
	}
	kind := "data"
	if m.WithFiles {
		kind = "full"
	}
	return fmt.Sprintf("%.40s-backup-%s-%s.zip", n, now.UTC().Format("2006-01-02-1504"), kind)
}

// find only ever shows a job to the person who started it.
func (s *Service) find(a *app.Actor, id uuid.UUID) (*Job, error) {
	if err := s.App.CanBackup(a); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job == nil || s.job.ID != id || s.job.user != a.ID() {
		return nil, gone()
	}
	v := *s.job
	return &v, nil
}

func (s *Service) Job(a *app.Actor, id uuid.UUID) (*Job, error) { return s.find(a, id) }

// Open returns a finished backup; the caller closes the file.
func (s *Service) Open(a *app.Actor, id uuid.UUID) (*os.File, *Job, error) {
	j, err := s.find(a, id)
	if err != nil {
		return nil, nil, err
	}
	if j.State != "ready" || j.path == "" {
		return nil, nil, gone()
	}
	f, err := os.Open(j.path)
	if err != nil {
		return nil, nil, &app.Error{Status: http.StatusGone, Code: "gone", Message: "This backup has expired. Make a new one."}
	}
	return f, j, nil
}

func (s *Service) expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil && s.job.State != "working" && time.Since(s.job.CreatedAt) > keepFor {
		s.dropLocked()
	}
}

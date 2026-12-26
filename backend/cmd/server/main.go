// Command server runs the API.
//
//	server                 migrate and serve
//	server migrate         apply database migrations and exit
//	server check-backup    <file.zip> verify a backup without a database
//	server restore-backup  <file.zip> load a backup into an EMPTY database
//	server set-password    give an account a new password (needed after a restore)
//	server create-partner  add a partner account (used once, for the first login)
//	server seed-demo       fill an EMPTY development database with sample data
package main

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"cateringapp/internal/app"
	"cateringapp/internal/backup"
	"cateringapp/internal/config"
	"cateringapp/internal/db"
	"cateringapp/internal/httpapi"
	"cateringapp/internal/models"
	"cateringapp/internal/storage"

	"golang.org/x/term"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd == "check-backup" { // works on any computer, without settings
		return withBackup(backup.Check)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	g, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	s := app.New(g, cfg)
	if cmd == "serve" || cmd == "restore-backup" {
		if err := prepareStorage(s, cmd == "restore-backup"); err != nil {
			return err
		}
	}
	if cmd == "restore-backup" { // before migrating: it needs an empty database
		return withBackup(func(z *zip.Reader) (*backup.Manifest, error) {
			return backup.Restore(context.Background(), g, s.Store, z)
		})
	}
	if err := db.Migrate(g); err != nil {
		return err
	}
	switch cmd {
	case "serve":
		return serve(s)
	case "migrate":
		return nil
	case "set-password":
		_, email, password, err := askLogin(false)
		if err != nil {
			return err
		}
		return s.SetPassword(context.Background(), email, password)
	case "create-partner":
		return createPartner(s)
	case "seed-demo":
		return s.SeedDemo(context.Background())
	}
	return fmt.Errorf("unknown command %q", cmd)
}

// prepareStorage reports a problem but lets the server start: people can still
// work without photos, and uploads say clearly that they failed.
func prepareStorage(s *app.App, must bool) error {
	b, ok := s.Store.(*storage.S3)
	if !ok {
		if !s.Store.Permanent() {
			slog.Warn("uploaded files are on a temporary disk and will be LOST on restart; set the AWS_* variables")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err := b.Prepare(ctx)
	if err != nil && !must {
		slog.Error("file storage is not working", "error", err)
		return nil
	}
	if err == nil {
		slog.Info("file storage ready")
	}
	return err
}

func withBackup(fn func(*zip.Reader) (*backup.Manifest, error)) error {
	if len(os.Args) != 3 {
		return errors.New("give the backup file, e.g. server " + os.Args[1] + " backup.zip")
	}
	z, err := zip.OpenReader(os.Args[2])
	if err != nil {
		return err
	}
	defer z.Close()
	m, err := fn(&z.Reader)
	if err != nil {
		return err
	}
	rows := 0
	for _, n := range m.Tables {
		rows += n
	}
	fmt.Printf("OK: %s, made %s. %d records, %d files, %d invoices.\n", m.Business, m.CreatedAt.Format("2 Jan 2006 15:04 MST"), rows, m.Files, m.Invoices)
	if !m.WithFiles {
		fmt.Println("This backup was made without photos and receipts.")
	}
	if n := len(m.MissingFiles); n > 0 {
		fmt.Printf("%d files were already missing when it was made.\n", n)
	}
	return nil
}

func serve(s *app.App) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	b := backup.New(s)
	srv := &http.Server{Addr: ":" + s.Cfg.Port, Handler: httpapi.New(s, b), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		s.RunJobs(ctx)
		b.RunAutomatic(ctx)
		for t := time.NewTicker(time.Hour); ; {
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
				s.RunJobs(ctx)
				b.RunAutomatic(ctx)
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	slog.Info("listening", "port", s.Cfg.Port)
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		end, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(end)
	}
}

func createPartner(s *app.App) error {
	var role models.Role
	if err := s.DB.First(&role, "key = 'partner'").Error; err != nil {
		return err
	}
	name, email, password, err := askLogin(true)
	if err != nil {
		return err
	}
	out, err := s.CreateUser(context.Background(), nil, app.UserInput{Name: name, Email: email, RoleID: role.ID, Password: password})
	if err != nil {
		return err
	}
	fmt.Println("Partner created. Sign in as", out.Email)
	return nil
}

func askLogin(withName bool) (name, email, password string, err error) {
	in := bufio.NewReader(os.Stdin)
	ask := func(q string) string {
		fmt.Print(q)
		v, _ := in.ReadString('\n')
		return strings.TrimSpace(v)
	}
	if withName {
		name = ask("Name: ")
	}
	email = ask("Email: ")
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return name, email, ask("Password: "), nil
	}
	fmt.Print("Password (hidden): ")
	p, err := term.ReadPassword(fd)
	fmt.Println()
	return name, email, string(p), err
}

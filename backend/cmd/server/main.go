// Command server runs the API.
//
//	server                 migrate and serve
//	server migrate         apply database migrations and exit
//	server create-partner  add a partner account (used once, for the first login)
//	server seed-demo       fill an EMPTY development database with sample data
package main

import (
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
	"cateringapp/internal/config"
	"cateringapp/internal/db"
	"cateringapp/internal/httpapi"
	"cateringapp/internal/models"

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
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	g, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	if err := db.Migrate(g); err != nil {
		return err
	}
	s := app.New(g, cfg)
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		return serve(s)
	case "migrate":
		return nil
	case "create-partner":
		return createPartner(s)
	case "seed-demo":
		return s.SeedDemo(context.Background())
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func serve(s *app.App) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Addr: ":" + s.Cfg.Port, Handler: httpapi.New(s), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		s.RunJobs(ctx)
		for t := time.NewTicker(time.Hour); ; {
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
				s.RunJobs(ctx)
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
	in := bufio.NewReader(os.Stdin)
	ask := func(q string) string {
		fmt.Print(q)
		v, _ := in.ReadString('\n')
		return strings.TrimSpace(v)
	}
	u := app.UserInput{Name: ask("Name: "), Email: ask("Email: "), RoleID: role.ID}
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		fmt.Print("Password (hidden): ")
		p, err := term.ReadPassword(fd)
		fmt.Println()
		if err != nil {
			return err
		}
		u.Password = string(p)
	} else {
		u.Password = ask("Password: ")
	}
	out, err := s.CreateUser(context.Background(), nil, u)
	if err != nil {
		return err
	}
	fmt.Println("Partner created. Sign in as", out.Email)
	return nil
}

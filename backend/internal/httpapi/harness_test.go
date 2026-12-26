package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cateringapp/internal/app"
	"cateringapp/internal/backup"
	"cateringapp/internal/config"
	"cateringapp/internal/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Tests need TEST_DATABASE_URL pointing at a server where databases may be
// created. Each test gets its own copy of a migrated template.
var (
	adminDB  *gorm.DB
	baseURL  string
	template = fmt.Sprintf("cat_tpl_%d", os.Getpid())
	seq      atomic.Int64
)

func urlFor(name string) string {
	u, _ := url.Parse(baseURL)
	u.Path = "/" + name
	return u.String()
}

func TestMain(m *testing.M) {
	baseURL = os.Getenv("TEST_DATABASE_URL")
	if baseURL == "" {
		// Fail rather than skip: a green run must mean the tests really ran.
		fmt.Println("set TEST_DATABASE_URL to run the API tests")
		os.Exit(1)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	gin.SetMode(gin.ReleaseMode)
	must := func(err error) {
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	var err error
	adminDB, err = db.Open(baseURL)
	must(err)
	must(adminDB.Exec("CREATE DATABASE " + template).Error)
	t, err := db.Open(urlFor(template))
	must(err)
	must(db.Migrate(t))
	must(db.Migrate(t)) // running twice must be harmless
	c, _ := t.DB()
	c.Close()
	code := m.Run()
	adminDB.Exec("DROP DATABASE " + template)
	os.Exit(code)
}

type env struct {
	t     *testing.T
	s     *app.App
	b     *backup.Service
	h     *gin.Engine
	now   time.Time
	roles map[string]string
	cats  map[string]string // expense categories
	itemC string
	unit  string
}

type client struct {
	e     *env
	token string
	id    string
}
type obj = map[string]any

// The clock is fixed at 15 June 2026, 12:00 in India.
func setup(t *testing.T) (*env, *client) {
	t.Helper()
	t.Parallel() // each test has its own database
	name := fmt.Sprintf("%s_%d", template, seq.Add(1))
	if err := adminDB.Exec("CREATE DATABASE " + name + " TEMPLATE " + template).Error; err != nil {
		t.Fatal(err)
	}
	g, err := db.Open(urlFor(name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, _ := g.DB()
		c.Close()
		adminDB.Exec("DROP DATABASE " + name)
	})
	e := &env{t: t, now: time.Date(2026, 6, 15, 6, 30, 0, 0, time.UTC), roles: map[string]string{}, cats: map[string]string{}}
	e.s = app.New(g, config.Config{Env: "test", JWTSecret: strings.Repeat("k", 32), UploadDir: t.TempDir(), AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour * 720})
	e.s.Now = func() time.Time { return e.now }
	e.b = backup.New(e.s)
	e.h = New(e.s, e.b)
	var rows []struct{ ID, Name string }
	g.Raw("SELECT id, key AS name FROM roles").Scan(&rows)
	for _, r := range rows {
		e.roles[r.Name] = r.ID
	}
	rows = nil
	g.Raw("SELECT id, name FROM expense_categories").Scan(&rows)
	for _, r := range rows {
		e.cats[r.Name] = r.ID
	}
	g.Raw("SELECT id FROM item_categories LIMIT 1").Scan(&e.itemC)
	g.Raw("SELECT id FROM units WHERE name = 'plate'").Scan(&e.unit)

	var role struct{ ID string }
	g.Raw("SELECT id FROM roles WHERE key='partner'").Scan(&role)
	in := app.UserInput{Name: "Partner A", Email: "partner@x.test", Password: "password1"}
	_ = in.RoleID.UnmarshalText([]byte(role.ID))
	if _, err := e.s.CreateUser(context.Background(), nil, in); err != nil {
		t.Fatal(err)
	}
	return e, e.login("partner@x.test", "password1")
}

func (e *env) login(email, pw string) *client {
	e.t.Helper()
	c := &client{e: e}
	out := c.ok("POST", "/auth/login", obj{"email": email, "password": pw})
	c.token = out["access_token"].(string)
	c.id = out["user"].(obj)["id"].(string)
	return c
}

func (c *client) raw(method, path string, body any) *httptest.ResponseRecorder {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	q := httptest.NewRequest(method, "/api/v1"+path, r)
	if c.token != "" {
		q.Header.Set("Authorization", "Bearer "+c.token)
	}
	w := httptest.NewRecorder()
	c.e.h.ServeHTTP(w, q)
	return w
}

func (c *client) ok(method, path string, body any) obj {
	c.e.t.Helper()
	w := c.raw(method, path, body)
	if w.Code >= 300 {
		c.e.t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	var out any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if l, ok := out.([]any); ok {
		return obj{"data": l}
	}
	o, _ := out.(obj)
	return o
}

func (c *client) fails(want int, method, path string, body any) string {
	c.e.t.Helper()
	w := c.raw(method, path, body)
	if w.Code != want {
		c.e.t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body)
	}
	return w.Body.String()
}

func (c *client) upload(kind, id, name string, data []byte) *httptest.ResponseRecorder {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	_ = m.WriteField("entity_type", kind)
	_ = m.WriteField("entity_id", id)
	_ = m.WriteField("filename", name)
	f, _ := m.CreateFormFile("file", "upload%20.bin")
	_, _ = f.Write(data)
	m.Close()
	q := httptest.NewRequest("POST", "/api/v1/files", &b)
	q.Header.Set("Content-Type", m.FormDataContentType())
	q.Header.Set("Authorization", "Bearer "+c.token)
	w := httptest.NewRecorder()
	c.e.h.ServeHTTP(w, q)
	return w
}

// ── Builders ────────────────────────────────────────────────────────────────

func (c *client) user(name, role string) *client {
	c.e.t.Helper()
	email := strings.ToLower(strings.ReplaceAll(name, " ", "")) + "@x.test"
	c.ok("POST", "/users", obj{"name": name, "email": email, "password": "password1", "role_id": c.e.roles[role]})
	return c.e.login(email, "password1")
}

func (c *client) customer(name string) string {
	c.e.t.Helper()
	return c.ok("POST", "/customers", obj{"name": name})["id"].(string)
}

func (c *client) event(name, date string, extra obj) string {
	c.e.t.Helper()
	b := obj{"name": name, "customer_id": c.customer(name + " customer"), "event_date": date, "status": "confirmed"}
	for k, v := range extra {
		b[k] = v
	}
	return c.ok("POST", "/events", b)["id"].(string)
}

func (c *client) item(name, price string) string {
	c.e.t.Helper()
	return c.ok("POST", "/items", obj{"name": name, "category_id": c.e.itemC, "unit_id": c.e.unit, "selling_price": price})["id"].(string)
}

func (c *client) expense(event, cat, amount, date, paid string) string {
	c.e.t.Helper()
	b := obj{"category_id": c.e.cats[cat], "amount": amount, "expense_date": date}
	if event != "" {
		b["event_id"] = event
	}
	if paid != "" {
		b["paid_date"] = paid
	}
	return c.ok("POST", "/expenses", b)["id"].(string)
}

func (c *client) pay(event, kind, amount, date string) string {
	c.e.t.Helper()
	return c.ok("POST", "/events/"+event+"/payments", obj{"kind": kind, "amount": amount, "payment_date": date})["id"].(string)
}

func (c *client) status(event, status string) {
	c.e.t.Helper()
	c.ok("POST", "/events/"+event+"/status", obj{"status": status, "reason": "test"})
}

// at walks a path like "totals.net" or "events.0.name".
func at(t *testing.T, o any, path string) any {
	t.Helper()
	for _, k := range strings.Split(path, ".") {
		switch x := o.(type) {
		case obj:
			o = x[k]
		case []any:
			var i int
			fmt.Sscan(k, &i)
			if i >= len(x) {
				t.Fatalf("%s: index %d of %d", path, i, len(x))
			}
			o = x[i]
		default:
			t.Fatalf("%s: nothing at %s", path, k)
		}
	}
	return o
}

func want(t *testing.T, o any, path string, v any) {
	t.Helper()
	got := at(t, o, path)
	if n, ok := v.(int); ok {
		v = float64(n)
	}
	if got != v {
		t.Errorf("%s = %v, want %v", path, got, v)
	}
}

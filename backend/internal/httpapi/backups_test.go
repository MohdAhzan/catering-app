package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"cateringapp/internal/app"
	"cateringapp/internal/backup"
	"cateringapp/internal/db"
	"cateringapp/internal/storage"
)

var png = []byte("\x89PNG\r\n\x1a\n0000000000")

// busy fills the business with something in every important table.
func busy(t *testing.T, p *client) {
	t.Helper()
	m := p.user("Manager One", "sub_admin")
	if w := p.logo(picture(300, 100)); w.Code != 204 {
		t.Fatal(w.Body)
	}
	p.ok("POST", "/reminders", obj{"title": "Order gas", "date": "2026-06-18", "time": "09:00"})
	p.ok("PUT", "/reminders/settings", obj{"at_time": "07:00", "bills": true})
	id := p.event("Wedding, \"big\"\nday ₹", "2026-06-20", obj{"manager_id": m.id})
	p.ok("POST", "/events/"+id+"/items", obj{"items": []obj{{"catalog_item_id": p.item("Rice", "500"), "quantity": "100"}}})
	p.pay(id, "advance", "20000", "2026-06-01")
	x := m.expense(id, "Groceries", "10.25", "2026-06-14", "")
	if w := m.upload("expense", x, "bill.png", png); w.Code != 200 {
		t.Fatal(w.Body)
	}
	p.ok("POST", "/events/"+id+"/invoice", obj{})
}

func (c *client) makeBackup(body obj) obj {
	c.e.t.Helper()
	j := c.ok("POST", "/backups", body)
	for i := 0; j["state"] == "working"; i++ {
		if i > 300 {
			c.e.t.Fatal("the backup never finished")
		}
		time.Sleep(50 * time.Millisecond)
		j = c.ok("GET", "/backups/"+j["id"].(string), nil)
	}
	return j
}

func openZip(t *testing.T, b []byte) *zip.Reader {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func content(t *testing.T, z *zip.Reader, name string) string {
	t.Helper()
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	return string(b)
}

func TestBackupRestoresEverything(t *testing.T) {
	e, p := setup(t)
	busy(t, p)
	st := p.ok("GET", "/backups", nil)
	want(t, st, "last_at", nil)
	want(t, st, "files", 1)
	want(t, st, "files_permanent", true)
	e.s.Store = storage.Disk{Dir: e.s.Cfg.UploadDir} // as on a host that wipes its disk
	want(t, p.ok("GET", "/backups", nil), "files_permanent", false)
	j := p.makeBackup(obj{"to": "phone", "with_files": true})
	want(t, j, "state", "ready")
	want(t, j, "manifest.files", 1)
	want(t, j, "manifest.invoices", 1)
	w := p.raw("GET", "/backups/"+j["id"].(string)+"/file", nil)
	if w.Code != 200 || fmt.Sprint(w.Body.Len()) != w.Header().Get("Content-Length") {
		t.Fatalf("download: %d", w.Code)
	}
	raw := w.Body.Bytes()
	z := openZip(t, raw)
	if v := content(t, z, "invoices/INV-2627-0001.pdf"); !strings.HasPrefix(v, "%PDF") {
		t.Error("invoice is not a PDF")
	}
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "data/") && strings.Contains(content(t, z, f.Name), "$2a$") {
			t.Errorf("%s holds a password hash", f.Name)
		}
		if strings.Contains(f.Name, "refresh_tokens") || strings.Contains(f.Name, "google") {
			t.Errorf("%s must not be exported", f.Name)
		}
	}
	if s := p.ok("GET", "/backups", nil); s["last_by"] != "Partner A" {
		t.Errorf("status: %v", s)
	}

	// Into a brand-new database, as after losing the server.
	name := fmt.Sprintf("%s_%d_r", template, seq.Add(1))
	if err := adminDB.Exec("CREATE DATABASE " + name).Error; err != nil {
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
	ctx, files := context.Background(), storage.Disk{Dir: t.TempDir()}
	if _, err := backup.Restore(ctx, g, files, z); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Restore(ctx, g, files, z); err == nil {
		t.Error("restored over a database in use")
	}
	var again bytes.Buffer
	if _, err := backup.Write(ctx, g, files, &again, true); err != nil {
		t.Fatal(err)
	}
	z2 := openZip(t, again.Bytes())
	for _, f := range z.File {
		if f.Name == "manifest.json" || strings.HasSuffix(f.Name, ".pdf") {
			continue
		}
		a, b := strings.Split(content(t, z, f.Name), "\n"), strings.Split(content(t, z2, f.Name), "\n")
		slices.Sort(a)
		slices.Sort(b)
		if !slices.Equal(a, b) {
			t.Errorf("%s changed after the restore", f.Name)
		}
	}
	// The restored business works: set a password, sign in, see and add things.
	s := app.New(g, e.s.Cfg)
	s.Now, s.Store = e.s.Now, files
	if err := s.SetPassword(ctx, "partner@x.test", "password2"); err != nil {
		t.Fatal(err)
	}
	r := (&env{t: t, s: s, h: New(s, backup.New(s)), roles: e.roles, cats: e.cats, itemC: e.itemC, unit: e.unit}).login("partner@x.test", "password2")
	list := r.ok("GET", "/invoices", nil)
	want(t, list, "data.0.number", "INV-2627-0001")
	r.ok("POST", "/events/"+r.event("After", "2026-07-01", nil)+"/items", obj{"items": []obj{{"catalog_item_id": r.item("Dal", "5"), "quantity": "1"}}})
	// History is still protected in the restored copy.
	if g.Exec("DELETE FROM payments").Error == nil {
		t.Error("payments can be deleted after a restore")
	}

	// A damaged or cut-off file is refused.
	bad := bytes.Clone(raw)
	i := bytes.Index(bad, png)
	bad[i+9] ^= 1
	if _, err := backup.Check(openZip(t, bad)); err == nil {
		t.Error("damage was not noticed")
	}
	if _, err := zip.NewReader(bytes.NewReader(raw[:len(raw)/2]), int64(len(raw)/2)); err == nil {
		t.Error("half a backup was accepted")
	}
}

func TestBackupAccess(t *testing.T) {
	e, p := setup(t)
	busy(t, p)
	for _, role := range []string{"admin", "sub_admin", "viewer"} {
		if e.roles[role] == "" {
			continue
		}
		c := p.user("Someone "+strings.ReplaceAll(role, "_", ""), role)
		c.fails(403, "GET", "/backups", nil)
		c.fails(403, "POST", "/backups", obj{"to": "phone"})
		c.fails(403, "POST", "/backups/google/connect", nil)
		c.fails(403, "DELETE", "/backups/google", nil)
	}
	(&client{e: e}).fails(401, "GET", "/backups", nil)
	p.fails(422, "POST", "/backups", obj{"to": "elsewhere"})
	p.fails(409, "POST", "/backups", obj{"to": "drive"})
	p.fails(409, "POST", "/backups/google/connect", nil) // not set up on this server
	// One partner cannot fetch what another made.
	q := p.user("Partner B", "partner")
	j := p.makeBackup(obj{"to": "phone"})
	want(t, j, "manifest.with_files", false)
	q.fails(404, "GET", "/backups/"+j["id"].(string), nil)
	q.fails(404, "GET", "/backups/"+j["id"].(string)+"/file", nil)
}

func TestLostFileIsReported(t *testing.T) {
	e, p := setup(t)
	busy(t, p)
	if err := os.RemoveAll(e.s.Cfg.UploadDir); err != nil {
		t.Fatal(err)
	}
	j := p.makeBackup(obj{"to": "phone", "with_files": true})
	want(t, j, "state", "ready")
	want(t, j, "manifest.files", 0)
	if n := len(at(t, j, "manifest.missing_files").([]any)); n != 1 {
		t.Errorf("missing files: %d", n)
	}
	x := p.ok("GET", "/expenses?limit=1", nil)
	p.fails(410, "GET", "/files/"+at(t, x, "data.0.attachments.0.id").(string), nil)
}

// drive imitates Google, including a dropped upload.
type drive struct {
	sync.Mutex
	files   map[string]map[string]any
	order   []string
	data    map[string][]byte
	trips   int  // server errors still to give
	corrupt bool // report a wrong checksum
	revoked bool
}

func (d *drive) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.Lock()
	defer d.Unlock()
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	if r.URL.Path != "/token" && r.URL.Path != "/revoke" && !strings.HasPrefix(r.URL.Path, "/session/") && r.Header.Get("Authorization") != "Bearer acc" {
		w.WriteHeader(401)
		return
	}
	switch {
	case r.URL.Path == "/token":
		_ = r.ParseForm()
		if d.revoked || r.Form.Get("client_secret") != "shh" || (r.Form.Get("code") != "good" && r.Form.Get("refresh_token") != "ref-secret") {
			w.WriteHeader(400)
			reply(obj{"error": "invalid_grant"})
			return
		}
		reply(obj{"access_token": "acc", "refresh_token": "ref-secret", "scope": "openid https://www.googleapis.com/auth/drive.file"})
	case r.URL.Path == "/revoke":
	case r.URL.Path == "/oauth2/v3/userinfo":
		reply(obj{"email": "partner@gmail.test"})
	case r.URL.Path == "/drive/v3/files" && r.Method == "GET":
		out := []obj{}
		for _, id := range slices.Backward(d.order) {
			f := d.files[id]
			kind := f["appProperties"].(map[string]any)["catering"].(string)
			if strings.Contains(r.URL.Query().Get("q"), "value='"+kind+"'") && f["trashed"] != true {
				out = append(out, obj{"id": id})
			}
		}
		reply(obj{"files": out})
	case r.Method == "POST":
		var f map[string]any
		_ = json.NewDecoder(r.Body).Decode(&f)
		id := fmt.Sprintf("f%d", len(d.order))
		d.files[id], d.order = f, append(d.order, id)
		w.Header().Set("Location", "http://"+r.Host+"/session/"+id)
		reply(obj{"id": id})
	case r.Method == "PATCH":
		d.files[strings.TrimPrefix(r.URL.Path, "/drive/v3/files/")]["trashed"] = true
		reply(obj{})
	case r.Method == "PUT":
		id := strings.TrimPrefix(r.URL.Path, "/session/")
		b, _ := io.ReadAll(r.Body)
		if len(b) > 0 && d.trips > 0 { // took half, then broke
			d.trips--
			d.data[id] = append(d.data[id], b[:len(b)/2]...)
			w.WriteHeader(503)
			return
		}
		d.data[id] = append(d.data[id], b...)
		cr := r.Header.Get("Content-Range")
		var size int
		_, _ = fmt.Sscanf(cr[strings.Index(cr, "/")+1:], "%d", &size)
		if len(d.data[id]) < size {
			w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", len(d.data[id])-1))
			w.WriteHeader(308)
			return
		}
		h := md5.Sum(d.data[id])
		if d.corrupt {
			h[0]++
		}
		reply(obj{"id": id, "md5Checksum": hex.EncodeToString(h[:])})
	}
}

func TestGoogleDrive(t *testing.T) {
	e, p := setup(t)
	busy(t, p)
	d := &drive{files: map[string]map[string]any{}, data: map[string][]byte{}}
	srv := httptest.NewServer(d)
	defer srv.Close()
	e.b.Google = backup.Google{Auth: srv.URL + "/auth", Token: srv.URL + "/token", Revoke: srv.URL + "/revoke", API: srv.URL, ID: "id", Secret: "shh", Redirect: "https://x.test/cb"}

	visit := func(state, code string) int {
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/google/callback?"+url.Values{"state": {state}, "code": {code}}.Encode(), nil))
		return w.Code
	}
	connect := func() string {
		u, _ := url.Parse(p.ok("POST", "/backups/google/connect", nil)["url"].(string))
		if s := u.Query().Get("scope"); !strings.Contains(s, "drive.file") || strings.HasSuffix(s, "/drive") {
			t.Errorf("scope %q", s)
		}
		return u.Query().Get("state")
	}
	if visit("made-up", "good") != 400 || visit(connect(), "") != 400 || visit(connect(), "bad") != 400 {
		t.Error("a bad sign-in was accepted")
	}
	st := connect()
	if visit(st, "good") != 200 || visit(st, "good") != 400 {
		t.Error("the link must work exactly once")
	}
	want(t, p.ok("GET", "/backups", nil), "drive.email", "partner@gmail.test")
	var stored string
	e.s.DB.Raw("SELECT encode(token, 'escape') FROM google_drive_links").Scan(&stored)
	if stored == "" || strings.Contains(stored, "ref-secret") {
		t.Error("the Google token is not encrypted")
	}

	// Another partner has a separate connection.
	q := p.user("Partner B", "partner")
	want(t, q.ok("GET", "/backups", nil), "drive", nil)

	d.trips = 1
	want(t, p.makeBackup(obj{"to": "drive", "with_files": true}), "state", "ready")
	if len(d.order) != 2 {
		t.Fatalf("files on drive: %v", d.files)
	}
	if m, err := backup.Check(openZip(t, d.data["f1"])); err != nil || m.Files != 1 {
		t.Errorf("the copy on Drive is not usable: %v", err)
	}

	// Automatic: nothing more today, then daily, the week's full one, and tidying.
	ctx := context.Background()
	e.b.RunAutomatic(ctx)
	if len(d.order) != 2 {
		t.Error("backed up again too soon")
	}
	names := func() (data, full int) {
		for i, id := range d.order {
			if i == 0 || d.files[id]["trashed"] == true {
				continue
			}
			if strings.HasSuffix(d.files[id]["name"].(string), "full.zip") {
				full++
			} else {
				data++
			}
		}
		return
	}
	for range 40 {
		e.now = e.now.Add(24 * time.Hour)
		e.b.RunAutomatic(ctx)
	}
	if data, full := names(); data != 14 || full != 4 {
		t.Errorf("kept %d daily and %d full", data, full)
	}

	// Failures are shown, and never counted as a backup.
	p = e.login("partner@x.test", "password1")
	before := at(t, p.ok("GET", "/backups", nil), "drive.last_at")
	d.corrupt = true
	want(t, p.makeBackup(obj{"to": "drive"}), "state", "failed")
	d.corrupt, d.revoked = false, true
	e.now = e.now.Add(24 * time.Hour)
	e.b.RunAutomatic(ctx)
	p = e.login("partner@x.test", "password1")
	s := p.ok("GET", "/backups", nil)
	want(t, s, "drive.last_at", before)
	if v := at(t, s, "drive.last_error").(string); !strings.Contains(v, "connect it again") {
		t.Errorf("last error %q", v)
	}
	if w := p.raw("GET", "/notifications?limit=50", nil); !strings.Contains(w.Body.String(), "Google Drive backup failed") {
		t.Error("nobody was told")
	}

	// Someone who loses access stops getting copies.
	d.revoked = false
	e.s.DB.Exec("UPDATE users SET role_id = ?, is_active = false WHERE email = 'partner@x.test'", e.roles["admin"])
	n := len(d.order)
	e.now = e.now.Add(48 * time.Hour)
	e.b.RunAutomatic(ctx)
	if len(d.order) != n {
		t.Error("a deactivated person still received a backup")
	}
	e.s.DB.Exec("UPDATE users SET role_id = ?, is_active = true WHERE email = 'partner@x.test'", e.roles["partner"])
	p = e.login("partner@x.test", "password1")
	p.ok("PUT", "/backups/google", obj{"automatic": false})
	e.b.RunAutomatic(ctx)
	if len(d.order) != n {
		t.Error("automatic was off")
	}
	p.ok("DELETE", "/backups/google", nil)
	want(t, p.ok("GET", "/backups", nil), "drive", nil)
}

func TestBackupReminder(t *testing.T) {
	e, p := setup(t)
	remind := func() int {
		if err := e.s.SendReminders(context.Background()); err != nil {
			t.Fatal(err)
		}
		var n int
		e.s.DB.Raw("SELECT count(*) FROM notifications WHERE type = 'backup_due'").Scan(&n)
		return n
	}
	if remind() != 0 {
		t.Error("reminded an empty business")
	}
	busy(t, p)
	if remind(); remind() != 1 {
		t.Error("expected one reminder a week")
	}
}

// Set TEST_S3_ENDPOINT (and AWS_* keys) to run against a real S3-compatible server.
func TestS3(t *testing.T) {
	c := storage.S3Config{Endpoint: os.Getenv("TEST_S3_ENDPOINT"), Region: "us-east-1", Bucket: "test-files", AccessKey: os.Getenv("AWS_ACCESS_KEY_ID"), SecretKey: os.Getenv("AWS_SECRET_ACCESS_KEY")}
	if c.Endpoint == "" {
		t.Skip("TEST_S3_ENDPOINT is not set")
	}
	e, p := setup(t)
	s := storage.NewS3(c)
	for range 2 { // creates the bucket, then finds it
		if err := s.Prepare(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	e.s.Store = s
	busy(t, p)
	x := p.ok("GET", "/expenses?limit=1", nil)
	f := "/files/" + at(t, x, "data.0.attachments.0.id").(string)
	if w := p.raw("GET", f, nil); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), png) {
		t.Fatalf("download: %d", w.Code)
	}
	want(t, p.makeBackup(obj{"to": "phone", "with_files": true}), "manifest.files", 1)
	var key string
	e.s.DB.Raw("SELECT storage_key FROM attachments").Scan(&key)
	if r, err := http.Get(c.Endpoint + "/" + c.Bucket + "/" + key); err != nil || r.StatusCode == 200 {
		t.Error("the file is public")
	}
	if err := s.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	p.fails(410, "GET", f, nil)
	c.SecretKey = "wrong"
	if storage.NewS3(c).Prepare(context.Background()) == nil {
		t.Error("wrong keys were accepted")
	}
	e.s.Store = storage.NewS3(c)
	if w := p.upload("expense", at(t, x, "data.0.id").(string), "b.png", png); w.Code != 503 {
		t.Errorf("upload with broken storage: %d", w.Code)
	}
}

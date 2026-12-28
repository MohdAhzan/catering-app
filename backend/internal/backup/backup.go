// Package backup writes the whole business into one ZIP and restores it.
//
//	manifest.json      what is inside, for checking a restore
//	data/<table>.csv   every table (passwords and sign-in sessions left out)
//	files/<key>        receipts, photos and documents
//	invoices/*.pdf     the latest version of each invoice, to read directly
package backup

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"cateringapp/internal/app"
	"cateringapp/internal/db"
	"cateringapp/internal/pdf"
	"cateringapp/internal/storage"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/gorm"
)

const format = 1

type Manifest struct {
	Format       int            `json:"format"`
	CreatedAt    time.Time      `json:"created_at"`
	Business     string         `json:"business"`
	Migrations   []string       `json:"migrations"`
	Tables       map[string]int `json:"tables"`
	WithFiles    bool           `json:"with_files"`
	Files        int            `json:"files"`
	MissingFiles []string       `json:"missing_files"`
	Invoices     int            `json:"invoices"`
}

// Never exported: sessions and Google access are secrets that belong to one
// server, and the migration list is rebuilt by the restore.
var skip = []string{"schema_migrations", "refresh_tokens", "google_drive_links"}

func ident(s string) string { return pgx.Identifier{s}.Sanitize() }

// withConn hands fn a single raw connection, so COPY and one snapshot work.
func withConn(ctx context.Context, g *gorm.DB, fn func(*pgx.Conn) error) error {
	d, err := g.DB()
	if err != nil {
		return err
	}
	c, err := d.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.Raw(func(dc any) error { return fn(dc.(*stdlib.Conn).Conn()) })
}

func strs(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, sql string, args ...any) ([]string, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

const tablesSQL = `SELECT c.relname::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = 'public' AND c.relkind = 'r' ORDER BY 1`

// Write streams a backup to out. Data comes from one moment in time, even if
// people keep working while it runs.
func Write(ctx context.Context, g *gorm.DB, store storage.Store, out io.Writer, withFiles bool) (*Manifest, error) {
	m := &Manifest{Format: format, CreatedAt: time.Now().UTC(), Tables: map[string]int{}, WithFiles: withFiles, MissingFiles: []string{}}
	z := zip.NewWriter(out)
	var keys []string
	err := withConn(ctx, g, func(c *pgx.Conn) error {
		tx, err := c.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if err != nil {
			return err
		}
		defer tx.Rollback(context.WithoutCancel(ctx))
		if m.Migrations, err = strs(ctx, tx, `SELECT name FROM schema_migrations ORDER BY name`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT business_name FROM business_settings`).Scan(&m.Business); err != nil {
			return err
		}
		tables, err := strs(ctx, tx, tablesSQL)
		if err != nil {
			return err
		}
		for _, t := range tables {
			if slices.Contains(skip, t) {
				continue
			}
			cols, err := strs(ctx, tx, `SELECT attname::text FROM pg_attribute WHERE attrelid = $1::regclass AND attnum > 0 AND NOT attisdropped AND attgenerated = '' ORDER BY attnum`, ident(t))
			if err != nil {
				return err
			}
			for i, col := range cols {
				cols[i] = ident(col)
				if t == "users" && col == "password_hash" {
					cols[i] = `'' AS password_hash`
				}
			}
			w, err := z.Create("data/" + t + ".csv")
			if err != nil {
				return err
			}
			tag, err := c.PgConn().CopyTo(ctx, w, fmt.Sprintf(`COPY (SELECT %s FROM %s) TO STDOUT WITH (FORMAT csv, HEADER)`, strings.Join(cols, ", "), ident(t)))
			if err != nil {
				return fmt.Errorf("%s: %w", t, err)
			}
			m.Tables[t] = int(tag.RowsAffected())
		}
		if m.Invoices, err = invoices(ctx, tx, z); err != nil {
			return err
		}
		if withFiles {
			// Includes files people removed: the history still refers to them.
			keys, err = strs(ctx, tx, `SELECT storage_key FROM attachments ORDER BY created_at`)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		if err := addFile(ctx, z, store, k); errors.Is(err, storage.ErrNotFound) {
			m.MissingFiles = append(m.MissingFiles, k) // reported, so nobody assumes it is safe
		} else if err != nil {
			return nil, fmt.Errorf("file %s: %w", k, err)
		} else {
			m.Files++
		}
	}
	w, err := z.Create("manifest.json")
	if err != nil {
		return nil, err
	}
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	if err := e.Encode(m); err != nil {
		return nil, err
	}
	return m, z.Close()
}

func addFile(ctx context.Context, z *zip.Writer, store storage.Store, key string) error {
	r, err := store.Get(ctx, key)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := z.CreateHeader(&zip.FileHeader{Name: "files/" + key, Method: zip.Store}) // photos don't compress
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return err
}

func invoices(ctx context.Context, tx pgx.Tx, z *zip.Writer) (int, error) {
	var look app.Look
	if err := tx.QueryRow(ctx, `SELECT s.invoice_layout, l.data FROM business_settings s LEFT JOIN business_logo l ON true`).Scan(&look.Layout, &look.Logo); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT i.number, i.status, r.revision, r.snapshot FROM invoices i
		JOIN invoice_revisions r ON r.invoice_id = i.id AND r.revision = i.current_revision ORDER BY i.number`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var number, status string
		var rev int
		var snap []byte
		if err := rows.Scan(&number, &status, &rev, &snap); err != nil {
			return n, err
		}
		var d app.InvoiceDoc
		if err := json.Unmarshal(snap, &d); err != nil {
			return n, err
		}
		b, err := pdf.Invoice(&d, status, rev, look).PDF(look.Logo)
		if err != nil {
			return n, fmt.Errorf("invoice %s: %w", number, err)
		}
		w, err := z.Create("invoices/" + strings.NewReplacer("/", "-", `\`, "-", "..", "-").Replace(number) + ".pdf")
		if err != nil {
			return n, err
		}
		if _, err := w.Write(b); err != nil {
			return n, err
		}
		n++
	}
	return n, rows.Err()
}

func readManifest(z *zip.Reader) (*Manifest, error) {
	f, err := z.Open("manifest.json")
	if err != nil {
		return nil, errors.New("this is not a complete backup: manifest.json is missing")
	}
	defer f.Close()
	var m Manifest
	if err := json.NewDecoder(f).Decode(&m); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	if m.Format != format {
		return nil, fmt.Errorf("backup format %d is not supported by this version", m.Format)
	}
	return &m, nil
}

// Check reads every byte of a backup, which verifies the checksums.
func Check(z *zip.Reader) (*Manifest, error) {
	m, err := readManifest(z)
	if err != nil {
		return nil, err
	}
	files := 0
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(io.Discard, r)
		r.Close()
		if err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", f.Name, err)
		}
		if strings.HasPrefix(f.Name, "files/") {
			files++
		}
	}
	if files != m.Files {
		return nil, fmt.Errorf("expected %d files, found %d", m.Files, files)
	}
	return m, nil
}

// Restore fills a completely empty database, in one transaction, and checks
// the row counts. It refuses any database that already has tables.
func Restore(ctx context.Context, g *gorm.DB, store storage.Store, z *zip.Reader) (*Manifest, error) {
	m, err := Check(z)
	if err != nil {
		return nil, err
	}
	var n int64
	if err := g.WithContext(ctx).Raw(`SELECT count(*) FROM (` + tablesSQL + `) t`).Scan(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, errors.New("the database is not empty; restore into a new one")
	}
	// The tables as they were when the backup was made, then the newer changes.
	if err := db.MigrateOnly(g, m.Migrations); err != nil {
		return nil, err
	}
	if err := withConn(ctx, g, func(c *pgx.Conn) error { return load(ctx, c, z, m) }); err != nil {
		return nil, err
	}
	if err := db.Migrate(g); err != nil {
		return nil, err
	}
	for _, f := range z.File {
		key, ok := strings.CutPrefix(f.Name, "files/")
		if !ok || key == "" || strings.ContainsAny(key, `/\`) {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(r, app.MaxUpload+1))
		r.Close()
		if err != nil {
			return nil, err
		}
		if err := store.Put(ctx, key, app.TypeOf(b), b); err != nil {
			return nil, fmt.Errorf("file %s: %w", key, err)
		}
	}
	return m, nil
}

func load(ctx context.Context, c *pgx.Conn, z *zip.Reader, m *Manifest) error {
	tx, err := c.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	order, err := byDependency(ctx, tx, m.Tables)
	if err != nil {
		return err
	}
	// Migrations add starter rows; the backup brings its own.
	for _, t := range slices.Backward(order) {
		var has bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+ident(t)+`)`).Scan(&has); err != nil {
			return err
		}
		if has {
			if _, err := tx.Exec(ctx, `DELETE FROM `+ident(t)); err != nil {
				return err
			}
		}
	}
	for _, t := range order {
		name := "data/" + t + ".csv"
		h, err := z.Open(name)
		if err != nil {
			return err
		}
		cols, err := csv.NewReader(h).Read()
		h.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for i := range cols {
			cols[i] = ident(cols[i])
		}
		r, err := z.Open(name)
		if err != nil {
			return err
		}
		tag, err := c.PgConn().CopyFrom(ctx, r, fmt.Sprintf(`COPY %s (%s) FROM STDIN WITH (FORMAT csv, HEADER)`, ident(t), strings.Join(cols, ", ")))
		r.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if int(tag.RowsAffected()) != m.Tables[t] {
			return fmt.Errorf("%s: expected %d rows, loaded %d", t, m.Tables[t], tag.RowsAffected())
		}
	}
	// Number generators continue after the highest restored number.
	seqs, err := strs(ctx, tx, `SELECT format('SELECT setval(%L, (SELECT max(%I) FROM %I))', pg_get_serial_sequence(quote_ident(c.relname), a.attname), a.attname, c.relname)
		FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r' AND a.attnum > 0 AND NOT a.attisdropped AND pg_get_serial_sequence(quote_ident(c.relname), a.attname) IS NOT NULL`)
	if err != nil {
		return err
	}
	for _, q := range seqs {
		if _, err := tx.Exec(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// byDependency puts every table after the ones it refers to.
func byDependency(ctx context.Context, tx pgx.Tx, tables map[string]int) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT conrelid::regclass::text, confrelid::regclass::text FROM pg_constraint WHERE contype = 'f' AND conrelid <> confrelid`)
	if err != nil {
		return nil, err
	}
	needs := map[string][]string{}
	var from, to string
	if _, err := pgx.ForEachRow(rows, []any{&from, &to}, func() error { needs[from] = append(needs[from], to); return nil }); err != nil {
		return nil, err
	}
	left := []string{}
	for t := range tables {
		left = append(left, t)
	}
	slices.Sort(left)
	order := []string{}
	for len(left) > 0 {
		i := slices.IndexFunc(left, func(t string) bool {
			return !slices.ContainsFunc(needs[t], func(n string) bool { return slices.Contains(left, n) })
		})
		if i < 0 {
			return nil, fmt.Errorf("tables refer to each other in a circle: %v", left)
		}
		order = append(order, left[i])
		left = slices.Delete(left, i, i+1)
	}
	return order, nil
}

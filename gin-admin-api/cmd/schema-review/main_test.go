package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestReviewIsCurrentAndRepeatable(t *testing.T) {
	t.Chdir("../..")
	want, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := generate("migrations")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("审阅稿与迁移不一致，请运行 make schema-review")
		}
	}
}

func TestReviewPreservesUpSQL(t *testing.T) {
	t.Chdir("../..")
	data, err := generate("migrations")
	if err != nil {
		t.Fatal(err)
	}
	// Compare complete DDLs independently of the generator's paragraph boundaries.
	comment := regexp.MustCompile(`(?ms)^/\*\n(.*?)\n\*/$`)
	for line := range strings.Lines(comment.ReplaceAllString(string(data), "")) {
		if strings.TrimSpace(line) != "" && !strings.HasPrefix(line, "-- ") {
			t.Fatalf("unexpected executable line: %s", line)
		}
	}
	ddl := regexp.MustCompile(`(?ms)^CREATE TABLE (\w+) \(.*?^\) ENGINE=[^\n]+;$`)
	tables := map[string]string{}
	var ordered []string
	blocks := comment.FindAllStringSubmatch(string(data), -1)
	migrations, err := goose.CollectMigrations("migrations", 0, goose.MaxVersion)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		raw, err := os.ReadFile(m.Source)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
		up = strings.TrimSpace(strings.TrimPrefix(up, "-- +goose Up"))
		if m.Version <= baseline {
			for _, match := range ddl.FindAllStringSubmatch(up, -1) {
				tables[match[1]] = match[0]
			}
			up = ddl.ReplaceAllString(up, "")
		}
		if rest := strings.TrimSpace(up); rest != "" {
			ordered = append(ordered, rest)
		}
	}
	if len(tables) != 16 || len(blocks) != 16+len(ordered) {
		t.Fatalf("got %d blocks, want 16 tables and %d data/change blocks", len(blocks), len(ordered))
	}
	refs := regexp.MustCompile(`REFERENCES (\w+)`)
	seen := map[string]bool{}
	for _, b := range blocks[:16] {
		match := ddl.FindStringSubmatch(b[1])
		if match == nil || seen[match[1]] || tables[match[1]] != b[1] {
			t.Fatalf("unexpected table block: %s", b[1])
		}
		name := match[1]
		seen[name] = true
		for _, ref := range refs.FindAllStringSubmatch(b[1], -1) {
			if !seen[ref[1]] {
				t.Errorf("%s precedes its dependency %s", name, ref[1])
			}
		}
	}
	for i, want := range ordered {
		if blocks[16+i][1] != want {
			t.Errorf("data/change block %d altered or out of order", i+1)
		}
	}
}

func TestLaterChangesStayAfterSeeds(t *testing.T) {
	t.Chdir("../..")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("migrations")); err != nil {
		t.Fatal(err)
	}
	const next = "CREATE TABLE extra (id INT);\nINSERT INTO extra SELECT id FROM admin_roles;"
	raw := "-- +goose Up\n" + next + "\n-- +goose Down\nDROP TABLE extra;\n"
	if err := os.WriteFile(filepath.Join(dir, "99999999999999_extra.sql"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	data, err := generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "/*\n"+next+"\n*/\n") {
		t.Fatal("later migration must remain intact at the end of the review")
	}
}

func TestGooseUpgradePath(t *testing.T) {
	t.Chdir("../..")
	files := []string{"00001_admin_system.sql", "00002_system_seed.sql", "00003_monitoring_permissions.sql", "00004_dictionaries.sql", "00005_app_members.sql"}
	for current := range baseline + 1 {
		pending, err := goose.CollectMigrations("migrations", int64(current), goose.MaxVersion)
		if err != nil && err != goose.ErrNoMigrationFiles {
			t.Fatal(err)
		}
		var got []string
		for _, m := range pending {
			if m.Version <= baseline {
				got = append(got, filepath.Base(m.Source))
			}
		}
		if !slices.Equal(got, files[current:]) {
			t.Errorf("version %d: unexpected baseline migrations %v", current, got)
		}
	}
}

func TestUpSQLRejectsUnsupportedInput(t *testing.T) {
	for _, raw := range []string{
		"-- +goose Down\nDROP TABLE x;",
		"-- +goose Up\n-- +goose StatementBegin\nSELECT 1;",
		"-- +goose Up\nSELECT '*/';",
		"-- +goose Up\n/*! SELECT 1 */;",
	} {
		if _, err := upSQL(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

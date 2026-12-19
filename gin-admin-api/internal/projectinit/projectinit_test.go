package projectinit

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func validOptions() Options {
	return Options{
		ModuleName: "example.com/acme/admin-api", DisplayName: "Acme Admin API",
		DatabaseName: "acme_admin", RedisPrefix: "acme_admin:",
	}
}

func TestParseArguments(t *testing.T) {
	arguments := []string{
		"--module", "example.com/acme/admin-api", "--name", "Acme Admin API",
		"--database-name", "acme_admin", "--redis-prefix", "acme_admin:", "--dry-run",
	}
	got, err := ParseArguments(arguments)
	if err != nil {
		t.Fatalf("ParseArguments() error = %v", err)
	}
	want := validOptions()
	want.DryRun = true
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseArguments() = %+v, want %+v", got, want)
	}

	aliasArguments := append([]string{}, arguments...)
	aliasArguments[2] = "--service-name"
	got, err = ParseArguments(aliasArguments)
	if err != nil || got.DisplayName != "Acme Admin API" {
		t.Fatalf("service-name alias = %+v, %v", got, err)
	}
	if got, err = ParseArguments([]string{"--help", "ignored"}); err != nil || !got.Help {
		t.Fatalf("help = %+v, %v", got, err)
	}
}

func TestParseArgumentsRejectsInvalidSyntax(t *testing.T) {
	tests := []struct {
		name      string
		arguments []string
		contains  string
	}{
		{"position", []string{"value"}, "未知参数"},
		{"unknown", []string{"--unknown", "value"}, "未知参数"},
		{"missing value", []string{"--module"}, "缺少值"},
		{"next option is not value", []string{"--module", "--name", "value"}, "缺少值"},
		{"duplicate", []string{"--module", "one", "--module", "two"}, "重复"},
		{"conflicting aliases", []string{"--name", "one", "--service-name", "two"}, "只能使用一个"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseArguments(test.arguments)
			if err == nil || !strings.Contains(err.Error(), test.contains) {
				t.Fatalf("error = %v, want containing %q", err, test.contains)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(validOptions()); err != nil {
		t.Fatalf("valid options rejected: %v", err)
	}
	tests := []struct {
		name   string
		mutate func(*Options)
	}{
		{"missing", func(options *Options) { options.ModuleName = "" }},
		{"module characters", func(options *Options) { options.ModuleName = "example.com/a b" }},
		{"module double slash", func(options *Options) { options.ModuleName = "example.com//api" }},
		{"module trailing slash", func(options *Options) { options.ModuleName = "example.com/api/" }},
		{"module dot segment", func(options *Options) { options.ModuleName = "example.com/../api" }},
		{"name leading whitespace", func(options *Options) { options.DisplayName = " Acme" }},
		{"name control", func(options *Options) { options.DisplayName = "Acme\nAPI" }},
		{"name utf16 too long", func(options *Options) { options.DisplayName = strings.Repeat("😀", 51) }},
		{"database uppercase", func(options *Options) { options.DatabaseName = "Acme" }},
		{"database starts digit", func(options *Options) { options.DatabaseName = "1acme" }},
		{"redis prefix empty", func(options *Options) { options.RedisPrefix = "" }},
		{"redis prefix characters", func(options *Options) { options.RedisPrefix = "acme/admin" }},
		{"redis prefix too long", func(options *Options) { options.RedisPrefix = strings.Repeat("a", 129) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := validOptions()
			test.mutate(&options)
			if err := Validate(options); err == nil {
				t.Fatal("Validate() unexpectedly succeeded")
			}
		})
	}
	options := validOptions()
	options.DisplayName = strings.Repeat("😀", 50)
	if err := Validate(options); err != nil {
		t.Fatalf("100 UTF-16 code unit name rejected: %v", err)
	}
}

func TestLocateRoot(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "cmd", "init-project"))
	mustMkdir(t, filepath.Join(root, "internal", "projectinit"))
	mustWrite(t, filepath.Join(root, "go.mod"), []byte("module gin-admin-api\n"), 0o644)
	nested := filepath.Join(root, "deep", "directory")
	mustMkdir(t, nested)
	got, err := LocateRoot(nested)
	if err != nil || got != root {
		t.Fatalf("LocateRoot() = %q, %v; want %q", got, err, root)
	}
	if _, err := LocateRoot(t.TempDir()); err == nil {
		t.Fatal("LocateRoot() unexpectedly found root")
	}
}

func TestExecuteDryRunAndReplacementSafety(t *testing.T) {
	root := projectFixture(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	mustWrite(t, outside, []byte(templateModule), 0o644)
	if err := os.Symlink(outside, filepath.Join(root, "linked.txt")); err != nil {
		t.Fatal(err)
	}
	options := validOptions()
	options.DryRun = true
	result, err := Execute(root, options)
	if err != nil {
		t.Fatalf("dry-run Execute() error = %v", err)
	}
	wantChanged := []string{".env.example", "README.md", "cmd/init-project/main.go", "cmd/init-project/main_test.go", "go.mod", "internal/example/example.go"}
	if !reflect.DeepEqual(result.ChangedFiles, wantChanged) {
		t.Fatalf("dry-run changed = %v, want %v", result.ChangedFiles, wantChanged)
	}
	assertFile(t, filepath.Join(root, "go.mod"), "module gin-admin-api\n")

	options.DryRun = false
	result, err = Execute(root, options)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !reflect.DeepEqual(result.ChangedFiles, wantChanged) {
		t.Fatalf("changed = %v, want %v", result.ChangedFiles, wantChanged)
	}
	assertFile(t, filepath.Join(root, "go.mod"), "module example.com/acme/admin-api\n")
	assertFile(t, filepath.Join(root, "internal/example/example.go"), "package example\nimport \"example.com/acme/admin-api/internal/config\"\n")
	assertFile(t, filepath.Join(root, "README.md"), "# Acme Admin API\n")
	assertFile(t, filepath.Join(root, ".env.example"), "DB_DSN=acme_admin\nREDIS_KEY_PREFIX=acme_admin:\n")
	assertFile(t, filepath.Join(root, ".env"), "JWT_SECRET=gin-admin-api-Gin Admin API-gin_admin:\n")
	assertFile(t, filepath.Join(root, "credentials.json"), `{"secret":"gin-admin-api"}`+"\n")
	assertFile(t, filepath.Join(root, ".git", "config"), "gin-admin-api Gin Admin API gin_admin:\n")
	assertFile(t, filepath.Join(root, "internal", "projectinit", "projectinit.go"), "const template = \"gin-admin-api\"\n")
	assertFile(t, filepath.Join(root, "cmd", "init-project", "main_test.go"), "const expected = \"example.com/acme/admin-api\"\n")
	assertFile(t, outside, templateModule)
	binary, err := os.ReadFile(filepath.Join(root, "logo.bin"))
	if err != nil || !reflect.DeepEqual(binary, []byte{0, 1, 2, 3, 0, 'g', 'o'}) {
		t.Fatalf("binary = %v, %v", binary, err)
	}
	info, err := os.Stat(filepath.Join(root, "README.md"))
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("README mode = %v, %v", info.Mode().Perm(), err)
	}

	second, err := Execute(root, options)
	if err != nil || len(second.ChangedFiles) != 0 {
		t.Fatalf("second Execute() = %+v, %v", second, err)
	}
}

func TestBinaryDetection(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		content []byte
		binary  bool
	}{
		{"extension", "image.png", []byte("text"), true},
		{"nul", "unknown", []byte{'a', 0, 'b'}, true},
		{"invalid utf8", "unknown", []byte{0xff}, true},
		{"control over one percent", "unknown", append([]byte{1, 1}, []byte(strings.Repeat("a", 98))...), true},
		{"control exactly one percent", "unknown", append([]byte{1}, []byte(strings.Repeat("a", 99))...), false},
		{"empty", "unknown", nil, false},
		{"text", "unknown", []byte("你好\n"), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isBinary(test.content, test.path); got != test.binary {
				t.Fatalf("isBinary() = %v, want %v", got, test.binary)
			}
		})
	}
}

func TestSensitiveFileDetection(t *testing.T) {
	for _, path := range []string{
		".env", ".env.production", "server.pem", "client.p12", "id_ed25519.pub",
		"credentials.json", "my-secrets-backup.txt", "private_key.backup", "acme-private-key-old",
	} {
		if !isSensitiveFile(path) {
			t.Errorf("isSensitiveFile(%q) = false", path)
		}
	}
	for _, path := range []string{".env.example", "README.md", "secretary.txt", "public-key.txt"} {
		if isSensitiveFile(path) {
			t.Errorf("isSensitiveFile(%q) = true", path)
		}
	}
}

func TestIgnoredProjectSource(t *testing.T) {
	for _, path := range []string{
		"internal/projectinit/projectinit.go", "internal/projectinit/projectinit_test.go",
	} {
		if !ignoredProjectSource(path) {
			t.Errorf("ignoredProjectSource(%q) = false", path)
		}
	}
	for _, path := range []string{"cmd/init-project/main.go", "cmd/init-project/main_test.go"} {
		if ignoredProjectSource(path) {
			t.Fatalf("%s must be rewritten so its module import remains buildable", path)
		}
	}
}

func TestReplacementOrderMatchesNodeInitializer(t *testing.T) {
	options := validOptions()
	options.RedisPrefix = "new_gin_admin:"
	got := replaceTemplateValues("gin_admin: gin-admin-api Gin Admin API gin_admin", options)
	// The database token runs last, including inside a prior replacement target.
	want := "new_acme_admin: example.com/acme/admin-api Acme Admin API acme_admin"
	if got != want {
		t.Fatalf("replaceTemplateValues() = %q, want %q", got, want)
	}
}

func TestComposeDefaultsAreRewrittenForInitializedProject(t *testing.T) {
	options := validOptions()
	input := `MYSQL_DATABASE: "${COMPOSE_MYSQL_DATABASE:-gin_admin}"
DB_DSN: "${COMPOSE_DB_DSN:-${COMPOSE_MYSQL_USER:-gin_admin}:${COMPOSE_MYSQL_PASSWORD:-gin_admin}@tcp(mysql:3306)/${COMPOSE_MYSQL_DATABASE:-gin_admin}}"
REDIS_KEY_PREFIX: "${REDIS_KEY_PREFIX:-gin_admin:}"
APP_NAME: "${APP_NAME:-Gin Admin API}"
ADMIN_JWT_ISSUER: "${ADMIN_JWT_ISSUER:-gin-admin-api}"
ADMIN_JWT_AUDIENCE: "${ADMIN_JWT_AUDIENCE:-gin-admin-api-admin}"
MEMBER_JWT_ISSUER: "${MEMBER_JWT_ISSUER:-gin-admin-api}"
MEMBER_JWT_AUDIENCE: "${MEMBER_JWT_AUDIENCE:-gin-admin-api-member}"
context: ./gin-admin-api
`
	got := replaceWorkspaceComposeValues(input, options)
	for _, want := range []string{
		`COMPOSE_MYSQL_DATABASE:-acme_admin`,
		`COMPOSE_MYSQL_USER:-acme_admin`,
		`COMPOSE_MYSQL_PASSWORD:-acme_admin`,
		`REDIS_KEY_PREFIX:-acme_admin:`,
		`APP_NAME:-Acme Admin API`,
		`ADMIN_JWT_ISSUER:-example.com/acme/admin-api`,
		`ADMIN_JWT_AUDIENCE:-example.com/acme/admin-api-admin`,
		`MEMBER_JWT_ISSUER:-example.com/acme/admin-api`,
		`MEMBER_JWT_AUDIENCE:-example.com/acme/admin-api-member`,
		`context: ./gin-admin-api`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rewritten compose content missing %q:\n%s", want, got)
		}
	}
}

func TestExecuteRewritesWorkspaceEnvironmentTemplate(t *testing.T) {
	workspace := t.TempDir()
	root := filepath.Join(workspace, "gin-admin-api")
	populateProjectFixture(t, root)
	mustWrite(t, filepath.Join(workspace, "compose.yaml"), []byte("build:\n  context: ./gin-admin-api\nAPP_NAME: \"${APP_NAME:-Gin Admin API}\"\nMYSQL_DATABASE: \"${COMPOSE_MYSQL_DATABASE:-gin_admin}\"\nREDIS_KEY_PREFIX: \"${REDIS_KEY_PREFIX:-gin_admin:}\"\nADMIN_JWT_ISSUER: \"${ADMIN_JWT_ISSUER:-gin-admin-api}\"\n"), 0o644)
	mustWrite(t, filepath.Join(workspace, ".env.example"), []byte("APP_NAME='Gin Admin API'\nCOMPOSE_MYSQL_DATABASE=gin_admin\nREDIS_KEY_PREFIX=gin_admin:\nADMIN_JWT_ISSUER=gin-admin-api\n"), 0o644)

	result, err := Execute(root, validOptions())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !containsString(result.ChangedFiles, "../.env.example") {
		t.Fatalf("changed files = %v, want ../.env.example", result.ChangedFiles)
	}
	if !containsString(result.ChangedFiles, "../compose.yaml") {
		t.Fatalf("changed files = %v, want ../compose.yaml", result.ChangedFiles)
	}
	assertFile(t, filepath.Join(workspace, ".env.example"), "APP_NAME='Acme Admin API'\nCOMPOSE_MYSQL_DATABASE=acme_admin\nREDIS_KEY_PREFIX=acme_admin:\nADMIN_JWT_ISSUER=example.com/acme/admin-api\n")
	assertFile(t, filepath.Join(workspace, "compose.yaml"), "build:\n  context: ./gin-admin-api\nAPP_NAME: \"${APP_NAME:-Acme Admin API}\"\nMYSQL_DATABASE: \"${COMPOSE_MYSQL_DATABASE:-acme_admin}\"\nREDIS_KEY_PREFIX: \"${REDIS_KEY_PREFIX:-acme_admin:}\"\nADMIN_JWT_ISSUER: \"${ADMIN_JWT_ISSUER:-example.com/acme/admin-api}\"\n")
}

func projectFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	populateProjectFixture(t, root)
	return root
}

func populateProjectFixture(t *testing.T, root string) {
	t.Helper()
	for _, directory := range []string{
		"internal/example", "internal/projectinit", "cmd/init-project", ".git", "vendor/dependency",
	} {
		mustMkdir(t, filepath.Join(root, directory))
	}
	mustWrite(t, filepath.Join(root, "go.mod"), []byte("module gin-admin-api\n"), 0o644)
	mustWrite(t, filepath.Join(root, "internal/example/example.go"), []byte("package example\nimport \"gin-admin-api/internal/config\"\n"), 0o644)
	mustWrite(t, filepath.Join(root, "README.md"), []byte("# Gin Admin API\n"), 0o640)
	mustWrite(t, filepath.Join(root, ".env.example"), []byte("DB_DSN=gin_admin\nREDIS_KEY_PREFIX=gin_admin:\n"), 0o644)
	mustWrite(t, filepath.Join(root, ".env"), []byte("JWT_SECRET=gin-admin-api-Gin Admin API-gin_admin:\n"), 0o600)
	mustWrite(t, filepath.Join(root, "credentials.json"), []byte(`{"secret":"gin-admin-api"}`+"\n"), 0o600)
	mustWrite(t, filepath.Join(root, ".git/config"), []byte("gin-admin-api Gin Admin API gin_admin:\n"), 0o644)
	mustWrite(t, filepath.Join(root, "vendor/dependency/value.txt"), []byte(templateModule), 0o644)
	mustWrite(t, filepath.Join(root, "internal/projectinit/projectinit.go"), []byte("const template = \"gin-admin-api\"\n"), 0o644)
	mustWrite(t, filepath.Join(root, "cmd/init-project/main.go"), []byte("import \"gin-admin-api/internal/projectinit\"\n"), 0o644)
	mustWrite(t, filepath.Join(root, "cmd/init-project/main_test.go"), []byte("const expected = \"gin-admin-api\"\n"), 0o644)
	mustWrite(t, filepath.Join(root, "logo.bin"), []byte{0, 1, 2, 3, 0, 'g', 'o'}, 0o644)
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path string, content []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, content, mode); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != want {
		t.Fatalf("%s = %q, want %q", path, content, want)
	}
}

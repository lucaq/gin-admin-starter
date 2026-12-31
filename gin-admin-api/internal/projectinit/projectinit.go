package projectinit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	templateModule       = "gin-admin-api"
	templateDisplayName  = "Gin Admin API"
	templateDatabaseName = "gin_admin"
	templateRedisPrefix  = "gin_admin:"
)

var (
	modulePattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~+/-]*$`)
	databaseNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	redisPrefixPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,127}$`)
	privateKeyExtension = regexp.MustCompile(`(?i)\.(?:key|pem|p12|pfx|jks|keystore)$`)
	sensitiveExactName  = regexp.MustCompile(`(?i)^(?:id_(?:rsa|dsa|ecdsa|ed25519)|credentials?|secrets?|private[-_.]?key)(?:\..*)?$`)
	sensitiveNameToken  = regexp.MustCompile(`(?i)(?:^|[-_.])(?:credentials?|secrets?|private[-_]?key)(?:[-_.]|$)`)
)

var ignoredDirectories = map[string]struct{}{
	".git": {}, ".idea": {}, ".vscode": {}, "vendor": {},
	"bin": {}, "dist": {}, "coverage": {}, "tmp": {},
}

var binaryExtensions = map[string]struct{}{
	".7z": {}, ".a": {}, ".avi": {}, ".bin": {}, ".bmp": {}, ".class": {},
	".db": {}, ".dll": {}, ".dylib": {}, ".eot": {}, ".exe": {}, ".gif": {},
	".gz": {}, ".ico": {}, ".jar": {}, ".jpeg": {}, ".jpg": {}, ".mov": {},
	".mp3": {}, ".mp4": {}, ".o": {}, ".otf": {}, ".pdf": {}, ".png": {},
	".so": {}, ".sqlite": {}, ".tar": {}, ".ttf": {}, ".webm": {}, ".webp": {},
	".woff": {}, ".woff2": {}, ".zip": {},
}

var ignoredSourcePrefixes = []string{
	"internal/projectinit/",
}

type Options struct {
	Help         bool
	DryRun       bool
	ModuleName   string
	DisplayName  string
	DatabaseName string
	RedisPrefix  string
}

type Result struct {
	ChangedFiles []string
}

type pendingChange struct {
	path         string
	relativePath string
	content      []byte
	mode         fs.FileMode
}

func Usage() string {
	return `用法：
  go run ./cmd/init-project \
    --module example.com/acme/admin-api \
    --name "Acme Admin API" \
    --database-name acme_admin \
    --redis-prefix acme_admin: [--dry-run]

兼容参数：--service-name 可代替 --name。`
}

func ParseArguments(arguments []string) (Options, error) {
	values := make(map[string]string)
	options := Options{}
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		switch argument {
		case "--dry-run":
			options.DryRun = true
			continue
		case "--help", "-h":
			options.Help = true
			return options, nil
		}
		if !strings.HasPrefix(argument, "--") {
			return Options{}, fmt.Errorf("未知参数：%s", argument)
		}
		key := strings.TrimPrefix(argument, "--")
		if index+1 >= len(arguments) || strings.HasPrefix(arguments[index+1], "--") {
			return Options{}, fmt.Errorf("参数 --%s 缺少值", key)
		}
		if _, exists := values[key]; exists {
			return Options{}, fmt.Errorf("参数 --%s 重复", key)
		}
		values[key] = arguments[index+1]
		index++
	}

	allowed := map[string]struct{}{
		"module": {}, "name": {}, "service-name": {}, "database-name": {}, "redis-prefix": {},
	}
	for key := range values {
		if _, exists := allowed[key]; !exists {
			return Options{}, fmt.Errorf("未知参数：--%s", key)
		}
	}
	if _, hasName := values["name"]; hasName {
		if _, hasServiceName := values["service-name"]; hasServiceName {
			return Options{}, errors.New("--name 与 --service-name 只能使用一个")
		}
	}
	options.ModuleName = values["module"]
	options.DisplayName = values["name"]
	if options.DisplayName == "" {
		options.DisplayName = values["service-name"]
	}
	options.DatabaseName = values["database-name"]
	options.RedisPrefix = values["redis-prefix"]
	return options, nil
}

func Validate(options Options) error {
	missing := make([]string, 0, 4)
	if options.ModuleName == "" {
		missing = append(missing, "--module")
	}
	if options.DisplayName == "" {
		missing = append(missing, "--name")
	}
	if options.DatabaseName == "" {
		missing = append(missing, "--database-name")
	}
	if options.RedisPrefix == "" {
		missing = append(missing, "--redis-prefix")
	}
	if len(missing) > 0 {
		return fmt.Errorf("必须提供 %s", strings.Join(missing, "、"))
	}
	if !modulePattern.MatchString(options.ModuleName) || strings.Contains(options.ModuleName, "//") {
		return errors.New("项目 Go module 名称格式不合法")
	}
	if strings.HasSuffix(options.ModuleName, "/") {
		return errors.New("项目 Go module 名称格式不合法")
	}
	for _, part := range strings.Split(options.ModuleName, "/") {
		if part == "." || part == ".." {
			return errors.New("项目 Go module 名称格式不合法")
		}
	}
	if hasControlCharacter(options.DisplayName) || strings.TrimSpace(options.DisplayName) != options.DisplayName || utf16Length(options.DisplayName) > 100 {
		return errors.New("显示名必须是 1 到 100 个无控制字符的字符，且首尾不能有空白")
	}
	if !databaseNamePattern.MatchString(options.DatabaseName) {
		return errors.New("数据库名只能使用小写字母、数字和下划线，并以字母开头")
	}
	if !redisPrefixPattern.MatchString(options.RedisPrefix) {
		return errors.New("项目 Redis 前缀只能使用字母、数字、冒号、点、下划线和连字符")
	}
	return nil
}

// LocateRoot searches each start path and its ancestors for the template root.
// Passing explicit starts keeps tests and embedded callers independent of cwd.
func LocateRoot(starts ...string) (string, error) {
	visited := make(map[string]struct{})
	for _, start := range starts {
		if strings.TrimSpace(start) == "" {
			continue
		}
		absolute, err := filepath.Abs(start)
		if err != nil {
			continue
		}
		info, err := os.Stat(absolute)
		if err == nil && !info.IsDir() {
			absolute = filepath.Dir(absolute)
		}
		for candidate := filepath.Clean(absolute); ; candidate = filepath.Dir(candidate) {
			if _, seen := visited[candidate]; !seen {
				visited[candidate] = struct{}{}
				if isTemplateRoot(candidate) {
					return candidate, nil
				}
			}
			parent := filepath.Dir(candidate)
			if parent == candidate {
				break
			}
		}
	}
	return "", errors.New("无法定位模板根目录；请在模板目录内运行命令")
}

func Execute(root string, options Options) (Result, error) {
	if err := Validate(options); err != nil {
		return Result{}, err
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return Result{}, fmt.Errorf("解析模板根目录：%w", err)
	}
	info, err := os.Stat(absoluteRoot)
	if err != nil || !info.IsDir() {
		return Result{}, errors.New("模板根目录不存在或不是目录")
	}
	files, err := collectFiles(absoluteRoot, absoluteRoot)
	if err != nil {
		return Result{}, err
	}
	files = append(files, workspaceConfigFiles(absoluteRoot)...)
	workspaceComposePath := filepath.Join(filepath.Dir(absoluteRoot), "compose.yaml")
	changes := make([]pendingChange, 0)
	for _, path := range files {
		info, err := os.Lstat(path)
		if err != nil {
			return Result{}, fmt.Errorf("检查文件 %s：%w", normalizedRelative(absoluteRoot, path), err)
		}
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return Result{}, fmt.Errorf("读取文件 %s：%w", normalizedRelative(absoluteRoot, path), err)
		}
		if isBinary(content, path) {
			continue
		}
		updated := replaceTemplateValues(string(content), options)
		if filepath.Clean(path) == filepath.Clean(workspaceComposePath) || path == filepath.Join(filepath.Dir(absoluteRoot), "compose.worker.yaml") {
			updated = replaceWorkspaceComposeValues(string(content), options)
		}
		if updated == string(content) {
			continue
		}
		changes = append(changes, pendingChange{
			path: path, relativePath: normalizedRelative(absoluteRoot, path),
			content: []byte(updated), mode: info.Mode(),
		})
	}
	result := Result{ChangedFiles: make([]string, 0, len(changes))}
	for _, change := range changes {
		result.ChangedFiles = append(result.ChangedFiles, change.relativePath)
	}
	if options.DryRun {
		return result, nil
	}
	for _, change := range changes {
		if err := atomicWrite(change.path, change.content, change.mode); err != nil {
			return result, fmt.Errorf("写入文件 %s：%w", change.relativePath, err)
		}
	}
	return result, nil
}

// workspaceConfigFiles returns only known root configuration files. Compose
// uses a field-aware replacement because ./gin-admin-api is a directory path,
// not the Go module name selected by the user.
func workspaceConfigFiles(backendRoot string) []string {
	workspaceRoot := filepath.Dir(backendRoot)
	composePath := filepath.Join(workspaceRoot, "compose.yaml")
	composeContent, err := os.ReadFile(composePath)
	if err != nil || !strings.Contains(string(composeContent), "context: ./gin-admin-api") {
		return nil
	}
	paths := []string{composePath}
	worker := filepath.Join(workspaceRoot, "compose.worker.yaml")
	if info, err := os.Lstat(worker); err == nil && info.Mode().IsRegular() {
		paths = append(paths, worker)
	}
	environmentPath := filepath.Join(workspaceRoot, ".env.example")
	info, err := os.Lstat(environmentPath)
	if err == nil && info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		paths = append(paths, environmentPath)
	}
	return paths
}

func collectFiles(root, directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("读取目录 %s：%w", normalizedRelative(root, directory), err)
	}
	sort.Slice(entries, func(left, right int) bool { return entries[left].Name() < entries[right].Name() })
	files := make([]string, 0)
	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if entry.IsDir() {
			if _, ignored := ignoredDirectories[entry.Name()]; ignored {
				continue
			}
			nested, err := collectFiles(root, path)
			if err != nil {
				return nil, err
			}
			files = append(files, nested...)
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("检查文件 %s：%w", normalizedRelative(root, path), err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		relativePath := normalizedRelative(root, path)
		if ignoredProjectSource(relativePath) || isSensitiveFile(path) {
			continue
		}
		files = append(files, path)
	}
	return files, nil
}

func ignoredProjectSource(relativePath string) bool {
	for _, prefix := range ignoredSourcePrefixes {
		if strings.HasPrefix(relativePath, prefix) {
			return true
		}
	}
	return false
}

func isSensitiveFile(path string) bool {
	lower := strings.ToLower(filepath.Base(path))
	if lower == ".env" || (strings.HasPrefix(lower, ".env.") && lower != ".env.example") {
		return true
	}
	return privateKeyExtension.MatchString(lower) || sensitiveExactName.MatchString(lower) || sensitiveNameToken.MatchString(lower)
}

func isBinary(content []byte, path string) bool {
	if _, binary := binaryExtensions[strings.ToLower(filepath.Ext(path))]; binary {
		return true
	}
	sampleLength := len(content)
	if sampleLength > 8192 {
		sampleLength = 8192
	}
	sample := content[:sampleLength]
	if strings.IndexByte(string(sample), 0) >= 0 || !utf8.Valid(sample) {
		return true
	}
	controls := 0
	for _, value := range sample {
		if value < 9 || (value > 13 && value < 32) {
			controls++
		}
	}
	return len(sample) > 0 && float64(controls)/float64(len(sample)) > 0.01
}

func replaceTemplateValues(content string, options Options) string {
	replacements := [][2]string{
		{templateRedisPrefix, options.RedisPrefix},
		{templateModule, options.ModuleName},
		{templateDisplayName, options.DisplayName},
		{templateDatabaseName, options.DatabaseName},
	}
	result := content
	for _, replacement := range replacements {
		result = strings.ReplaceAll(result, replacement[0], replacement[1])
	}
	return result
}

func replaceWorkspaceComposeValues(content string, options Options) string {
	replacements := [][2]string{
		{`APP_NAME: "${APP_NAME:-` + templateDisplayName + `}"`, `APP_NAME: "${APP_NAME:-` + options.DisplayName + `}"`},
		{`ADMIN_JWT_ISSUER: "${ADMIN_JWT_ISSUER:-` + templateModule + `}"`, `ADMIN_JWT_ISSUER: "${ADMIN_JWT_ISSUER:-` + options.ModuleName + `}"`},
		{`ADMIN_JWT_AUDIENCE: "${ADMIN_JWT_AUDIENCE:-` + templateModule + `-admin}"`, `ADMIN_JWT_AUDIENCE: "${ADMIN_JWT_AUDIENCE:-` + options.ModuleName + `-admin}"`},
		{`MEMBER_JWT_ISSUER: "${MEMBER_JWT_ISSUER:-` + templateModule + `}"`, `MEMBER_JWT_ISSUER: "${MEMBER_JWT_ISSUER:-` + options.ModuleName + `}"`},
		{`MEMBER_JWT_AUDIENCE: "${MEMBER_JWT_AUDIENCE:-` + templateModule + `-member}"`, `MEMBER_JWT_AUDIENCE: "${MEMBER_JWT_AUDIENCE:-` + options.ModuleName + `-member}"`},
		{templateRedisPrefix, options.RedisPrefix},
		{templateDatabaseName, options.DatabaseName},
	}
	result := content
	for _, replacement := range replacements {
		result = strings.ReplaceAll(result, replacement[0], replacement[1])
	}
	return result
}

func atomicWrite(path string, content []byte, mode fs.FileMode) (returnErr error) {
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".init-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() {
		if returnErr != nil {
			_ = temporary.Close()
		}
		_ = os.Remove(temporaryPath)
	}()
	preservedMode := mode.Perm() | mode&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky)
	if err := temporary.Chmod(preservedMode); err != nil {
		return err
	}
	if _, err := temporary.Write(content); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return nil
}

func normalizedRelative(root, path string) string {
	relativePath, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(relativePath)
}

func isTemplateRoot(path string) bool {
	goMod, err := os.Stat(filepath.Join(path, "go.mod"))
	if err != nil || !goMod.Mode().IsRegular() {
		return false
	}
	for _, directory := range []string{filepath.Join("cmd", "init-project"), filepath.Join("internal", "projectinit")} {
		info, err := os.Stat(filepath.Join(path, directory))
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

func hasControlCharacter(value string) bool {
	for _, character := range value {
		if character <= 0x1f || character == 0x7f {
			return true
		}
	}
	return false
}

func utf16Length(value string) int {
	return len(utf16.Encode([]rune(value)))
}

// Command schema-review renders a read-only guide to the SQL migrations.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pressly/goose/v3"
)

const output = "docs/schema-review.sql"
const baseline = 5

// Only presentation order and descriptions live here. All SQL comes from Up.
type table struct{ name, description string }

var sections = []struct {
	title  string
	tables []table
}{
	{"后台组织", []table{
		{"admin_departments", "部门树。parent_id 指向上级部门，根部门没有上级。"},
		{"admin_jobs", "岗位目录。岗位可分配给多名员工。"},
	}},
	{"后台员工", []table{
		{"admin_users", "员工账号。主部门必填，同时记录账号状态、登录锁定和软删除时间。"},
		{"admin_user_jobs", "员工与岗位的多对多关系。"},
	}},
	{"角色与权限（RBAC）", []table{
		{"admin_roles", "角色级别和数据范围。CUSTOM 对应下方的自定义部门范围。"},
		{"admin_permission_nodes", "权限树。目录和菜单定义路由，操作节点以 permission_code 标识按钮权限。"},
		{"admin_user_roles", "员工可以拥有多个角色。"},
		{"admin_role_permissions", "角色获授的目录、菜单和操作节点。"},
		{"admin_role_scope_departments", "自定义数据范围内，角色可以访问的部门。"},
		{"casbin_rule", "Casbin 策略表。可根据员工角色和角色权限重建。"},
	}},
	{"后台会话", []table{
		{"admin_sessions", "按员工记录会话、刷新令牌摘要、过期和撤销时间。"},
	}},
	{"后台审计", []table{
		{"admin_login_logs", "登录结果。未匹配到员工时也能记录用户名和失败原因。"},
		{"admin_operation_logs", "按请求追踪操作人、资源、变更前后内容和操作结果。"},
	}},
	{"数据字典", []table{
		{"admin_dictionary_types", "字典类型。业务通过唯一编码查找一组选项。"},
		{"admin_dictionary_items", "字典选项。同一类型内取值唯一，可设置排序、颜色和默认项。"},
	}},
	{"前台会员", []table{
		{"app_members", "会员账号独立于后台员工。会员会话只保存在 Redis。"},
	}},
}

var seedTitles = map[int64]string{
	2: "示例组织、岗位、超级管理员角色、工作台和系统管理权限。首个员工账号由 admin bootstrap 创建。",
	3: "系统监控目录、在线用户和操作日志菜单，以及对应的超级管理员授权。",
	4: "用户性别字典、系统管理下的字典菜单和操作权限，以及对应的超级管理员授权。",
}

type block struct{ source, sql string }

func (b block) write(out *strings.Builder, description string) {
	fmt.Fprintf(out, "\n-- %s\n-- 来源 %s\n/*\n%s\n*/\n", description, b.source, b.sql)
}

func main() {
	data, err := generate("migrations")
	if err == nil {
		err = os.WriteFile(output, data, 0644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("已生成", output, "（仅供审阅，初始化请用 make migrate-up）")
}

func generate(dir string) ([]byte, error) {
	migrations, err := goose.CollectMigrations(dir, 0, goose.MaxVersion)
	if err != nil {
		return nil, err
	}
	for v := 1; v <= baseline; v++ {
		if len(migrations) < v || migrations[v-1].Version != int64(v) {
			return nil, fmt.Errorf("缺少迁移 %05d", v)
		}
	}
	tables := make(map[string]block)
	var seeds, later strings.Builder
	for _, m := range migrations {
		data, err := os.ReadFile(m.Source)
		if err != nil {
			return nil, err
		}
		source := filepath.Base(m.Source)
		if strings.ContainsAny(source, "\r\n") {
			return nil, fmt.Errorf("迁移文件名不能包含换行符 %q", source)
		}
		up, err := upSQL(string(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", source, err)
		}
		// Later migrations may depend on earlier data. Never move them into the baseline.
		if m.Version > baseline {
			block{source, up}.write(&later, fmt.Sprintf("迁移 %05d", m.Version))
			continue
		}
		// In 00001–00005 each CREATE TABLE occupies one paragraph before any seed data.
		for strings.HasPrefix(up, "CREATE TABLE ") {
			ddl, rest, _ := strings.Cut(up, "\n\n")
			name := strings.Fields(ddl)[2]
			if !strings.HasSuffix(ddl, ";") || tables[name].sql != "" {
				return nil, fmt.Errorf("%s: 建表语句不完整或重复 %s", source, name)
			}
			tables[name] = block{source, ddl}
			up = strings.TrimSpace(rest)
		}
		title, hasSeeds := seedTitles[m.Version]
		if hasSeeds != (up != "") {
			return nil, fmt.Errorf("%s: 初始数据与分组不匹配", source)
		}
		if hasSeeds {
			block{source, up}.write(&seeds, title)
		}
	}

	var out strings.Builder
	out.WriteString("-- MySQL 新库初始化总览（仅供审阅和导出，禁止直接导入或取消注释执行）\n")
	out.WriteString("-- 在后端目录运行 make schema-review 重新生成。请勿手改。\n")
	out.WriteString("-- 初始化和升级统一使用 make migrate-up。只有迁移命令会记录 Goose 版本。\n")
	out.WriteString("\n-- 关系速览\n")
	out.WriteString("--   员工归属一个主部门，可兼任多个岗位。角色决定员工的权限和数据范围。\n")
	out.WriteString("--   后台会话和审计日志关联员工。前台会员使用独立账号。\n")
	out.WriteString("--   先列出表结构，再列出初始数据。每个 SQL 块上方标明源迁移文件。\n")
	for i, s := range sections {
		fmt.Fprintf(&out, "\n-- ===== %02d  %s =====\n", i+1, s.title)
		for _, t := range s.tables {
			b, ok := tables[t.name]
			if !ok {
				return nil, fmt.Errorf("缺少表 %s", t.name)
			}
			b.write(&out, t.description)
			delete(tables, t.name)
		}
	}
	if len(tables) != 0 {
		return nil, fmt.Errorf("有 %d 张表未分组", len(tables))
	}
	fmt.Fprintf(&out, "\n-- ===== %02d  初始数据（按迁移顺序） =====\n%s", len(sections)+1, seeds.String())
	if later.Len() > 0 {
		fmt.Fprintf(&out, "\n-- ===== %02d  后续变更（按迁移顺序） =====\n%s", len(sections)+2, later.String())
	}
	return []byte(out.String()), nil
}

func upSQL(raw string) (string, error) {
	body, ok := strings.CutPrefix(strings.ReplaceAll(raw, "\r\n", "\n"), "-- +goose Up\n")
	up, _, _ := strings.Cut(body, "\n-- +goose Down\n")
	up = strings.TrimSpace(up)
	if !ok || up == "" || strings.Contains(up, "+goose") {
		return "", fmt.Errorf("仅支持普通 Goose Up 段")
	}
	if strings.Contains(up, "/*") || strings.Contains(up, "*/") {
		return "", fmt.Errorf("SQL 含块注释标记，无法安全生成审阅稿")
	}
	return up, nil
}

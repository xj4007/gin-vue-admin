package ast

import (
	"os"
	"path/filepath"
	"testing"
)

// requireFixture 检查测试依赖的文件是否存在，不存在就跳过。
//
// utils/ast 里的注入测试都基于真实文件：它们要 parse、注入、再格式化回去，
// 用临时构造的文件测不出真实场景的问题。
//
// 但 GVA 的示例插件目录 plugin/gva 不随仓库分发，所以这些测试在
// 没有该目录的环境里会直接报「文件不存在」，甚至因为拿到 nil 的 AST 而空指针崩溃。
// 跳过比失败合理——这不是代码有问题，是缺测试素材。
func requireFixture(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Skipf("测试素材不存在，跳过: %s", path)
	}
}

// copyFixture 把真实文件复制到测试临时目录，返回副本路径。
//
// ast 包的注入测试会「解析 → 往 AST 里插代码 → 写回文件」，
// 如果直接操作仓库里的真实文件，一旦某个用例失败没回滚，
// 就会把 server/initialize/gorm_biz.go、plugin/register.go 这类文件改脏，
// 下次编译直接报「imported and not used」。
//
// 所有注入类测试都应该在副本上跑。
func copyFixture(t *testing.T, src string) string {
	t.Helper()
	if _, err := os.Stat(src); err != nil {
		t.Skipf("测试素材不存在，跳过: %s", src)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("读取测试素材失败 %s: %v", src, err)
	}
	dst := filepath.Join(t.TempDir(), filepath.Base(src))
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatalf("写入临时副本失败 %s: %v", dst, err)
	}
	return dst
}

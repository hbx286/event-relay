package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const SwagVersion = "v2.0.0-rc6"

func main() {
	// 定义 CLI 参数
	swagger := flag.Bool("swagger", false, "生成 OpenAPI 文档")

	// 解析命令行参数
	flag.Parse()

	switch {
	case *swagger:
		if err := generateSwagger(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		flag.Usage()
	}
}

// 获取 Swagger 需要扫描的 Go 包目录
func getSearchDirs() (string, error) {
	// 获取项目根目录（要求从项目根目录执行 CLI）
	root, err := os.Getwd()
	if err != nil {
		return "", err
	}

	// 获取项目中所有有效的 Go 包目录
	cmd := exec.Command(
		"go", "list",
		"-f", "{{.Dir}}",
		"./...",
	)

	cmd.Stderr = os.Stderr

	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("获取 Go 包目录失败: %w", err)
	}

	// 全局 API 注解所在目录必须放在第一位
	dirs := []string{"./cmd/server"}

	for _, dir := range strings.Split(string(output), "\n") {
		dir = strings.TrimSpace(dir)

		if dir == "" {
			continue
		}

		// 将绝对路径转换为相对路径
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return "", err
		}

		// 统一路径分隔符
		rel = filepath.ToSlash(rel)

		// 排除不需要扫描的目录
		switch {
		case rel == "cmd/server":
			continue
		case rel == "cmd/cli",
			strings.HasPrefix(rel, "cmd/cli/"):
			continue
		case rel == "docs",
			strings.HasPrefix(rel, "docs/"):
			continue
		}

		dirs = append(dirs, "./"+rel)
	}

	// 转换为 Swaggo 所需的逗号分隔格式
	return strings.Join(dirs, ","), nil
}

// 生成 OpenAPI 3.1 文档
func generateSwagger() error {
	// 动态获取扫描目录
	searchDirs, err := getSearchDirs()
	if err != nil {
		return err
	}

	fmt.Println("Swagger 扫描目录:", searchDirs)

	cmd := exec.Command(
		"go",
		"run",
		"github.com/swaggo/swag/v2/cmd/swag@"+SwagVersion,
		"init",
		"-d", searchDirs,
		"-g", "main.go",
		"--parseInternal",
		"--v3.1",
		"--outputTypes", "json,yaml",
		"-o", "./docs",
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

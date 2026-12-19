package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"gin-admin-api/internal/projectinit"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(arguments []string) int {
	options, err := projectinit.ParseArguments(arguments)
	if err != nil {
		printFailure(err)
		return 1
	}
	if options.Help {
		fmt.Println(projectinit.Usage())
		return 0
	}
	if err := projectinit.Validate(options); err != nil {
		printFailure(err)
		return 1
	}

	starts := make([]string, 0, 3)
	if workingDirectory, err := os.Getwd(); err == nil {
		starts = append(starts, workingDirectory)
	}
	if executable, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(executable))
	}
	if _, sourceFile, _, ok := runtime.Caller(0); ok {
		starts = append(starts, filepath.Dir(sourceFile))
	}
	root, err := projectinit.LocateRoot(starts...)
	if err != nil {
		printFailure(err)
		return 1
	}
	result, err := projectinit.Execute(root, options)
	if err != nil {
		printFailure(err)
		return 1
	}
	if options.DryRun {
		fmt.Printf("DRY-RUN：将修改 %d 个文件：\n", len(result.ChangedFiles))
		for _, path := range result.ChangedFiles {
			fmt.Printf("- %s\n", path)
		}
		fmt.Println("未写入任何文件。")
		return 0
	}
	fmt.Printf("已将 %d 个文件初始化为 %s（%s）。\n", len(result.ChangedFiles), options.ModuleName, options.DisplayName)
	fmt.Println("请运行 gofmt -w cmd internal、go mod tidy、go test ./... 和 make check。")
	return 0
}

func printFailure(err error) {
	fmt.Fprintf(os.Stderr, "初始化失败：%v\n", err)
	fmt.Fprintln(os.Stderr, projectinit.Usage())
}

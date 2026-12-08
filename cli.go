package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/esrrhs/fuckbaiduyun/internal/job"
)

func wantsCLI(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "encrypt", "decrypt", "upgrade", "help", "-h", "--help", "-help":
		return true
	default:
		return strings.HasPrefix(args[0], "-")
	}
}

func runCLI(args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" || args[0] == "-help" {
		printCLIUsage(os.Stdout)
		return 0
	}

	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	inPath := fs.String("in", "", "输入目录")
	outPath := fs.String("out", "", "输出目录")
	pass := fs.String("pass", "", "密码（必填）")
	split := fs.String("split", "不拆", "切分大小：不拆 / 1G / 4G / 10G / 20G")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}

	var mode job.Mode
	switch cmd {
	case "encrypt":
		mode = job.ModeEncrypt
	case "decrypt":
		mode = job.ModeDecrypt
	case "upgrade":
		mode = job.ModeUpgrade
	default:
		fmt.Fprintf(os.Stderr, "未知命令：%s\n\n", cmd)
		printCLIUsage(os.Stderr)
		return 2
	}

	if strings.TrimSpace(*inPath) == "" || strings.TrimSpace(*outPath) == "" {
		fmt.Fprintln(os.Stderr, "必须指定 -in 与 -out")
		return 2
	}
	if *pass == "" {
		fmt.Fprintln(os.Stderr, "密码不能为空（-pass）")
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	p := &job.Progress{}
	errCh := make(chan error, 1)
	go func() {
		errCh <- job.Run(ctx, p, *inPath, *outPath, mode, *pass, parseSplit(*split))
	}()

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-errCh:
			if err == nil {
				fmt.Println("完成")
				return 0
			}
			if errors.Is(err, job.ErrCanceled) {
				fmt.Fprintln(os.Stderr, "已取消")
				return 130
			}
			fmt.Fprintln(os.Stderr, err)
			return 1
		case <-ticker.C:
			jd, jt := p.Jobs()
			fd, ft := p.File()
			cur := p.CurrentFile()
			if jt > 0 || cur != "" {
				fmt.Fprintf(os.Stderr, "\r任务 %d/%d  文件 %d/%d  %s", jd, jt, fd, ft, cur)
			}
		}
	}
}

func printCLIUsage(w io.Writer) {
	fmt.Fprintf(w, `fuckbaiduyun v%s — 百度网盘本地加解密

无参数启动图形界面。命令行用法：

  fuckbaiduyun encrypt  -in <目录> -out <目录> -pass <密码> [-split 不拆|1G|4G|10G|20G]
  fuckbaiduyun decrypt  -in <目录> -out <目录> -pass <密码>
  fuckbaiduyun upgrade  -in <目录> -out <目录> -pass <密码> [-split 不拆|1G|4G|10G|20G]

upgrade 把旧格式加密文件转为带校验头的新格式，只写输出目录，不改输入。
`, Version)
}

package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/esrrhs/fuckbaiduyun/internal/appcfg"
	"github.com/esrrhs/fuckbaiduyun/internal/job"
)

func runGUI() {
	a := app.NewWithID("com.esrrhs.fuckbaiduyun")
	a.SetIcon(appIcon())
	w := a.NewWindow("fuck baiduyun v" + Version)

	exeDir := "."
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}

	input := widget.NewEntry()
	input.SetText(exeDir)
	output := widget.NewEntry()
	pass := widget.NewPasswordEntry()
	rememberPass := widget.NewCheck("记住密码", nil)
	rememberPass.SetChecked(true)

	split := widget.NewSelect([]string{"不拆", "1G", "4G", "10G", "20G"}, nil)
	split.SetSelected("1G")
	doSel := widget.NewSelect([]string{"加密", "解密", "升级格式"}, nil)
	doSel.SetSelected("加密")

	cur := widget.NewProgressBar()
	curf := widget.NewProgressBar()
	fileName := widget.NewLabel("")
	fileName.Wrapping = fyne.TextTruncate

	pickDir := func(target *widget.Entry) {
		dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			if uri == nil {
				return
			}
			target.SetText(uri.Path())
		}, w)
	}

	inputButton := widget.NewButton("选择", func() { pickDir(input) })
	outputButton := widget.NewButton("选择", func() { pickDir(output) })

	var setRunning func(bool)
	var fuckButton *widget.Button
	var cancelButton *widget.Button
	var cancelJob context.CancelFunc

	swapButton := widget.NewButton("交换", func() {
		tmp := input.Text
		input.SetText(output.Text)
		output.SetText(tmp)
		switch doSel.Selected {
		case "加密":
			doSel.SetSelected("解密")
		case "解密":
			doSel.SetSelected("加密")
		}
	})

	controls := []*widget.Entry{input, output, pass}
	buttons := []*widget.Button{inputButton, outputButton, swapButton}
	selects := []*widget.Select{split, doSel}

	setRunning = func(running bool) {
		if running {
			for _, c := range controls {
				c.Disable()
			}
			for _, b := range buttons {
				b.Disable()
			}
			for _, s := range selects {
				s.Disable()
			}
			rememberPass.Disable()
			fuckButton.Disable()
			cancelButton.Enable()
			return
		}
		for _, c := range controls {
			c.Enable()
		}
		for _, b := range buttons {
			b.Enable()
		}
		for _, s := range selects {
			s.Enable()
		}
		rememberPass.Enable()
		fuckButton.Enable()
		cancelButton.Disable()
	}

	cancelButton = widget.NewButton("取消", func() {
		if cancelJob != nil {
			cancelJob()
		}
	})
	cancelButton.Disable()

	saveConfig := func(inPath, outPath, key string) {
		cfgPath, err := appcfg.DefaultPath()
		gConfig.Split = split.Selected
		gConfig.Do = doSel.Selected
		gConfig.Input = inPath
		gConfig.Output = outPath
		gConfig = appcfg.WithRememberPass(gConfig, rememberPass.Checked)
		if rememberPass.Checked {
			gConfig.Pass = key
		}
		if err != nil {
			dialog.ShowError(errors.New("保存配置失败："+err.Error()), w)
			return
		}
		if err := appcfg.Save(cfgPath, gConfig); err != nil {
			dialog.ShowError(errors.New("保存配置失败："+err.Error()), w)
		}
	}

	fuckButton = widget.NewButton("GO", func() {
		inPath := strings.TrimSpace(input.Text)
		outPath := strings.TrimSpace(output.Text)
		key := pass.Text
		if inPath == "" || outPath == "" {
			dialog.ShowInformation("提示", "请选择输入和输出目录", w)
			return
		}
		if key == "" {
			dialog.ShowInformation("提示", "密码不能为空", w)
			return
		}

		saveConfig(inPath, outPath, key)

		setRunning(true)
		cur.SetValue(0)
		curf.SetValue(0)
		fileName.SetText("")

		splitBytes := parseSplit(split.Selected)
		mode := selectedMode(doSel.Selected)
		p := &job.Progress{}

		ctx, cancel := context.WithCancel(context.Background())
		cancelJob = cancel

		stop := make(chan struct{})
		go func() {
			t := time.NewTicker(100 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					jd, jt := p.Jobs()
					fd, ft := p.File()
					name := p.CurrentFile()
					fyne.Do(func() {
						if jt > 0 {
							cur.SetValue(float64(jd) / float64(jt))
						}
						if ft > 0 {
							curf.SetValue(float64(fd) / float64(ft))
						}
						if name != "" {
							fileName.SetText(name)
						}
					})
				}
			}
		}()

		go func() {
			defer close(stop)
			defer cancel()
			err := job.Run(ctx, p, inPath, outPath, mode, key, splitBytes)
			fyne.Do(func() {
				if err == nil {
					cur.SetValue(1)
					curf.SetValue(1)
				}
				setRunning(false)
				cancelJob = nil
				if err == nil {
					dialog.ShowInformation("完成", "ok", w)
					return
				}
				if errors.Is(err, job.ErrCanceled) {
					dialog.ShowInformation("已取消", "任务已取消", w)
					return
				}
				dialog.ShowError(err, w)
			})
		}()
	})

	form := container.New(&colGrid{cols: 3},
		widget.NewLabel("输入："), input, inputButton,
		widget.NewLabel("输出："), output, outputButton,
		widget.NewLabel("密码："), pass, swapButton,
		rememberPass, widget.NewLabel(""), widget.NewLabel(""),
		split, doSel, container.NewGridWithColumns(2, fuckButton, cancelButton),
	)
	content := container.NewVBox(
		form,
		container.NewBorder(nil, nil, widget.NewLabel("任务："), nil, cur),
		container.NewBorder(nil, nil, widget.NewLabel("当前文件："), nil, curf),
		fileName,
	)

	cfgPath, err := appcfg.DefaultPath()
	if err != nil {
		log.Printf("config path: %v", err)
	} else {
		lg, lerr := appcfg.LoadWithMigration(cfgPath, appcfg.LegacyPath())
		if lerr != nil {
			log.Printf("load config: %v", lerr)
			dialog.ShowError(errors.New("读取配置失败："+lerr.Error()), w)
		}
		if lg != nil {
			gConfig = *lg
			if gConfig.Do != "" {
				doSel.SetSelected(gConfig.Do)
			}
			if gConfig.Split != "" {
				split.SetSelected(gConfig.Split)
			}
			if gConfig.Input != "" {
				input.SetText(gConfig.Input)
			}
			if gConfig.Output != "" {
				output.SetText(gConfig.Output)
			}
			rememberPass.SetChecked(gConfig.ShouldRememberPass())
			if gConfig.ShouldRememberPass() && gConfig.Pass != "" {
				pass.SetText(gConfig.Pass)
			}
		}
	}

	w.SetPadded(true)
	w.SetContent(content)
	w.Resize(fyne.NewSize(620, content.MinSize().Height+theme.Padding()*2))
	w.SetFixedSize(true)
	w.ShowAndRun()
}

func selectedMode(s string) job.Mode {
	switch s {
	case "解密":
		return job.ModeDecrypt
	case "升级格式":
		return job.ModeUpgrade
	default:
		return job.ModeEncrypt
	}
}

func parseSplit(s string) int64 {
	if s == "不拆" || s == "" {
		return 0
	}
	gb, err := strconv.Atoi(strings.TrimSuffix(s, "G"))
	if err != nil {
		return 0
	}
	return int64(gb) * 1000 * 1000 * 1000
}

// colGrid 三列对齐：左右列按最宽控件定宽，中间列拉伸，同一行等高。
type colGrid struct {
	cols int
}

func (g *colGrid) minColRow(objects []fyne.CanvasObject) (colW []float32, rowH []float32) {
	cols := g.cols
	if cols < 1 {
		cols = 3
	}
	rows := (len(objects) + cols - 1) / cols
	colW = make([]float32, cols)
	rowH = make([]float32, rows)
	for i, o := range objects {
		if o == nil || !o.Visible() {
			continue
		}
		m := o.MinSize()
		c := i % cols
		r := i / cols
		if m.Width > colW[c] {
			colW[c] = m.Width
		}
		if m.Height > rowH[r] {
			rowH[r] = m.Height
		}
	}
	return
}

func (g *colGrid) MinSize(objects []fyne.CanvasObject) fyne.Size {
	colW, rowH := g.minColRow(objects)
	pad := theme.Padding()
	var w, h float32
	for i, cw := range colW {
		w += cw
		if i > 0 {
			w += pad
		}
	}
	for i, rh := range rowH {
		h += rh
		if i > 0 {
			h += pad
		}
	}
	return fyne.NewSize(w, h)
}

func (g *colGrid) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	cols := g.cols
	if cols < 1 {
		cols = 3
	}
	colW, rowH := g.minColRow(objects)
	pad := theme.Padding()
	var minW float32
	for i, cw := range colW {
		minW += cw
		if i > 0 {
			minW += pad
		}
	}
	if extra := size.Width - minW; extra > 0 && len(colW) >= 2 {
		colW[1] += extra
	}
	y := float32(0)
	for r, rh := range rowH {
		x := float32(0)
		for c := 0; c < cols; c++ {
			i := r*cols + c
			if i >= len(objects) {
				break
			}
			if o := objects[i]; o != nil {
				o.Move(fyne.NewPos(x, y))
				o.Resize(fyne.NewSize(colW[c], rh))
			}
			x += colW[c] + pad
		}
		y += rh + pad
	}
}

var gConfig appcfg.Config

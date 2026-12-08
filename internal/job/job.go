package job

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func canceled(ctx context.Context) error {
	if ctx != nil && ctx.Err() != nil {
		return ErrCanceled
	}
	return nil
}

func getallfiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func pathsOverlap(a, b string) bool {
	a, err1 := filepath.Abs(a)
	b, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return strings.Contains(a, b) || strings.Contains(b, a)
	}
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if strings.EqualFold(a, b) {
		return true
	}
	sep := string(os.PathSeparator)
	al := strings.ToLower(a + sep)
	bl := strings.ToLower(b + sep)
	return strings.HasPrefix(al, bl) || strings.HasPrefix(bl, al)
}

func skipName(name string) bool {
	base := filepath.Base(name)
	return strings.HasPrefix(base, "fuckbaiduyun")
}

func isEncryptedMain(name string) bool {
	base := filepath.Base(name)
	return strings.HasSuffix(base, encSuffix)
}

func isEncryptedSplit(name string) bool {
	matched, _ := filepath.Match("*"+encSuffix+".*", filepath.Base(name))
	return matched
}

func laterPartsExist(mainPath string, missingPart int) bool {
	if missingPart < 1 {
		return false
	}
	matches, err := filepath.Glob(mainPath + ".*")
	if err != nil {
		return false
	}
	prefix := mainPath + "."
	missingIdx := missingPart - 1
	for _, m := range matches {
		suf := strings.TrimPrefix(m, prefix)
		n, convErr := strconv.Atoi(suf)
		if convErr != nil || n < 0 {
			continue
		}
		if n > missingIdx {
			return true
		}
	}
	return false
}

func partPath(mainPath string, part int) string {
	if part == 0 {
		return mainPath
	}
	return mainPath + "." + strconv.Itoa(part-1)
}

// Mode 表示任务类型。
type Mode int

const (
	// ModeEncrypt 加密明文文件。
	ModeEncrypt Mode = iota
	// ModeDecrypt 解密加密文件。
	ModeDecrypt
	// ModeUpgrade 将旧格式加密文件转为带校验头的新格式（不修改输入）。
	ModeUpgrade
)

// Do 对 input 目录执行加密或解密，结果写入 output。
// split 为切分字节数，0 表示不拆分。ctx 取消时停止并返回 ErrCanceled。
func Do(ctx context.Context, p *Progress, input, output string, encrypting bool, key string, split int64) error {
	mode := ModeEncrypt
	if !encrypting {
		mode = ModeDecrypt
	}
	return Run(ctx, p, input, output, mode, key, split)
}

// Run 按 mode 处理目录。
func Run(ctx context.Context, p *Progress, input, output string, mode Mode, key string, split int64) error {
	if p == nil {
		p = &Progress{}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if key == "" {
		return ErrEmptyPassword
	}

	input = filepath.Clean(input)
	output = filepath.Clean(output)

	log.Printf("start input=%s output=%s mode=%d split=%d", input, output, mode, split)

	if err := canceled(ctx); err != nil {
		return err
	}
	if pathsOverlap(input, output) {
		return ErrOverlap
	}

	log.Printf("get all file begin %s", input)
	files, err := getallfiles(input)
	if err != nil {
		return err
	}
	log.Printf("get all file done %d", len(files))

	done := make(map[string]struct{})
	if err := loadDone(output, done); err != nil {
		return err
	}
	log.Printf("loadDone %d", len(done))

	var jobtotal int32
	for _, ss := range files {
		if skipName(ss) {
			continue
		}
		switch mode {
		case ModeEncrypt:
			if !isEncryptedMain(ss) && !isEncryptedSplit(ss) {
				jobtotal++
			}
		case ModeDecrypt, ModeUpgrade:
			if isEncryptedMain(ss) {
				jobtotal++
			}
		}
	}
	p.jobsTotal.Store(jobtotal)
	log.Printf("all job file jobtotal %d", jobtotal)

	for _, ss := range files {
		if err := canceled(ctx); err != nil {
			return err
		}
		if skipName(ss) {
			continue
		}
		switch mode {
		case ModeEncrypt:
			if isEncryptedMain(ss) || isEncryptedSplit(ss) {
				continue
			}
			if err := fuck(ctx, p, key, split, ss, done, input, output); err != nil {
				return err
			}
		case ModeDecrypt:
			if !isEncryptedMain(ss) {
				continue
			}
			if err := defuck(ctx, p, key, ss, done, input, output); err != nil {
				return err
			}
		case ModeUpgrade:
			if !isEncryptedMain(ss) {
				continue
			}
			if err := upgradeOne(ctx, p, key, split, ss, done, input, output); err != nil {
				return err
			}
		}
	}

	if err := canceled(ctx); err != nil {
		return err
	}
	return delDone(output)
}

func defuck(ctx context.Context, p *Progress, key, ss string, done map[string]struct{}, input, output string) error {
	ss = filepath.Clean(ss)
	p.setCurrentFile(ss)
	log.Printf("start back : %s", ss)

	if _, ok := done[ss]; ok {
		n := p.jobsDone.Add(1)
		log.Printf("end back skip done : %d/%d %s", n, p.jobsTotal.Load(), ss)
		return nil
	}
	if err := canceled(ctx); err != nil {
		return err
	}

	rel, err := filepath.Rel(input, ss)
	if err != nil {
		return err
	}
	outputss := filepath.Join(output, strings.TrimSuffix(rel, encSuffix))
	if outputss == ss {
		return fmt.Errorf("%w：%s", ErrSamePath, ss)
	}
	if err := os.MkdirAll(filepath.Dir(outputss), 0755); err != nil {
		return err
	}

	if err := verifyPasswordIfHeader(ss, key); err != nil {
		return err
	}

	ofile, err := os.OpenFile(outputss, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	removeOutput := true
	defer func() {
		_ = ofile.Close()
		if removeOutput {
			_ = os.Remove(outputss)
		}
	}()
	bufferedWriter := bufio.NewWriter(ofile)
	hasher := sha256.New()

	hdr, err := processParts(ctx, ss, key, p, func(plain []byte) error {
		if _, werr := hasher.Write(plain); werr != nil {
			return werr
		}
		n, werr := bufferedWriter.Write(plain)
		if werr != nil {
			return werr
		}
		if n != len(plain) {
			return fmt.Errorf("写入大小不一致 %d %d", len(plain), n)
		}
		return bufferedWriter.Flush()
	})
	if err != nil {
		return err
	}

	if err := bufferedWriter.Flush(); err != nil {
		return err
	}
	if err := ofile.Close(); err != nil {
		return err
	}

	if hdr != nil && !bytes.Equal(hasher.Sum(nil), hdr.PlainSHA256[:]) {
		return fmt.Errorf("%w：%s", ErrCorrupt, ss)
	}

	removeOutput = false
	n := p.jobsDone.Add(1)
	done[ss] = struct{}{}
	if err := saveDone(output, ss); err != nil {
		return err
	}
	log.Printf("end back : %d/%d %s", n, p.jobsTotal.Load(), ss)
	return nil
}

func verifyPasswordIfHeader(path, key string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	hdr, err := tryReadHeader(f)
	if err != nil {
		return err
	}
	if hdr == nil {
		return nil
	}
	if !validVerifier(key, hdr.Salt[:], hdr.Verifier[:]) {
		return ErrWrongPassword
	}
	return nil
}

func processParts(ctx context.Context, mainPath, key string, p *Progress, handle func([]byte) error) (*fileHeader, error) {
	var hdr *fileHeader
	partsRead := 0
	part := 0
	for {
		if err := canceled(ctx); err != nil {
			return hdr, err
		}
		path := partPath(mainPath, part)
		ifile, err := os.Open(path)
		if err != nil {
			if part == 0 || !os.IsNotExist(err) {
				return hdr, err
			}
			if laterPartsExist(mainPath, part) {
				return hdr, fmt.Errorf("缺少分片：%s", path)
			}
			if hdr != nil && partsRead < int(hdr.PartCount) {
				return hdr, fmt.Errorf("缺少分片：期望 %d 个，实际 %d 个（缺 %s）", hdr.PartCount, partsRead, path)
			}
			return hdr, nil
		}

		fi, err := ifile.Stat()
		if err != nil {
			ifile.Close()
			return hdr, err
		}

		if part == 0 {
			sniffed, herr := tryReadHeader(ifile)
			if herr != nil {
				ifile.Close()
				return nil, herr
			}
			if sniffed != nil {
				hdr = sniffed
				if !validVerifier(key, hdr.Salt[:], hdr.Verifier[:]) {
					ifile.Close()
					return hdr, ErrWrongPassword
				}
				remain := fi.Size() - int64(headerLen)
				if remain < 0 {
					remain = 0
				}
				p.fileTotal.Store(remain)
			} else {
				p.fileTotal.Store(fi.Size())
			}
		} else {
			p.fileTotal.Store(fi.Size())
		}
		p.fileDone.Store(0)
		log.Printf("start part : %s", path)

		buf := make([]byte, chunkSize)
		var readErr error
		for {
			if err := canceled(ctx); err != nil {
				ifile.Close()
				return hdr, err
			}
			n, rerr := io.ReadFull(ifile, buf)
			if n > 0 {
				p.fileDone.Add(int64(n))
				plain, derr := decrypt(buf[:n], key)
				if derr != nil {
					ifile.Close()
					return hdr, derr
				}
				if err := handle(plain); err != nil {
					ifile.Close()
					return hdr, err
				}
			}
			if rerr == nil {
				continue
			}
			if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
				break
			}
			readErr = rerr
			break
		}
		ifile.Close()
		if readErr != nil {
			return hdr, readErr
		}

		partsRead++
		if hdr != nil && partsRead >= int(hdr.PartCount) {
			return hdr, nil
		}
		part++
	}
}

func fuckverify(ctx context.Context, key, ss string, p *Progress, wantSHA256 []byte) error {
	ss = filepath.Clean(ss)
	log.Printf("start fuckverify : %s", ss)

	h := sha256.New()
	hdr, err := processParts(ctx, ss, key, p, func(plain []byte) error {
		_, werr := h.Write(plain)
		return werr
	})
	if err != nil {
		return err
	}
	sum := h.Sum(nil)
	if hdr != nil {
		if !bytes.Equal(sum, hdr.PlainSHA256[:]) {
			return fmt.Errorf("%w：%s", ErrVerifyFailed, ss)
		}
	} else if len(wantSHA256) > 0 && !bytes.Equal(sum, wantSHA256) {
		return fmt.Errorf("%w：%s", ErrVerifyFailed, ss)
	}
	log.Printf("fuckverify ok: %s", ss)
	return nil
}

func fuck(ctx context.Context, p *Progress, key string, split int64, ss string, done map[string]struct{}, input, output string) error {
	ss = filepath.Clean(ss)
	p.setCurrentFile(ss)
	log.Printf("start fuck : %s", ss)

	if _, ok := done[ss]; ok {
		n := p.jobsDone.Add(1)
		log.Printf("end fuck skip done : %d/%d %s", n, p.jobsTotal.Load(), ss)
		return nil
	}
	if err := canceled(ctx); err != nil {
		return err
	}

	ifile, err := os.Open(ss)
	if err != nil {
		return err
	}
	defer ifile.Close()

	rel, err := filepath.Rel(input, ss)
	if err != nil {
		return err
	}
	outputss := filepath.Join(output, rel)
	if outputss == ss {
		return fmt.Errorf("%w：%s", ErrSamePath, ss)
	}
	if err := os.MkdirAll(filepath.Dir(outputss), 0755); err != nil {
		return err
	}

	salt, err := newSalt()
	if err != nil {
		return err
	}
	verifier := makeVerifier(key, salt[:])

	outPath := outputss + encSuffix
	ofile, err := os.OpenFile(outPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	var bufferedWriter *bufio.Writer
	created := []string{outPath}
	removeCreated := true
	closeCurrent := func() error {
		if ofile == nil {
			return nil
		}
		if bufferedWriter != nil {
			if ferr := bufferedWriter.Flush(); ferr != nil {
				_ = ofile.Close()
				ofile = nil
				bufferedWriter = nil
				return ferr
			}
			bufferedWriter = nil
		}
		cerr := ofile.Close()
		ofile = nil
		return cerr
	}
	defer func() {
		_ = closeCurrent()
		if removeCreated {
			for _, pth := range created {
				_ = os.Remove(pth)
			}
		}
	}()

	if _, err := ofile.Write(make([]byte, headerLen)); err != nil {
		return err
	}
	bufferedWriter = bufio.NewWriter(ofile)

	fi, err := ifile.Stat()
	if err != nil {
		return err
	}
	p.fileDone.Store(0)
	p.fileTotal.Store(fi.Size())

	h := sha256.New()
	buf := make([]byte, chunkSize)
	var cur int64
	var post int
	partCount := uint32(1)

	for {
		if err := canceled(ctx); err != nil {
			return err
		}
		n, rerr := io.ReadFull(ifile, buf)
		if n > 0 {
			p.fileDone.Add(int64(n))
			if _, err := h.Write(buf[:n]); err != nil {
				return err
			}
			d, err := encrypt(buf[:n], key)
			if err != nil {
				return err
			}
			cur += int64(n)
			if split > 0 && cur > split {
				if err := closeCurrent(); err != nil {
					return err
				}
				next := outputss + encSuffix + "." + strconv.Itoa(post)
				ofile, err = os.OpenFile(next, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
				if err != nil {
					return err
				}
				created = append(created, next)
				bufferedWriter = bufio.NewWriter(ofile)
				post++
				partCount++
				cur -= split
				log.Printf("start fuck : %s", next)
			}
			wn, err := bufferedWriter.Write(d)
			if err != nil {
				return err
			}
			if wn != len(d) {
				return fmt.Errorf("写入大小不一致 %d %d", len(d), wn)
			}
			if err := bufferedWriter.Flush(); err != nil {
				return err
			}
		}
		if rerr == nil {
			continue
		}
		if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
			break
		}
		return rerr
	}

	if err := closeCurrent(); err != nil {
		return err
	}

	sum := h.Sum(nil)
	hdr := fileHeader{
		Version:   fmtVersion,
		PartCount: partCount,
	}
	hdr.Salt = salt
	copy(hdr.Verifier[:], verifier)
	copy(hdr.PlainSHA256[:], sum)

	hf, err := os.OpenFile(outPath, os.O_RDWR, 0644)
	if err != nil {
		return err
	}
	_, werr := hf.Write(packHeader(hdr))
	cerr := hf.Close()
	if werr != nil {
		return werr
	}
	if cerr != nil {
		return cerr
	}

	if err := fuckverify(ctx, key, outPath, p, sum); err != nil {
		return err
	}

	removeCreated = false
	n := p.jobsDone.Add(1)
	done[ss] = struct{}{}
	if err := saveDone(output, ss); err != nil {
		return err
	}
	log.Printf("end fuck : %d/%d %s sha256=%s parts=%d", n, p.jobsTotal.Load(), ss, hex.EncodeToString(sum), partCount)
	return nil
}

func upgradeOne(ctx context.Context, p *Progress, key string, split int64, ss string, done map[string]struct{}, input, output string) error {
	ss = filepath.Clean(ss)
	p.setCurrentFile(ss)
	log.Printf("start upgrade : %s", ss)

	if _, ok := done[ss]; ok {
		n := p.jobsDone.Add(1)
		log.Printf("end upgrade skip done : %d/%d %s", n, p.jobsTotal.Load(), ss)
		return nil
	}
	if err := canceled(ctx); err != nil {
		return err
	}

	hasNew, err := HasNewFormat(ss)
	if err != nil {
		return err
	}
	if hasNew {
		if err := verifyPasswordIfHeader(ss, key); err != nil {
			return err
		}
		n := p.jobsDone.Add(1)
		done[ss] = struct{}{}
		if err := saveDone(output, ss); err != nil {
			return err
		}
		log.Printf("end upgrade skip new-format : %d/%d %s", n, p.jobsTotal.Load(), ss)
		return nil
	}

	rel, err := filepath.Rel(input, ss)
	if err != nil {
		return err
	}
	outEnc := filepath.Join(output, rel)
	if outEnc == ss {
		return fmt.Errorf("%w：%s", ErrSamePath, ss)
	}

	tmpRoot, err := os.MkdirTemp("", "fuckbaiduyun-upgrade-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpRoot)

	plainRel := strings.TrimSuffix(rel, encSuffix)
	tmpPlain := filepath.Join(tmpRoot, "plain", plainRel)
	if err := os.MkdirAll(filepath.Dir(tmpPlain), 0755); err != nil {
		return err
	}

	// 解密到临时明文；输入目录只读，错密码不会改坏原文件。
	tmpDone := make(map[string]struct{})
	if err := defuck(ctx, p, key, ss, tmpDone, input, filepath.Join(tmpRoot, "plain")); err != nil {
		return err
	}
	// defuck 会把 jobsDone +1，升级流程后面还要加密，先回退计数。
	p.jobsDone.Add(-1)

	tmpInRoot := filepath.Join(tmpRoot, "plain")
	tmpOutRoot := filepath.Join(tmpRoot, "enc")
	encDone := make(map[string]struct{})
	if err := fuck(ctx, p, key, split, tmpPlain, encDone, tmpInRoot, tmpOutRoot); err != nil {
		return err
	}
	p.jobsDone.Add(-1)

	tmpEnc := filepath.Join(tmpOutRoot, plainRel+encSuffix)
	okNew, err := HasNewFormat(tmpEnc)
	if err != nil {
		return err
	}
	if !okNew {
		return fmt.Errorf("升级后仍不是新格式：%s", ss)
	}

	if err := os.MkdirAll(filepath.Dir(outEnc), 0755); err != nil {
		return err
	}
	if err := copyFile(tmpEnc, outEnc); err != nil {
		return err
	}
	// 复制可能的分片
	for i := 0; ; i++ {
		src := tmpEnc + "." + strconv.Itoa(i)
		if _, err := os.Stat(src); err != nil {
			if os.IsNotExist(err) {
				break
			}
			return err
		}
		if err := copyFile(src, outEnc+"."+strconv.Itoa(i)); err != nil {
			return err
		}
	}

	n := p.jobsDone.Add(1)
	done[ss] = struct{}{}
	if err := saveDone(output, ss); err != nil {
		return err
	}
	log.Printf("end upgrade : %d/%d %s", n, p.jobsTotal.Load(), ss)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

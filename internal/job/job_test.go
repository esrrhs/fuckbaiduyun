package job

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := "test-pass"
	cases := [][]byte{
		[]byte("hello"),
		bytes.Repeat([]byte{0xab}, chunkSize),
		bytes.Repeat([]byte{0xcd}, chunkSize+17),
		{},
	}
	for i, in := range cases {
		enc, err := encrypt(in, key)
		if err != nil {
			t.Fatalf("case %d encrypt: %v", i, err)
		}
		got, err := decrypt(enc, key)
		if err != nil {
			t.Fatalf("case %d decrypt: %v", i, err)
		}
		if !bytes.Equal(got, in) {
			t.Fatalf("case %d: round trip mismatch, in=%d got=%d", i, len(in), len(got))
		}
	}
}

func TestFileRoundTripWithSplit(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(filepath.Join(inDir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}

	raw := bytes.Repeat([]byte("0123456789abcdef"), chunkSize/8+100)
	src := filepath.Join(inDir, "sub", "demo.bin")
	if err := os.WriteFile(src, raw, 0644); err != nil {
		t.Fatal(err)
	}

	p := &Progress{}
	if err := Do(context.Background(), p, inDir, outDir, true, "secret", chunkSize*2); err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	enc := filepath.Join(outDir, "sub", "demo.bin"+encSuffix)
	if _, err := os.Stat(enc); err != nil {
		t.Fatalf("missing encrypted file: %v", err)
	}
	if _, err := os.Stat(enc + ".0"); err != nil {
		t.Fatalf("expected split part .0: %v", err)
	}
	hdr := mustHeader(t, enc)
	if hdr.PartCount < 2 {
		t.Fatalf("partCount = %d, want >= 2", hdr.PartCount)
	}

	p2 := &Progress{}
	if err := Do(context.Background(), p2, outDir, backDir, false, "secret", chunkSize*2); err != nil {
		t.Fatalf("decrypt: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(backDir, "sub", "demo.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatalf("decrypted content mismatch: %d vs %d", len(got), len(raw))
	}
}

func TestFileRoundTripNoSplit(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := []byte("no-split-payload")
	if err := os.WriteFile(filepath.Join(inDir, "a.txt"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, inDir, outDir, true, "k", 0); err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	enc := filepath.Join(outDir, "a.txt"+encSuffix)
	if _, err := os.Stat(enc); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(enc + ".0"); !os.IsNotExist(err) {
		t.Fatalf("should not create split part, err=%v", err)
	}
	if err := Do(context.Background(), &Progress{}, outDir, backDir, false, "k", 0); err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(backDir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatalf("got %q want %q", got, raw)
	}
}

func TestPathsOverlap(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	sub := filepath.Join(a, "sub")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(b, 0755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		x, y string
		want bool
	}{
		{a, a, true},
		{a, sub, true},
		{sub, a, true},
		{a, b, false},
		{b, a, false},
	}
	for _, tc := range cases {
		if got := pathsOverlap(tc.x, tc.y); got != tc.want {
			t.Errorf("pathsOverlap(%q, %q) = %v, want %v", tc.x, tc.y, got, tc.want)
		}
	}
	if err := Do(context.Background(), &Progress{}, a, sub, true, "k", 0); err != ErrOverlap {
		t.Fatalf("Do overlap: err=%v, want ErrOverlap", err)
	}
}

func TestResumeDone(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "keep.bin"), []byte("keep-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "skip.bin"), []byte("skip-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	skipSrc := filepath.Clean(filepath.Join(inDir, "skip.bin"))
	if err := os.WriteFile(filepath.Join(outDir, doneName), []byte(skipSrc+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := Do(context.Background(), &Progress{}, inDir, outDir, true, "k", 0); err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "keep.bin"+encSuffix)); err != nil {
		t.Fatalf("keep should be encrypted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "skip.bin"+encSuffix)); !os.IsNotExist(err) {
		t.Fatalf("skip should not be written, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, doneName)); !os.IsNotExist(err) {
		t.Fatalf("done file should be removed after success, err=%v", err)
	}
}

func TestWrongPassword(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "a.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, inDir, outDir, true, "right", 0); err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	err := Do(context.Background(), &Progress{}, outDir, backDir, false, "wrong", 0)
	if err != ErrWrongPassword {
		t.Fatalf("decrypt wrong password: err=%v, want ErrWrongPassword", err)
	}
	if names, _ := os.ReadDir(backDir); hasNonDone(names) {
		t.Fatalf("wrong password should not leave output files: %v", names)
	}
}

func TestMissingPartsNewFormat(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := bytes.Repeat([]byte("x"), chunkSize*3)
	if err := os.WriteFile(filepath.Join(inDir, "big.bin"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, inDir, outDir, true, "k", chunkSize); err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	enc := filepath.Join(outDir, "big.bin"+encSuffix)
	if _, err := os.Stat(enc + ".0"); err != nil {
		t.Fatalf("expected split: %v", err)
	}
	if err := os.Remove(enc + ".0"); err != nil {
		t.Fatal(err)
	}
	err := Do(context.Background(), &Progress{}, outDir, backDir, false, "k", chunkSize)
	if err == nil || !strings.Contains(err.Error(), "缺少分片") {
		t.Fatalf("missing part: err=%v, want 缺少分片", err)
	}
}

func TestMissingPartsLegacyGap(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "enc")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(inDir, "old.bin"+encSuffix)
	writeLegacyParts(t, main, "k", [][]byte{
		bytes.Repeat([]byte("a"), 16),
		bytes.Repeat([]byte("b"), 16),
		bytes.Repeat([]byte("c"), 16),
	})
	// 删除中间分片 .0，留下 .1，应报缺少分片而不是静默截断
	if err := os.Remove(main + ".0"); err != nil {
		t.Fatal(err)
	}
	err := Do(context.Background(), &Progress{}, inDir, backDir, false, "k", 0)
	if err == nil || !strings.Contains(err.Error(), "缺少分片") {
		t.Fatalf("legacy gap: err=%v, want 缺少分片", err)
	}
}

func TestLegacyRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "enc")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	plain := []byte("legacy-plain-text-data")
	main := filepath.Join(inDir, "old.txt"+encSuffix)
	enc, err := encrypt(plain, "legacy-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, enc, 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, inDir, backDir, false, "legacy-key", 0); err != nil {
		t.Fatalf("decrypt legacy: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(backDir, "old.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("legacy decrypt mismatch: %q", got)
	}
}

func TestDecryptRetryAfterPartialOutput(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := []byte("retry-me")
	if err := os.WriteFile(filepath.Join(inDir, "a.txt"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, inDir, outDir, true, "k", 0); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backDir, 0755); err != nil {
		t.Fatal(err)
	}
	partial := filepath.Join(backDir, "a.txt")
	if err := os.WriteFile(partial, []byte("stale-partial"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, outDir, backDir, false, "k", 0); err != nil {
		t.Fatalf("retry decrypt: %v", err)
	}
	got, err := os.ReadFile(partial)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatalf("retry got %q want %q", got, raw)
	}
}

func TestCanceledContext(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "a.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Do(ctx, &Progress{}, inDir, outDir, true, "k", 0)
	if err != ErrCanceled {
		t.Fatalf("err=%v, want ErrCanceled", err)
	}
}

func TestCancelDuringJob(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := bytes.Repeat([]byte("z"), chunkSize*8)
	if err := os.WriteFile(filepath.Join(inDir, "big.bin"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Progress{}
	go func() {
		for i := 0; i < 2000; i++ {
			if fd, ft := p.File(); ft > 0 && fd > 0 {
				cancel()
				return
			}
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()
	err := Do(ctx, p, inDir, outDir, true, "k", 0)
	if err != ErrCanceled && err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	// 机器极快时可能在取消前完成，两种结果都可接受，但若取消则不应留下完成标记
	if err == ErrCanceled {
		if _, statErr := os.Stat(filepath.Join(outDir, "big.bin"+encSuffix)); statErr == nil {
			// 半成品应被清理
			t.Fatalf("canceled encrypt left output file")
		}
	}
}

func TestCorruptNewFile(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "a.txt"), []byte("payload"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, inDir, outDir, true, "k", 0); err != nil {
		t.Fatal(err)
	}
	enc := filepath.Join(outDir, "a.txt"+encSuffix)
	data, err := os.ReadFile(enc)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) <= headerLen {
		t.Fatal("encrypted file too short")
	}
	data[len(data)-1] ^= 0xff
	if err := os.WriteFile(enc, data, 0644); err != nil {
		t.Fatal(err)
	}
	err = Do(context.Background(), &Progress{}, outDir, backDir, false, "k", 0)
	if err == nil || !strings.Contains(err.Error(), ErrCorrupt.Error()) {
		t.Fatalf("corrupt: err=%v, want %v", err, ErrCorrupt)
	}
}

func mustHeader(t *testing.T, path string) *fileHeader {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h, err := tryReadHeader(f)
	if err != nil {
		t.Fatal(err)
	}
	if h == nil {
		t.Fatal("expected new-format header")
	}
	return h
}

func writeLegacyParts(t *testing.T, mainPath, key string, parts [][]byte) {
	t.Helper()
	for i, part := range parts {
		enc, err := encrypt(part, key)
		if err != nil {
			t.Fatal(err)
		}
		path := mainPath
		if i > 0 {
			path = mainPath + "." + strconv.Itoa(i-1)
		}
		if err := os.WriteFile(path, enc, 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func hasNonDone(names []os.DirEntry) bool {
	for _, n := range names {
		if n.Name() != doneName {
			return true
		}
	}
	return false
}

func TestHeaderPackRoundTrip(t *testing.T) {
	var h fileHeader
	h.Version = fmtVersion
	h.PartCount = 3
	h.Salt[0] = 1
	h.Verifier[1] = 2
	sum := sha256.Sum256([]byte("x"))
	copy(h.PlainSHA256[:], sum[:])
	got, err := unpackHeader(packHeader(h))
	if err != nil {
		t.Fatal(err)
	}
	if got != h {
		t.Fatalf("header mismatch:\n%+v\n%+v", got, h)
	}
}

func TestEmptyPasswordRejected(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "a.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	err := Run(context.Background(), &Progress{}, inDir, outDir, ModeEncrypt, "", 0)
	if err != ErrEmptyPassword {
		t.Fatalf("err=%v, want ErrEmptyPassword", err)
	}
}

func TestUpgradeLegacyToNew(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "enc-old")
	outDir := filepath.Join(dir, "enc-new")
	backDir := filepath.Join(dir, "back")
	if err := os.MkdirAll(filepath.Join(inDir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	plain := []byte("upgrade-me-please")
	main := filepath.Join(inDir, "sub", "doc.bin"+encSuffix)
	enc, err := encrypt(plain, "pw")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, enc, 0644); err != nil {
		t.Fatal(err)
	}
	oldNew, err := HasNewFormat(main)
	if err != nil || oldNew {
		t.Fatalf("fixture should be legacy, hasNew=%v err=%v", oldNew, err)
	}

	p := &Progress{}
	if err := Run(context.Background(), p, inDir, outDir, ModeUpgrade, "pw", 0); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	outMain := filepath.Join(outDir, "sub", "doc.bin"+encSuffix)
	has, err := HasNewFormat(outMain)
	if err != nil || !has {
		t.Fatalf("upgraded should be new format: has=%v err=%v", has, err)
	}
	// 输入未被改写
	stillOld, err := HasNewFormat(main)
	if err != nil || stillOld {
		t.Fatalf("input must stay legacy: has=%v err=%v", stillOld, err)
	}
	if err := Do(context.Background(), &Progress{}, outDir, backDir, false, "pw", 0); err != nil {
		t.Fatalf("decrypt upgraded: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(backDir, "sub", "doc.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("round trip after upgrade: %q", got)
	}
}

func TestUpgradeSkipsNewFormat(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	mid := filepath.Join(dir, "mid")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "a.txt"), []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, inDir, mid, true, "k", 0); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), &Progress{}, mid, outDir, ModeUpgrade, "k", 0); err != nil {
		t.Fatalf("upgrade new: %v", err)
	}
	// 已是新格式时跳过，输出目录不应写出副本
	matches, _ := filepath.Glob(filepath.Join(outDir, "*"+encSuffix))
	if len(matches) != 0 {
		t.Fatalf("expected skip without writing, got %v", matches)
	}
}

func TestUpgradeWrongPasswordNewFormat(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	mid := filepath.Join(dir, "mid")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inDir, "a.txt"), []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Do(context.Background(), &Progress{}, inDir, mid, true, "right", 0); err != nil {
		t.Fatal(err)
	}
	err := Run(context.Background(), &Progress{}, mid, outDir, ModeUpgrade, "wrong", 0)
	if err != ErrWrongPassword {
		t.Fatalf("err=%v, want ErrWrongPassword", err)
	}
}

func TestCurrentFileSet(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(inDir, "named.bin")
	if err := os.WriteFile(src, bytes.Repeat([]byte("n"), chunkSize), 0644); err != nil {
		t.Fatal(err)
	}
	p := &Progress{}
	if err := Do(context.Background(), p, inDir, outDir, true, "k", 0); err != nil {
		t.Fatal(err)
	}
	if got := p.CurrentFile(); !strings.Contains(got, "named.bin") {
		t.Fatalf("CurrentFile=%q", got)
	}
}

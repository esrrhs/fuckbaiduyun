package job

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/rc4" //nolint:staticcheck // RC4 需与已有加密文件保持兼容
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
)

const (
	chunkSize  = 1024 * 1024
	encSuffix  = ".fuckbaiduyun"
	doneName   = "fuckbaiduyunDONE"
	magic      = "FBDY"
	fmtVersion = 1
	headerLen  = 4 + 1 + 4 + 16 + 32 + 32 // magic + ver + partCount + salt + verifier + sha256
)

var (
	// ErrCanceled 表示用户取消了任务。
	ErrCanceled = errors.New("已取消")
	// ErrOverlap 表示输入、输出目录重叠。
	ErrOverlap = errors.New("输入输出目录有重叠")
	// ErrWrongPassword 表示新格式文件的密码不正确。
	ErrWrongPassword = errors.New("密码错误")
	// ErrVerifyFailed 表示加密后回读校验失败。
	ErrVerifyFailed = errors.New("回读校验失败")
	// ErrCorrupt 表示解密后明文校验失败。
	ErrCorrupt = errors.New("文件校验失败，文件可能已损坏")
	// ErrSamePath 表示某个输入文件与输出路径相同。
	ErrSamePath = errors.New("输入与输出文件路径相同")
	// ErrEmptyPassword 表示密码为空。
	ErrEmptyPassword = errors.New("密码不能为空")
	// ErrAlreadyNewFormat 表示文件已是新格式，升级时可跳过。
	ErrAlreadyNewFormat = errors.New("已是新格式")
)

type fileHeader struct {
	Version     uint8
	PartCount   uint32
	Salt        [16]byte
	Verifier    [32]byte
	PlainSHA256 [32]byte
}

func packHeader(h fileHeader) []byte {
	buf := make([]byte, headerLen)
	copy(buf[0:4], magic)
	buf[4] = h.Version
	binary.LittleEndian.PutUint32(buf[5:9], h.PartCount)
	copy(buf[9:25], h.Salt[:])
	copy(buf[25:57], h.Verifier[:])
	copy(buf[57:89], h.PlainSHA256[:])
	return buf
}

func unpackHeader(buf []byte) (fileHeader, error) {
	var h fileHeader
	if len(buf) < headerLen {
		return h, errors.New("文件头不完整")
	}
	if string(buf[0:4]) != magic {
		return h, errors.New("文件头无效")
	}
	h.Version = buf[4]
	if h.Version != fmtVersion {
		return h, fmt.Errorf("不支持的文件版本：%d", h.Version)
	}
	h.PartCount = binary.LittleEndian.Uint32(buf[5:9])
	if h.PartCount < 1 {
		return h, errors.New("文件头中的分片数无效")
	}
	copy(h.Salt[:], buf[9:25])
	copy(h.Verifier[:], buf[25:57])
	copy(h.PlainSHA256[:], buf[57:89])
	return h, nil
}

func makeVerifier(password string, salt []byte) []byte {
	mac := hmac.New(sha256.New, []byte(password))
	mac.Write(salt)
	mac.Write([]byte("fuckbaiduyun-v1"))
	return mac.Sum(nil)
}

func validVerifier(password string, salt, verifier []byte) bool {
	return hmac.Equal(makeVerifier(password, salt), verifier)
}

func newSalt() ([16]byte, error) {
	var salt [16]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return salt, err
	}
	return salt, nil
}

// tryReadHeader 若是新格式则消耗文件头并返回；若是旧格式则把读位置恢复到开头并返回 nil。
func tryReadHeader(f *os.File) (*fileHeader, error) {
	var mag [4]byte
	n, err := io.ReadFull(f, mag[:])
	if n < 4 || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			return nil, seekErr
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if string(mag[:]) != magic {
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			return nil, seekErr
		}
		return nil, nil
	}
	rest := make([]byte, headerLen-4)
	if _, err := io.ReadFull(f, rest); err != nil {
		return nil, fmt.Errorf("文件头损坏：%w", err)
	}
	h, err := unpackHeader(append(mag[:], rest...))
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func createHash(key string) string {
	hasher := md5.New()
	hasher.Write([]byte(key))
	return hex.EncodeToString(hasher.Sum(nil))
}

func crypt(data []byte, passphrase string) ([]byte, error) {
	c, err := rc4.NewCipher([]byte(createHash(passphrase)))
	if err != nil {
		return nil, err
	}
	dst := make([]byte, len(data))
	c.XORKeyStream(dst, data)
	return dst, nil
}

func encrypt(data []byte, passphrase string) ([]byte, error) {
	return crypt(data, passphrase)
}

func decrypt(data []byte, passphrase string) ([]byte, error) {
	return crypt(data, passphrase)
}

// EncSuffix 返回加密文件后缀。
func EncSuffix() string { return encSuffix }

// HasNewFormat 判断主加密文件是否带有新格式校验头。
func HasNewFormat(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	hdr, err := tryReadHeader(f)
	if err != nil {
		return false, err
	}
	return hdr != nil, nil
}

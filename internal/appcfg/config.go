package appcfg

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// Config 保存上次使用的目录、密码和选项。
type Config struct {
	Input        string `json:"Input"`
	Output       string `json:"Output"`
	Do           string `json:"Do"`
	Split        string `json:"Split"`
	Pass         string `json:"Pass"`
	RememberPass *bool  `json:"RememberPass,omitempty"`
}

const (
	appName    = "fuckbaiduyun"
	configFile = "config.json"
	legacyName = ".fuckbaiduyun.json"
	filePerm   = 0600
	dirPerm    = 0700
)

// DefaultPath 返回用户配置目录下的配置文件路径。
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, appName, configFile), nil
}

// LegacyPath 返回旧版写在可执行文件旁边的配置路径。
func LegacyPath() string {
	exe, err := os.Executable()
	if err != nil {
		return legacyName
	}
	return filepath.Join(filepath.Dir(exe), legacyName)
}

// ShouldRememberPass 旧配置缺字段时默认记住密码。
func (c Config) ShouldRememberPass() bool {
	if c.RememberPass == nil {
		return true
	}
	return *c.RememberPass
}

// WithRememberPass 返回带 RememberPass 指针的配置副本。
func WithRememberPass(c Config, remember bool) Config {
	c.RememberPass = &remember
	if !remember {
		c.Pass = ""
	}
	return c
}

// Load 读取 path 处的配置。文件不存在时返回 nil, nil。
func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Save 以 0600 权限把配置写入 path。目录不存在时会以 0700 创建。
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, filePerm); err != nil {
		return err
	}
	if err := os.Chmod(tmp, filePerm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Chmod(path, filePerm)
	return nil
}

// LoadWithMigration 先读新路径；若不存在则尝试从 legacyPath 迁移（成功后删除旧文件）。
func LoadWithMigration(path, legacyPath string) (*Config, error) {
	c, err := Load(path)
	if err != nil {
		return nil, err
	}
	if c != nil {
		return c, nil
	}
	if legacyPath == "" || legacyPath == path {
		return nil, nil
	}
	old, err := Load(legacyPath)
	if err != nil {
		return nil, err
	}
	if old == nil {
		return nil, nil
	}
	if err := Save(path, *old); err != nil {
		return old, err
	}
	_ = os.Remove(legacyPath)
	return old, nil
}

// Package serviceprofile 是服务器画像（门牌号与口令）的唯一读写入口。
//
// 画像固定位于数据目录根下的 service-profile.json，承载监听端口与访问钥匙；平台（fast-window 宿主）
// 按同一位置与结构查看、编辑它。画像存在即为权威：服务器配置里的监听端口降级为「首次生成画像时的初值」，
// 不再决定运行期的端口与钥匙。
//
// 内容不合法时直接报错并说清原因，不静默改成默认值——那会让平台显示的口令与真正生效的口令分家。
package serviceprofile

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileName 是画像文件名，固定落在数据目录根下。
const FileName = "service-profile.json"

// 端口范围与钥匙长度上限：与平台侧校验口径一致。
const (
	portMinValue = 1
	portMaxValue = 65535
	keyMaxBytes  = 1024
	randomBytes  = 32
)

// Profile 是一份通过校验的画像：运行期只认这两个事实。
type Profile struct {
	Port int
	Key  string
}

// document 是画像文件的固定结构。
//
// 两个字段都用指针：缺字段与「字段写成了零值」必须能分开，前者是不合法，后者是取值越界。
type document struct {
	Port *int    `json:"port"`
	Key  *string `json:"key"`
}

// Path 返回画像在数据目录下的位置。
//
// 平台按同一位置读它（应用包目录下的 data/service-profile.json），因此这里是唯一一处拼路径。
func Path(dataDir string) string {
	return filepath.Join(dataDir, FileName)
}

// Load 读取并校验画像；文件缺失时错误链保留 os.ErrNotExist。
func Load(dataDir string) (Profile, error) {
	path := Path(dataDir)
	payload, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, fmt.Errorf("读取服务画像 %s 失败：%w", path, err)
	}
	return parse(path, payload)
}

// Exists 报告画像是否已落盘。
func Exists(dataDir string) bool {
	_, err := os.Stat(Path(dataDir))
	return err == nil
}

// Save 校验并落盘画像。先写临时文件再改名：半份画像比没有画像更糟。
func Save(dataDir string, profile Profile) error {
	if _, err := normalize(profile); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("创建数据目录 %s 失败：%w", dataDir, err)
	}
	payload, err := json.MarshalIndent(document{Port: &profile.Port, Key: &profile.Key}, "", "  ")
	if err != nil {
		return fmt.Errorf("生成服务画像失败：%w", err)
	}
	return writeAtomic(Path(dataDir), append(payload, '\n'))
}

// Generate 生成一把随机钥匙。
func Generate() (string, error) {
	buffer := make([]byte, randomBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("生成钥匙失败：%w", err)
	}
	return hex.EncodeToString(buffer), nil
}

// ValidatePort 校验端口取值。
func ValidatePort(port int) error {
	if port < portMinValue || port > portMaxValue {
		return fmt.Errorf("监听端口必须在 %d-%d 之间，实际为 %d", portMinValue, portMaxValue, port)
	}
	return nil
}

// ValidateKey 校验钥匙取值：去空白后非空且不超过上限。
func ValidateKey(key string) error {
	if key == "" {
		return errors.New("钥匙不能为空")
	}
	if len(key) > keyMaxBytes {
		return fmt.Errorf("钥匙过长：最多 %d 字节", keyMaxBytes)
	}
	return nil
}

func parse(path string, payload []byte) (Profile, error) {
	var doc document
	if err := json.Unmarshal(payload, &doc); err != nil {
		return Profile{}, fmt.Errorf("解析服务画像 %s 失败：%w", path, err)
	}
	if doc.Port == nil {
		return Profile{}, fmt.Errorf("服务画像 %s 缺少 port 字段（必须为 %d-%d 的整数）", path, portMinValue, portMaxValue)
	}
	if doc.Key == nil {
		return Profile{}, fmt.Errorf("服务画像 %s 缺少 key 字段", path)
	}
	profile, err := normalize(Profile{Port: *doc.Port, Key: *doc.Key})
	if err != nil {
		return Profile{}, fmt.Errorf("服务画像 %s 不合法：%w", path, err)
	}
	return profile, nil
}

// normalize 统一校验并规范化一张画像。
func normalize(profile Profile) (Profile, error) {
	if err := ValidatePort(profile.Port); err != nil {
		return Profile{}, err
	}
	key := strings.TrimSpace(profile.Key)
	if err := ValidateKey(key); err != nil {
		return Profile{}, err
	}
	return Profile{Port: profile.Port, Key: key}, nil
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败：%w", err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}

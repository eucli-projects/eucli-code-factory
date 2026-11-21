package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	seed "eucli-code-factory/internal/seed/domain"
)

// 种子目录（共享区 seeds\）中每份种子的布局：<序号>\data\ 为数据根快照，<序号>\seed.toml 为标签。
const (
	SeedFile    = "seed.toml"
	SeedDataDir = "data"
)

// seedStagingPrefix 是保存种子时临时目录名的前缀。种子先在临时目录中完整写好再改名为序号，
// 因此列出种子时跳过这类目录：它们是正在保存的种子，或保存中途失败留下的残余。
const seedStagingPrefix = ".staging-"

// Seeds 读写种子目录中的种子。
type Seeds struct{}

type seedTOML struct {
	SchemaVersion *int      `toml:"schema-version"`
	SeedVersion   string    `toml:"seed-version,omitempty"`
	Mode          string    `toml:"mode"`
	DataDigest    string    `toml:"data-digest"`
	MainCommit    string    `toml:"main-commit"`
	Created       time.Time `toml:"created"`
}

// LoadSeeds 列出种子目录 dir 中的全部种子，并校验它们。种子目录中只应有以序号命名的种子。
func (Seeds) LoadSeeds(dir string) (seed.Catalog, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return seed.Catalog{}, fmt.Errorf("读取种子目录 %s 失败：%w", dir, err)
	}
	var seeds []seed.Seed
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, seedStagingPrefix) {
			continue
		}
		n, err := strconv.Atoi(name)
		if err != nil || strconv.Itoa(n) != name || !e.IsDir() {
			return seed.Catalog{}, fmt.Errorf("种子目录 %s 中有无法识别的 %s：只应包含以序号命名的种子目录；种子禁止手改，请移走它", dir, name)
		}
		label, err := readSeedLabel(filepath.Join(dir, name))
		if err != nil {
			return seed.Catalog{}, err
		}
		seeds = append(seeds, seed.Seed{Number: n, Label: label})
	}
	c, err := seed.NewCatalog(seeds)
	if err != nil {
		return seed.Catalog{}, fmt.Errorf("种子目录 %s：%w", dir, err)
	}
	return c, nil
}

func readSeedLabel(seedDir string) (seed.Label, error) {
	var t seedTOML
	path := filepath.Join(seedDir, SeedFile)
	if err := readTOML(path, &t); err != nil {
		return seed.Label{}, fmt.Errorf("种子损坏：%w", err)
	}
	if t.SchemaVersion == nil {
		return seed.Label{}, fmt.Errorf("种子损坏：%s 缺少 schema-version", path)
	}
	data := filepath.Join(seedDir, SeedDataDir)
	if info, err := os.Stat(data); err != nil || !info.IsDir() {
		return seed.Label{}, fmt.Errorf("种子损坏：缺少数据目录 %s", data)
	}
	return seed.Label{
		Schema:      *t.SchemaVersion,
		SeedVersion: t.SeedVersion,
		Mode:        seed.GenerationMode(t.Mode),
		Digest:      t.DataDigest,
		Commit:      t.MainCommit,
		Time:        t.Created,
	}, nil
}

// CopySeedData 校验指纹后，把种子目录 dir 中第 number 号种子的数据根快照复制到 dest。dest 必须是已存在的空目录。
func (Seeds) CopySeedData(dir string, number int, dest string) error {
	seedDir := filepath.Join(dir, strconv.Itoa(number))
	src := filepath.Join(seedDir, SeedDataDir)
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return fmt.Errorf("种子 %d 的数据目录 %s 不存在", number, src)
	}
	label, err := readSeedLabel(seedDir)
	if err != nil {
		return err
	}
	if err := label.Validate(); err != nil {
		return fmt.Errorf("种子 %d 的标签不合法：%w", number, err)
	}
	actual, err := hashTree(src)
	if err != nil {
		return fmt.Errorf("校验种子 %d 数据指纹失败：%w", number, err)
	}
	if actual != label.Digest {
		return fmt.Errorf("种子 %d 已损坏或被外部修改（数据指纹不匹配：记录 %s，实际 %s）；禁止手改种子文件，可执行 eucli-cf seed rebuild 从零重铸",
			number, label.Digest, actual)
	}

	entries, err := os.ReadDir(dest)
	if err != nil {
		return fmt.Errorf("读取目录 %s 失败：%w", dest, err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("目录 %s 不为空，不能复制种子 %d：复制前应先清空", dest, number)
	}
	if err := copyTree(src, dest); err != nil {
		return fmt.Errorf("复制种子 %d 到 %s 失败：%w", number, dest, err)
	}
	return nil
}

// SaveSeed 把目录 src 的内容保存为种子目录 dir 中的种子 s，计算数据指纹并返回完整种子。同一序号的种子已存在时报错。
// 种子先在临时目录中写好数据、计算指纹并写入标签，再整体改名为序号，列出种子时不会看到不完整的种子。
func (Seeds) SaveSeed(dir string, s seed.Seed, src string) (seed.Seed, error) {
	if s.Number <= 0 {
		return seed.Seed{}, fmt.Errorf("种子序号 %d 不合法：应为正整数", s.Number)
	}
	final := filepath.Join(dir, strconv.Itoa(s.Number))
	if _, err := os.Stat(final); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return seed.Seed{}, fmt.Errorf("检查 %s 失败：%w", final, err)
		}
		return seed.Seed{}, fmt.Errorf("种子 %d 已存在：%s", s.Number, final)
	}
	staging, err := os.MkdirTemp(dir, seedStagingPrefix+"*")
	if err != nil {
		return seed.Seed{}, fmt.Errorf("在种子目录 %s 中创建临时目录失败：%w", dir, err)
	}
	saved, err := stageSeed(staging, s, src)
	if err != nil {
		return seed.Seed{}, errors.Join(err, removeStaging(staging))
	}
	if err := os.Rename(staging, final); err != nil {
		return seed.Seed{}, errors.Join(fmt.Errorf("保存种子 %d 失败：%w", s.Number, err), removeStaging(staging))
	}
	return saved, nil
}

// stageSeed 在临时目录 staging 中写入种子的数据、计算指纹并写入标签。
func stageSeed(staging string, s seed.Seed, src string) (seed.Seed, error) {
	data := filepath.Join(staging, SeedDataDir)
	if err := os.Mkdir(data, 0o755); err != nil {
		return seed.Seed{}, fmt.Errorf("创建目录 %s 失败：%w", data, err)
	}
	if err := copyTree(src, data); err != nil {
		return seed.Seed{}, fmt.Errorf("复制 %s 为种子 %d 失败：%w", src, s.Number, err)
	}
	digest, err := hashTree(data)
	if err != nil {
		return seed.Seed{}, fmt.Errorf("计算种子 %d 数据指纹失败：%w", s.Number, err)
	}
	s.Label.Digest = digest
	if err := s.Validate(); err != nil {
		return seed.Seed{}, err
	}
	schema := s.Label.Schema
	err = writeTOML(filepath.Join(staging, SeedFile), seedTOML{
		SchemaVersion: &schema,
		SeedVersion:   s.Label.SeedVersion,
		Mode:          string(s.Label.Mode),
		DataDigest:    s.Label.Digest,
		MainCommit:    s.Label.Commit,
		Created:       s.Label.Time,
	})
	if err != nil {
		return seed.Seed{}, err
	}
	return s, nil
}

// hashTree 按字典序遍历 root 下的全部目录与普通文件，计算确定性的 SHA-256 十六进制摘要。
func hashTree(root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("读取 %s 失败：%w", path, err)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("无法取得 %s 相对 %s 的路径：%w", path, root, err)
		}
		if rel == "." {
			return nil
		}
		norm := filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("读取 %s 失败：%w", path, err)
		}
		switch {
		case info.IsDir():
			_, _ = fmt.Fprintf(h, "D\x00%s\x00", norm)
			return nil
		case info.Mode().IsRegular():
			_, _ = fmt.Fprintf(h, "F\x00%s\x00%d\x00", norm, info.Size())
			f, err := os.Open(path)
			if err != nil {
				return fmt.Errorf("读取 %s 失败：%w", path, err)
			}
			_, cerr := io.Copy(h, f)
			if err := errors.Join(cerr, f.Close()); err != nil {
				return fmt.Errorf("读取 %s 失败：%w", path, err)
			}
			_, _ = h.Write([]byte{0})
			return nil
		default:
			return fmt.Errorf("无法计算 %s 的指纹：只支持普通文件与目录，实际类型为 %s", path, info.Mode().Type())
		}
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ClearStaging 删除种子目录 dir 中保存种子时残留的临时目录。只能在没有种子正在保存时调用。
func (Seeds) ClearStaging(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("读取种子目录 %s 失败：%w", dir, err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), seedStagingPrefix) {
			if err := removeStaging(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeStaging(staging string) error {
	if err := os.RemoveAll(staging); err != nil {
		return fmt.Errorf("清理临时目录 %s 失败，请手动删除：%w", staging, err)
	}
	return nil
}

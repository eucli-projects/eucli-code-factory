package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	seed "eucli-code-factory/internal/seed/domain"
)

// 种子目录（共享区 seeds\）中每份种子的布局（D14）：<序号>\data\ 为数据根快照，<序号>\seed.toml 为标签。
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
	return seed.Label{Schema: *t.SchemaVersion, Commit: t.MainCommit, Time: t.Created}, nil
}

// CopySeedData 把种子目录 dir 中第 number 号种子的数据根快照复制到 dest。dest 必须是已存在的空目录。
func (Seeds) CopySeedData(dir string, number int, dest string) error {
	src := filepath.Join(dir, strconv.Itoa(number), SeedDataDir)
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return fmt.Errorf("种子 %d 的数据目录 %s 不存在", number, src)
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

// SaveSeed 把目录 src 的内容保存为种子目录 dir 中的种子 s。同一序号的种子已存在时报错。
// 种子先在临时目录中写好数据与标签，再整体改名为序号，列出种子时不会看到不完整的种子。
func (Seeds) SaveSeed(dir string, s seed.Seed, src string) error {
	if err := s.Validate(); err != nil {
		return err
	}
	final := filepath.Join(dir, strconv.Itoa(s.Number))
	if _, err := os.Stat(final); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return fmt.Errorf("检查 %s 失败：%w", final, err)
		}
		return fmt.Errorf("种子 %d 已存在：%s", s.Number, final)
	}
	staging, err := os.MkdirTemp(dir, seedStagingPrefix+"*")
	if err != nil {
		return fmt.Errorf("在种子目录 %s 中创建临时目录失败：%w", dir, err)
	}
	if err := stageSeed(staging, s, src); err != nil {
		return errors.Join(err, removeStaging(staging))
	}
	if err := os.Rename(staging, final); err != nil {
		return errors.Join(fmt.Errorf("保存种子 %d 失败：%w", s.Number, err), removeStaging(staging))
	}
	return nil
}

// stageSeed 在临时目录 staging 中写入种子的数据与标签。
func stageSeed(staging string, s seed.Seed, src string) error {
	data := filepath.Join(staging, SeedDataDir)
	if err := os.Mkdir(data, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败：%w", data, err)
	}
	if err := copyTree(src, data); err != nil {
		return fmt.Errorf("复制 %s 为种子 %d 失败：%w", src, s.Number, err)
	}
	schema := s.Label.Schema
	return writeTOML(filepath.Join(staging, SeedFile), seedTOML{
		SchemaVersion: &schema, MainCommit: s.Label.Commit, Created: s.Label.Time,
	})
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

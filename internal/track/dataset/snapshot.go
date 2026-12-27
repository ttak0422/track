package dataset

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Snapshot reads and decodes each JSONL path once during a render or site build.
// The zero value is ready to use. Start a new Snapshot for the next operation.
// Callers share the decoded records and must treat the slice and maps as read-only.
// Validate each use separately: the same path can be requested with different kinds.
type Snapshot struct {
	mu    sync.Mutex
	files map[sourcePath]fileResult
}

// A confined read must never hit a standalone file entry or another vault's data.
type sourcePath struct {
	root string
	name string
}

type fileResult struct {
	rows []Record
	info os.FileInfo
	err  error
}

// ReadFile accepts standalone spec paths, including absolute paths.
func (s *Snapshot) ReadFile(path string) ([]Record, error) {
	full, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	file := s.read(sourcePath{name: full})
	return file.rows, file.err
}

// ReadIn confines a relative source to dir, including symlinks. The metadata
// comes from the same open file as the records, even if the name is replaced.
func (s *Snapshot) ReadIn(dir, name string) ([]Record, os.FileInfo, error) {
	if dir == "" || !filepath.IsLocal(name) {
		return nil, nil, fmt.Errorf("data source %q must be a relative path in a data directory", name)
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, nil, err
	}
	file := s.read(sourcePath{root: root, name: filepath.Clean(name)})
	return file.rows, file.info, file.err
}

func (s *Snapshot) read(path sourcePath) fileResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if file, ok := s.files[path]; ok {
		return file
	}
	if s.files == nil {
		s.files = make(map[sourcePath]fileResult)
	}
	rows, info, err := path.load()
	file := fileResult{rows, info, err}
	s.files[path] = file // keep failures too, so later blocks see the same result
	return file
}

func (p sourcePath) load() ([]Record, os.FileInfo, error) {
	var f *os.File
	var err error
	if p.root == "" {
		f, err = os.Open(p.name)
	} else {
		f, err = os.OpenInRoot(p.root, p.name)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("open data %s: %w", p.name, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("stat data %s: %w", p.name, err)
	}
	rows, err := ReadJSONL(f)
	if err != nil {
		return nil, nil, fmt.Errorf("read data %s: %w", p.name, err)
	}
	return rows, info, nil
}

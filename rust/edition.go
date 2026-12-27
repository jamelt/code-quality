package rust

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/pelletier/go-toml/v2"
	"github.com/pkg/errors"

	"codequality/config"
	"codequality/measured"
)

type cargoManifest struct {
	Package *struct {
		Edition   any    `toml:"edition"`
		Workspace string `toml:"workspace"`
	} `toml:"package"`
	Workspace *struct {
		Package struct {
			Edition string `toml:"edition"`
		} `toml:"package"`
	} `toml:"workspace"`
}

type manifests struct {
	root  *os.Root
	cache map[string]*cargoManifest
}

func editions(root string, files []measured.Source, override int) (map[string]int, error) {
	out := make(map[string]int, len(files))
	if len(files) == 0 || override != 0 {
		for _, file := range files {
			out[file.Rel] = override
		}
		return out, nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	loader := manifests{root: dir, cache: map[string]*cargoManifest{}}
	for _, file := range files {
		edition, err := loader.edition(filepath.Dir(filepath.FromSlash(file.Rel)))
		if err != nil {
			return nil, errors.Wrap(err, file.Rel)
		}
		out[file.Rel] = edition
	}
	return out, nil
}

func (m manifests) read(dir string) (*cargoManifest, error) {
	if manifest, ok := m.cache[dir]; ok {
		return manifest, nil
	}
	name := filepath.Join(dir, "Cargo.toml")
	body, err := m.root.ReadFile(name)
	if os.IsNotExist(err) {
		m.cache[dir] = nil
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrap(err, name)
	}
	var manifest cargoManifest
	if err := toml.Unmarshal(body, &manifest); err != nil {
		return nil, errors.Wrap(err, name)
	}
	m.cache[dir] = &manifest
	return &manifest, nil
}

func (m manifests) edition(dir string) (int, error) {
	for {
		manifest, err := m.read(dir)
		if err != nil {
			return 0, err
		}
		if manifest != nil && manifest.Package != nil {
			return m.packageEdition(dir, manifest)
		}
		if dir == "." {
			return 0, nil
		}
		dir = filepath.Dir(dir)
	}
}

func (m manifests) packageEdition(dir string, manifest *cargoManifest) (int, error) {
	switch edition := manifest.Package.Edition.(type) {
	case nil:
		return 2015, nil
	case string:
		return parseEdition(edition)
	case map[string]any:
		if edition["workspace"] == true {
			return m.workspaceEdition(dir, manifest.Package.Workspace)
		}
	}
	return 0, errors.Errorf("%s: invalid package.edition", filepath.Join(dir, "Cargo.toml"))
}

func (m manifests) workspaceEdition(dir, explicit string) (int, error) {
	if explicit != "" {
		dir = filepath.Join(dir, explicit)
		if filepath.IsAbs(explicit) || !filepath.IsLocal(dir) {
			return 0, errors.New("Cargo workspace is outside the repository; set rust.edition")
		}
	}
	for {
		manifest, err := m.read(dir)
		if err != nil {
			return 0, err
		}
		if manifest != nil && manifest.Workspace != nil {
			return parseEdition(manifest.Workspace.Package.Edition)
		}
		if explicit != "" || dir == "." {
			return 0, errors.New("workspace.package.edition was not found; set rust.edition")
		}
		dir = filepath.Dir(dir)
	}
}

func parseEdition(value string) (int, error) {
	edition, err := strconv.Atoi(value)
	if err != nil || !config.ValidRustEdition(edition) {
		return 0, errors.Errorf("unsupported Cargo edition %q; set rust.edition to override", value)
	}
	return edition, nil
}

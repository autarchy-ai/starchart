package code

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

var (
	// ErrAPIConfiguration reports an identifier that the model does not declare.
	ErrAPIConfiguration = errors.New("API configuration not found in the architecture model")
	// ErrAPIEmpty reports a configuration that builds no package.
	ErrAPIEmpty = errors.New("the API configuration builds no package: check its goos, goarch and tags")
)

// packageLine starts the interface of one package in an interface file.
const packageLine = "package "

// An apiSet maps the import path of each package to the lines of its interface.
type apiSet map[string][]string

// CheckAPI compares the exported API of each package with its declared
// interface, for each API configuration of the model. The file system fsys of
// the module has the interface files in the directory api next to the model at
// location. A model without API configurations needs no load. An error gives
// no findings.
func CheckAPI(ctx context.Context, dir string, m *model.Model, location string, fsys fs.FS) ([]finding.Finding, error) {
	if len(m.APIConfigurations) == 0 {
		return nil, nil
	}
	var findings []finding.Finding
	for _, c := range m.APIConfigurations {
		actual, err := loadAPI(ctx, dir, c)
		if err != nil {
			return nil, fmt.Errorf("API configuration %q: %w", c.ID, err)
		}
		name := path.Join(path.Dir(location), "api", c.ID+".txt")
		declared, err := readAPI(fsys, name)
		if err != nil {
			return nil, err
		}
		findings = append(findings, compareAPI(c.ID, name, location, actual, declared)...)
	}
	return findings, nil
}

// InspectAPI returns the actual interfaces of one API configuration in the
// format of its interface file.
func InspectAPI(ctx context.Context, dir string, m *model.Model, id string) (string, error) {
	i := slices.IndexFunc(m.APIConfigurations, func(c model.APIConfiguration) bool { return c.ID == id })
	if i < 0 {
		return "", ErrAPIConfiguration
	}
	actual, err := loadAPI(ctx, dir, m.APIConfigurations[i])
	if err != nil {
		return "", err
	}
	return formatAPI(actual), nil
}

// loadAPI loads the production packages of one configuration and renders their
// interfaces. The target, the tags and the driver do not come from the
// environment.
func loadAPI(ctx context.Context, dir string, c model.APIConfiguration) (apiSet, error) {
	config, _, err := inspectionConfig(ctx, dir, false)
	if err != nil {
		return nil, err
	}
	config.Env = append(config.Env, port{goos: c.GOOS, goarch: c.GOARCH}.settings()...)
	config.BuildFlags = []string{"-tags=" + strings.Join(c.Tags, ",")}
	config.Mode = packages.NeedName | packages.NeedFiles | packages.NeedTypes | packages.NeedModule
	roots, err := load(&config, "./...")
	if err != nil {
		return nil, err
	}
	result := make(apiSet)
	for _, p := range roots {
		if len(p.GoFiles) == 0 {
			continue
		}
		for _, file := range p.GoFiles {
			if _, err := sourcePath(config.Dir, file); err != nil {
				return nil, err
			}
		}
		result[p.PkgPath] = renderAPI(p.Types)
	}
	if len(result) == 0 {
		return nil, ErrAPIEmpty
	}
	return result, nil
}

// readAPI reads an interface file. A file that does not exist declares no
// interface, so each package of the build then gives a finding.
func readAPI(fsys fs.FS, name string) (apiSet, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the declared interfaces: %w", err)
	}
	declared, err := parseAPI(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return declared, nil
}

// parseAPI reads the text of an interface file. An error names only the line
// number, because the text can have control characters.
func parseAPI(data []byte) (apiSet, error) {
	result := make(apiSet)
	current, number := "", 0
	for raw := range bytes.SplitSeq(data, []byte("\n")) {
		number++
		line := strings.TrimRight(string(raw), "\r")
		name, header := strings.CutPrefix(line, packageLine)
		_, repeated := result[name]
		switch {
		case line == "":
		case !header && current == "":
			return nil, fmt.Errorf("line %d comes before the first package line", number)
		case !header:
			result[current] = append(result[current], line)
		case name == "":
			return nil, fmt.Errorf("line %d has no package path", number)
		case repeated:
			return nil, fmt.Errorf("line %d repeats a package", number)
		default:
			current = name
			result[current] = nil
		}
	}
	return result, nil
}

// formatAPI returns the text of an interface file, in the order of the paths.
func formatAPI(interfaces apiSet) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(interfaces)) {
		b.WriteString(packageLine + name + "\n")
		for _, line := range interfaces[name] {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

// compareAPI returns a finding for each package and each line that only one
// side has.
func compareAPI(id, file, location string, actual, declared apiSet) []finding.Finding {
	var findings []finding.Finding
	add := func(format string, args ...any) {
		findings = append(findings, finding.Finding{
			Location: file,
			Rule:     finding.ExportedAPI,
			Message:  fmt.Sprintf(format, args...),
			Fix:      fmt.Sprintf("Correct the code, or run \"starchart inspect -api %s -model %s\", review the actual interface and change the declared interface.", id, location),
		})
	}
	for name, lines := range actual {
		want, ok := declared[name]
		if !ok {
			add("package %q has no declared interface for API configuration %q", name, id)
			continue
		}
		for _, line := range without(lines, want) {
			add("package %q in API configuration %q has a line that is not declared: %s", name, id, line)
		}
		for _, line := range without(want, lines) {
			add("package %q in API configuration %q does not have the declared line: %s", name, id, line)
		}
	}
	for name := range declared {
		if _, ok := actual[name]; !ok {
			add("API configuration %q does not build the declared package %q", id, name)
		}
	}
	return findings
}

// without returns the lines that are not in other.
func without(lines, other []string) []string {
	known := make(map[string]bool, len(other))
	for _, line := range other {
		known[line] = true
	}
	return slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return known[line] })
}

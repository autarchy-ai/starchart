package code

import (
	"go/version"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// addBuildSettings records the toolchain and the build tags of a loaded build.
// A setting without evidence stays unknown.
func addBuildSettings(config *packages.Config, s *InspectionScope, query inspectionLoader) error {
	installation, err := goInstallation(config, query)
	if config.Context.Err() != nil {
		return config.Context.Err()
	}
	if err == nil {
		s.addInstallationSettings(config.Env, installation)
	}
	return nil
}

func (s *InspectionScope) addInstallationSettings(env []string, installation string) {
	if tags, err := buildTags(env, installation); err == nil {
		s.Tags = tags
	}
	if v := toolchainVersion(installation); v != "" {
		s.GoVersion = &v
	}
}

// buildTags gives the sorted -tags list of the effective GOFLAGS.
// A nil list means that another setting can add build tags.
func buildTags(env []string, installation string) ([]string, error) {
	// These settings add build tags outside a -tags list.
	for _, key := range []string{
		"GOEXPERIMENT", "GOFIPS140", "GO386", "GOAMD64", "GOARM", "GOARM64",
		"GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
	} {
		if value, err := effectiveGoSetting(env, installation, key); err != nil || value != "" {
			return nil, err
		}
	}
	flags, err := effectiveGoSetting(env, installation, goFlags)
	if err != nil {
		return nil, err
	}
	words, err := splitGoFlags(flags)
	if err != nil {
		return nil, err
	}
	tags := []string{}
	for _, word := range words {
		name, value, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-"), "=")
		switch name {
		case "race", "msan", "asan", "compiler":
			return nil, nil
		case tagsSetting:
			if tags, err = splitTags(value); err != nil {
				return nil, err
			}
		}
	}
	return tags, nil
}

// splitTags follows the go command: a space or a single quote selects the word rules.
func splitTags(value string) ([]string, error) {
	tags := strings.Split(value, ",")
	if strings.ContainsAny(value, " '") {
		var err error
		if tags, err = splitGoFlags(value); err != nil {
			return nil, err
		}
	}
	return canonicalTags(tags), nil
}

// canonicalTags sorts the tags and removes empty and repeated tags.
func canonicalTags(tags []string) []string {
	tags = slices.DeleteFunc(slices.Clone(tags), func(tag string) bool { return tag == "" })
	slices.Sort(tags)
	return append([]string{}, slices.Compact(tags)...)
}

// toolchainVersion reads the release of the Go installation.
func toolchainVersion(installation string) string {
	data, err := readGoFile(filepath.Join(installation, "VERSION"))
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(string(data), "\n")
	if !version.IsValid(name) {
		return ""
	}
	return name
}

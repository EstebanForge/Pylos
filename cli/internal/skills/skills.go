// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package skills

import (
	"embed"
	"fmt"
	"slices"
	"strings"
)

//go:embed *.md
var fs embed.FS

// List returns sorted names of all embedded CLI skills.
func List() []string {
	entries, err := fs.ReadDir(".")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			names = append(names, strings.TrimSuffix(e.Name(), ".md"))
		}
	}
	slices.Sort(names)
	return names
}

// Get returns the markdown body of an embedded CLI skill by name.
func Get(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid skill name %q", name)
	}
	data, err := fs.ReadFile(name + ".md")
	if err != nil {
		return "", fmt.Errorf("unknown skill %q (available: %s)", name, strings.Join(List(), ", "))
	}
	return string(data), nil
}

package models

import (
	"fmt"
	"path/filepath"
	"strings"
)

// EmulatorProfile is a launch recipe for one emulator and platform family.
type EmulatorProfile struct {
	ProfileID    string   `json:"profile_id"`
	EmulatorID   string   `json:"emulator_id"`
	Name         string   `json:"name"`
	Platforms    []string `json:"platforms"`
	Extensions   []string `json:"extensions"`
	Executable   string   `json:"executable,omitempty"`
	FlatpakID    string   `json:"flatpak_id,omitempty"`
	ArgsTemplate string   `json:"args_template"`
	// FolderAliases are normalized folder names mapped to this profile, such
	// as "ps2" or "playstation2". They power automatic ROM folder detection.
	FolderAliases []string `json:"folder_aliases,omitempty"`
	// Priority decides which profile wins when several support the same file.
	Priority int  `json:"priority,omitempty"`
	Builtin  bool `json:"builtin,omitempty"`
}

// Command expands the argument template for a ROM path.
func (p EmulatorProfile) Command(rom string) (string, []string, error) {
	if p.Executable == "" && p.FlatpakID == "" {
		return "", nil, fmt.Errorf("emulation: no executable configured for %s", p.Name)
	}
	args := expandProfileTemplate(p.ArgsTemplate, rom)
	if p.Executable != "" {
		return p.Executable, args, nil
	}
	return "flatpak", append([]string{"run", p.FlatpakID}, args...), nil
}

// Supports reports whether the profile accepts the given file extension.
func (p EmulatorProfile) Supports(path string) bool {
	return containsString(p.Extensions, strings.ToLower(filepath.Ext(path)))
}

// EmulatorDefinition groups an emulator with its profiles.
type EmulatorDefinition struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Executable string            `json:"executable,omitempty"`
	FlatpakID  string            `json:"flatpak_id,omitempty"`
	Profiles   []EmulatorProfile `json:"profiles"`
	Custom     bool              `json:"custom,omitempty"`
}

// Detected reports whether the emulator executable was found on this system.
func (d EmulatorDefinition) Detected() bool {
	return d.Executable != "" || d.FlatpakID != ""
}

// CustomEmulator is the user-editable payload persisted in SQLite.
type CustomEmulator struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Executable string            `json:"executable"`
	FlatpakID  string            `json:"flatpak_id"`
	Profiles   []EmulatorProfile `json:"profiles"`
}

// FindEmulatorProfile returns a profile from the catalog by its ID.
func FindEmulatorProfile(catalog []EmulatorDefinition, profileID string) (EmulatorProfile, bool) {
	for _, definition := range catalog {
		for _, profile := range definition.Profiles {
			if profile.ProfileID == profileID {
				return profile, true
			}
		}
	}
	return EmulatorProfile{}, false
}

func expandProfileTemplate(template, rom string) []string {
	if strings.TrimSpace(template) == "" {
		return []string{rom}
	}
	fields := splitProfileArgs(template)
	args := make([]string, 0, len(fields)+1)
	replaced := false
	for _, field := range fields {
		if strings.Contains(field, "{ImagePath}") || strings.Contains(field, "%ROM%") {
			replaced = true
			field = strings.ReplaceAll(field, "{ImagePath}", rom)
			field = strings.ReplaceAll(field, "%ROM%", rom)
		}
		args = append(args, field)
	}
	if !replaced {
		args = append(args, rom)
	}
	return args
}

// splitProfileArgs is a small shell-like tokenizer that honours single and
// double quotes. It does not execute a shell, so templates cannot expand
// variables.
func splitProfileArgs(value string) []string {
	var result []string
	var current strings.Builder
	quote := rune(0)
	escaped := false
	flush := func() {
		if current.Len() > 0 {
			result = append(result, current.String())
			current.Reset()
		}
	}
	for _, char := range value {
		if escaped {
			current.WriteRune(char)
			escaped = false
			continue
		}
		switch {
		case char == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if char == quote {
				quote = 0
			} else {
				current.WriteRune(char)
			}
		case char == '\'' || char == '"':
			quote = char
		case char == ' ' || char == '\t' || char == '\n':
			flush()
		default:
			current.WriteRune(char)
		}
	}
	flush()
	return result
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

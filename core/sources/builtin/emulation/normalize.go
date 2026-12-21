package emulation

import (
	"fmt"
	"strings"
)

// NormalizeCustom validates a user-defined emulator before it is persisted.
func NormalizeCustom(def EmulatorDefinition) (EmulatorDefinition, error) {
	return normalizeCustom(def)
}

func normalizeCustom(def EmulatorDefinition) (EmulatorDefinition, error) {
	def.ID = normalizeID(def.ID)
	if def.ID == "" {
		return EmulatorDefinition{}, fmt.Errorf("emulation: emulator id is required")
	}
	def.Name = strings.TrimSpace(def.Name)
	if def.Name == "" {
		def.Name = def.ID
	}
	def.Executable = strings.TrimSpace(def.Executable)
	def.FlatpakID = strings.TrimSpace(def.FlatpakID)
	if def.Executable == "" && def.FlatpakID == "" {
		return EmulatorDefinition{}, fmt.Errorf("emulation: inform an executable or a Flatpak ID")
	}
	if len(def.Profiles) == 0 {
		return EmulatorDefinition{}, fmt.Errorf("emulation: at least one profile is required")
	}
	seen := make(map[string]bool)
	profiles := make([]EmulatorProfile, 0, len(def.Profiles))
	for index, profile := range def.Profiles {
		profile.EmulatorID = def.ID
		profile.ProfileID = strings.TrimSpace(profile.ProfileID)
		if profile.ProfileID == "" {
			profile.ProfileID = fmt.Sprintf("%s:%d", def.ID, index+1)
		}
		if seen[profile.ProfileID] {
			return EmulatorDefinition{}, fmt.Errorf("emulation: duplicate profile id %q", profile.ProfileID)
		}
		seen[profile.ProfileID] = true
		profile.Name = strings.TrimSpace(profile.Name)
		if profile.Name == "" {
			profile.Name = def.Name
		}
		if profile.Executable == "" {
			profile.Executable = def.Executable
		}
		if profile.FlatpakID == "" {
			profile.FlatpakID = def.FlatpakID
		}
		profile.Extensions = normalizeExtensions(profile.Extensions)
		if len(profile.Extensions) == 0 {
			return EmulatorDefinition{}, fmt.Errorf("emulation: profile %q needs at least one extension", profile.Name)
		}
		profile.Platforms = normalizeList(profile.Platforms)
		if profile.ArgsTemplate == "" {
			profile.ArgsTemplate = `"{ImagePath}"`
		}
		if len(profile.FolderAliases) == 0 {
			for _, platform := range profile.Platforms {
				profile.FolderAliases = append(profile.FolderAliases, normalizeAlias(platform))
			}
		}
		profile.FolderAliases = normalizeList(profile.FolderAliases)
		profile.Priority = 100 + index
		profile.Builtin = false
		profiles = append(profiles, profile)
	}
	def.Profiles = profiles
	def.Custom = true
	return def, nil
}

func normalizeID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			builder.WriteRune(char)
		case char == '-' || char == '_' || char == '.':
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

func normalizeAlias(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(value)
}

func normalizeExtensions(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		if !strings.HasPrefix(value, ".") {
			value = "." + value
		}
		if !contains(result, value) {
			result = append(result, value)
		}
	}
	return result
}

func normalizeList(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !contains(result, value) {
			result = append(result, value)
		}
	}
	return result
}

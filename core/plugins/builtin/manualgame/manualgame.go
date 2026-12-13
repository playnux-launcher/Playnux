// Package manualgame prepares game records added from a local executable.
package manualgame

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/playnux/core/game"
)

const (
	LaunchAutomatic = "auto"
	LaunchCustom    = "custom"
)

// Input describes a local game before it is added to the library. Arguments
// are individual command-line arguments; they are never shell-expanded.
type Input struct {
	Executable       string   `json:"executable"`
	Name             string   `json:"name"`
	LaunchMode       string   `json:"launch_mode"`
	Command          string   `json:"command"`
	Arguments        []string `json:"arguments"`
	WorkingDirectory string   `json:"working_directory"`
}

// Candidate is an executable the user can choose while adding a local game.
type Candidate struct {
	ID         string `json:"id"`
	Executable string `json:"executable"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Icon       string `json:"icon,omitempty"`
	Running    bool   `json:"running,omitempty"`
}

// CandidateSource supplies executable candidates without coupling this module
// to a particular platform scanner.
type CandidateSource interface {
	ListCandidates(context.Context) ([]Candidate, error)
}

// ListCandidates delegates candidate discovery to the configured platform
// source. A nil source represents a platform without candidate discovery.
func ListCandidates(ctx context.Context, source CandidateSource) ([]Candidate, error) {
	if source == nil {
		return []Candidate{}, nil
	}
	candidates, err := source.ListCandidates(ctx)
	if err != nil {
		return nil, err
	}
	if candidates == nil {
		return []Candidate{}, nil
	}
	return candidates, nil
}

// Build validates launch settings and creates the library record. Persistence
// is handled by library.Service.AddGame.
func Build(input Input) (*game.Game, error) {
	path, err := resolvePath(input.Executable)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, fmt.Errorf("executable not found: %s", path)
	}

	mode := strings.ToLower(strings.TrimSpace(input.LaunchMode))
	if mode == "" {
		mode = LaunchAutomatic
	}
	var command string
	var args []string
	switch mode {
	case LaunchAutomatic:
		command, args, err = automaticCommand(path, info)
	case LaunchCustom:
		command, args, err = customCommand(input.Command, input.Arguments)
	default:
		err = fmt.Errorf("unsupported launch mode: %s", input.LaunchMode)
	}
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		name = strings.NewReplacer("_", " ", ".", " ").Replace(name)
		name = strings.Join(strings.Fields(name), " ")
	}
	if name == "" {
		name = filepath.Base(path)
	}

	var size uint64
	if info.Size() > 0 {
		size = uint64(info.Size())
	}
	tags := []string{"Manual"}
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		tags = append(tags, "Wine")
	}
	workingDir := strings.TrimSpace(input.WorkingDirectory)
	if workingDir != "" {
		workingDir, err = resolvePath(workingDir)
		if err != nil {
			return nil, fmt.Errorf("working directory: %w", err)
		}
		workingInfo, statErr := os.Stat(workingDir)
		if statErr != nil || !workingInfo.IsDir() {
			return nil, fmt.Errorf("working directory not found: %s", workingDir)
		}
	} else {
		workingDir = filepath.Dir(path)
	}

	return &game.Game{
		GameID: "manual:" + path, PluginID: "manual", Source: "Manual",
		Name: name, SortingName: name, Executable: command, Arguments: args,
		InstallDirectory: filepath.Dir(path), WorkingDirectory: workingDir,
		InstallSize: size, IsInstalled: true,
		IsCustomGame: true, Platforms: []string{"PC (Linux)"}, Tags: tags,
	}, nil
}

func automaticCommand(path string, info os.FileInfo) (string, []string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe":
		wine, err := exec.LookPath("wine")
		if err != nil {
			return "", nil, fmt.Errorf("to add .exe files, install Wine (wine command not found)")
		}
		return wine, []string{path}, nil
	case ".sh":
		if info.Mode().Perm()&0o111 != 0 {
			return path, nil, nil
		}
		shell, err := exec.LookPath("sh")
		if err != nil {
			return "", nil, fmt.Errorf("shell script is not executable and sh was not found")
		}
		return shell, []string{path}, nil
	default:
		if info.Mode().Perm()&0o111 == 0 {
			return "", nil, fmt.Errorf("%s is not executable (+x)", path)
		}
		return path, nil, nil
	}
}

func customCommand(raw string, arguments []string) (string, []string, error) {
	command := strings.TrimSpace(raw)
	if command == "" {
		return "", nil, fmt.Errorf("custom launch command is required")
	}
	if strings.ContainsRune(command, filepath.Separator) {
		absolute, err := resolvePath(command)
		if err != nil {
			return "", nil, err
		}
		info, err := os.Stat(absolute)
		if err != nil || info.IsDir() {
			return "", nil, fmt.Errorf("custom launch command not found: %s", absolute)
		}
		command = absolute
	} else {
		resolved, err := exec.LookPath(command)
		if err != nil {
			return "", nil, fmt.Errorf("custom launch command not found in PATH: %s", command)
		}
		command = resolved
	}
	return command, append([]string(nil), arguments...), nil
}

func resolvePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("select an executable")
	}
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if raw == "~" {
			raw = home
		} else {
			raw = filepath.Join(home, strings.TrimPrefix(raw, "~/"))
		}
	}
	return filepath.Abs(raw)
}

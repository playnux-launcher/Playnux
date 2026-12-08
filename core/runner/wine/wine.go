package wine

import (
	"fmt"
	"os"
	"os/exec"
)

// RunnerType defines the compatibility engine type (Proton or plain Wine).
type RunnerType string

const (
	RunnerTypeProton RunnerType = "proton"
	RunnerTypeWine   RunnerType = "wine"
	RunnerTypeSystem RunnerType = "system"
)

// Environment wraps the paths and execution variables for Windows games on Linux.
type Environment struct {
	Type       RunnerType
	BinaryPath string            // Path to the proton or wine binary (e.g. proton, wine64)
	PrefixPath string            // WINEPREFIX (folder holding the simulated C: drive)
	CustomEnv  map[string]string // Variables such as DXVK_ASYNC, MANGOHUD, GAMEMODERUN, etc.
}

// BuildCommand builds the exec.Cmd ready to run a Windows .exe isolated in its Wineprefix.
func (env *Environment) BuildCommand(gameExe string, args []string) *exec.Cmd {
	var cmd *exec.Cmd

	if env.Type == RunnerTypeProton {
		// Valve's Proton format: proton run <game.exe> [args...]
		cmdArgs := append([]string{"run", gameExe}, args...)
		cmd = exec.Command(env.BinaryPath, cmdArgs...)
	} else {
		// Classic Wine format: wine <game.exe> [args...]
		cmdArgs := append([]string{gameExe}, args...)
		cmd = exec.Command(env.BinaryPath, cmdArgs...)
	}

	// Set the essential Wine environment variables
	cmd.Env = os.Environ()
	if env.PrefixPath != "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("WINEPREFIX=%s", env.PrefixPath))
	}
	for k, v := range env.CustomEnv {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}

	return cmd
}

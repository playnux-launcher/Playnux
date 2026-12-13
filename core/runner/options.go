// Package runner holds validation of and storage for local game launch
// options, without depending on the interface.
package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/runner/launcher"
)

// Validate normalizes the options before saving. It returns the corrected values.
func Validate(game *gamemodel.Game, directory string, arguments []string, runner, protonPath string) (launcher.Options, error) {
	directory = strings.TrimSpace(directory)
	if directory != "" {
		info, err := os.Stat(directory)
		if !filepath.IsAbs(directory) || err != nil || !info.IsDir() {
			return launcher.Options{}, fmt.Errorf("provide an existing absolute working directory")
		}
	}
	size := 0
	for _, arg := range arguments {
		size += len(arg)
		if size > 8192 || strings.ContainsRune(arg, 0) {
			return launcher.Options{}, fmt.Errorf("invalid or too long launch arguments")
		}
	}
	runner = strings.TrimSpace(runner)
	protonPath = strings.TrimSpace(protonPath)
	switch runner {
	case "", "auto":
		runner, protonPath = "auto", ""
	case "wine":
		if _, err := exec.LookPath("wine"); err != nil {
			return launcher.Options{}, fmt.Errorf("system Wine was not found")
		}
		protonPath = ""
	case "proton":
		if protonPath == "" {
			return launcher.Options{}, fmt.Errorf("select a Proton version")
		}
		if info, statErr := os.Stat(protonPath); statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || !filepath.IsAbs(protonPath) {
			return launcher.Options{}, fmt.Errorf("the selected Proton executable does not exist")
		}
	default:
		return launcher.Options{}, fmt.Errorf("unknown compatibility runner")
	}
	return launcher.Options{Directory: directory, Arguments: arguments, Runner: runner, ProtonPath: protonPath}, nil
}

package runner

import (
	"context"
	"os/exec"
)

// RunCommand executes a provider-supplied lifecycle command and returns its
// combined output for the application layer to format for the user.
func RunCommand(ctx context.Context, program, directory string, arguments ...string) (string, error) {
	command := exec.CommandContext(ctx, program, arguments...)
	if directory != "" {
		command.Dir = directory
	}
	output, err := command.CombinedOutput()
	return string(output), err
}

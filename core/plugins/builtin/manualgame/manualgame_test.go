package manualgame

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBuildAutomaticExecutable(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "My_Game.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := Build(Input{Executable: path})
	if err != nil {
		t.Fatal(err)
	}
	if got.GameID != "manual:"+path || got.Name != "My Game" || got.Executable != path {
		t.Fatalf("unexpected prepared game: %#v", got)
	}
	if got.InstallDirectory != root || got.WorkingDirectory != root || !got.IsCustomGame {
		t.Fatalf("unexpected local game settings: %#v", got)
	}
}

func TestBuildCustomCommandPreservesArgumentsAndWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "game.bin")
	if err := os.WriteFile(path, []byte("binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	working := filepath.Join(root, "data")
	if err := os.Mkdir(working, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := Build(Input{
		Executable: path, Name: "Game", LaunchMode: LaunchCustom,
		Command: "sh", Arguments: []string{"-c", "echo hello world"}, WorkingDirectory: working,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Executable == "" || !reflect.DeepEqual(got.Arguments, []string{"-c", "echo hello world"}) {
		t.Fatalf("custom command/arguments were not preserved: %#v", got)
	}
	if got.InstallDirectory != root || got.WorkingDirectory != working {
		t.Fatalf("directories = install %q, working %q", got.InstallDirectory, got.WorkingDirectory)
	}
}

func TestBuildRejectsMissingExecutable(t *testing.T) {
	if _, err := Build(Input{Executable: filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("Build accepted a missing executable")
	}
}

type candidateSource struct{ candidates []Candidate }

func (s candidateSource) ListCandidates(context.Context) ([]Candidate, error) {
	return s.candidates, nil
}

func TestListCandidates(t *testing.T) {
	want := []Candidate{{ID: "app-1", Name: "Game", Source: "Linux", Executable: "/games/game"}}
	got, err := ListCandidates(context.Background(), candidateSource{candidates: want})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListCandidates() = %#v, want %#v", got, want)
	}
	got, err = ListCandidates(context.Background(), nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("ListCandidates(nil) = %#v, %v; want empty result", got, err)
	}
}

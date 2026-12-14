package launcher

import (
	"reflect"
	"testing"
)

func TestCommandLineRoundTripsArguments(t *testing.T) {
	want := []string{"mangohud", "gamescope", "-f", "steam", "steam://rungameid/678960", "/games/Code Vein.exe", "a \"quoted\" arg"}
	got, err := ParseCommandLine(FormatCommandLine(want))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip = %#v, want %#v", got, want)
	}
}

func TestParseCommandLineDoesNotEvaluateShellSyntax(t *testing.T) {
	got, err := ParseCommandLine(`MANGOHUD=1 gamescope -- steam steam://rungameid/678960`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"MANGOHUD=1", "gamescope", "--", "steam", "steam://rungameid/678960"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %#v, want %#v", got, want)
	}
}

func TestParseCommandLineRejectsUnclosedQuotes(t *testing.T) {
	if _, err := ParseCommandLine(`gamescope "steam://rungameid/678960`); err == nil {
		t.Fatal("expected quote error")
	}
}

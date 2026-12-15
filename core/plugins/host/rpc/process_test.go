package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestHelperProcess is the child plugin used by the tests. It is not a real
// plugin: it speaks only the prototype protocol.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_RPC_HELPER") != "1" {
		return
	}
	mode := os.Getenv("GO_RPC_MODE")
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var request Request
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			fmt.Println("not json")
			continue
		}
		switch mode {
		case "malformed":
			fmt.Println("not json")
			continue
		case "both-fields":
			fmt.Fprintf(os.Stdout, `{"id":%d,"result":{},"error":{"code":"bad","message":"bad"}}`+"\n", request.ID)
			continue
		case "trailing-data":
			fmt.Fprintf(os.Stdout, `{"id":%d,"result":{}} trailing`+"\n", request.ID)
			continue
		case "wrong-id":
			_ = encoder.Encode(Response{ID: request.ID + 100, Result: json.RawMessage(`{}`)})
			continue
		}
		switch request.Method {
		case MethodHandshake:
			version := ProtocolVersion
			if mode == "old-version" {
				version = 0
			}
			_ = encoder.Encode(Response{ID: request.ID, Result: mustJSON(HandshakeResult{
				ProtocolVersion: version, PluginID: "rpc-test", Version: "1.0.0",
				Capabilities: []string{"library"},
			})})
		case MethodPing:
			_ = encoder.Encode(Response{ID: request.ID, Result: mustJSON(map[string]string{"pong": "ok"})})
		case "sleep":
			time.Sleep(200 * time.Millisecond)
			_ = encoder.Encode(Response{ID: request.ID, Result: json.RawMessage(`{}`)})
		case "crash":
			os.Exit(3)
		case MethodShutdown:
			_ = encoder.Encode(Response{ID: request.ID, Result: json.RawMessage(`{}`)})
			os.Exit(0)
		default:
			_ = encoder.Encode(Response{ID: request.ID, Error: &RPCError{Code: "unknown_method", Message: request.Method}})
		}
	}
	os.Exit(0)
}

func mustJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func helperOptions(mode string) Options {
	return Options{
		Env:                 append(os.Environ(), "GO_RPC_HELPER=1", "GO_RPC_MODE="+mode),
		ExpectedID:          "rpc-test",
		ExpectedVersion:     "1.0.0",
		AllowedCapabilities: []string{"library"},
		StartupTimeout:      2 * time.Second,
		RequestTimeout:      2 * time.Second,
		ShutdownTimeout:     2 * time.Second,
	}
}

func startHelper(t *testing.T, mode string) *Process {
	t.Helper()
	process, err := Start(context.Background(), os.Args[0], []string{"-test.run=TestHelperProcess"}, helperOptions(mode))
	if err != nil {
		t.Fatalf("start helper: %v", err)
	}
	t.Cleanup(func() { _ = process.Close() })
	return process
}

func TestHandshakePingAndShutdown(t *testing.T) {
	process := startHelper(t, "ok")
	if process.Handshake().PluginID != "rpc-test" || process.Handshake().Version != "1.0.0" {
		t.Fatalf("handshake = %+v", process.Handshake())
	}
	for i := 0; i < 3; i++ {
		if err := process.Ping(context.Background(), time.Second); err != nil {
			t.Fatalf("ping %d: %v", i, err)
		}
	}
	if err := process.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	select {
	case <-process.Done():
	case <-time.After(time.Second):
		t.Fatal("process did not finish")
	}
}

func TestRejectsIncompatibleProtocolVersion(t *testing.T) {
	_, err := Start(context.Background(), os.Args[0], []string{"-test.run=TestHelperProcess"}, helperOptions("old-version"))
	if err == nil || !strings.Contains(err.Error(), "incompatible protocol version") {
		t.Fatalf("expected version error, got %v", err)
	}
}

func TestRejectsCapabilityOutsideAllowlist(t *testing.T) {
	opts := helperOptions("ok")
	opts.AllowedCapabilities = []string{"filesystem"}
	_, err := Start(context.Background(), os.Args[0], []string{"-test.run=TestHelperProcess"}, opts)
	if err == nil || !strings.Contains(err.Error(), "outside host allowlist") {
		t.Fatalf("expected capability error, got %v", err)
	}
}

func TestRejectsMalformedAndWrongIDResponses(t *testing.T) {
	for _, mode := range []string{"malformed", "both-fields", "trailing-data", "wrong-id"} {
		t.Run(mode, func(t *testing.T) {
			_, err := Start(context.Background(), os.Args[0], []string{"-test.run=TestHelperProcess"}, helperOptions(mode))
			if err == nil {
				t.Fatal("expected protocol error")
			}
		})
	}
}

func TestTimeoutAndCancellation(t *testing.T) {
	process := startHelper(t, "ok")
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := process.Call(ctx, "sleep", nil)
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline error, got %v", err)
	}
	// The process must still answer after a canceled request.
	if err := process.Ping(context.Background(), time.Second); err != nil {
		t.Fatalf("ping after timeout: %v", err)
	}
}

func TestCrashReturnsErrorWithoutPanic(t *testing.T) {
	process := startHelper(t, "ok")
	_, err := process.Call(context.Background(), "crash", nil)
	if err == nil {
		t.Fatal("expected crash error")
	}
	select {
	case <-process.Done():
	case <-time.After(time.Second):
		t.Fatal("process did not report exit")
	}
	if process.Err() == nil {
		t.Fatal("expected process error")
	}
}

func TestOverheadMeasurement(t *testing.T) {
	start := time.Now()
	process := startHelper(t, "ok")
	startup := time.Since(start)
	begin := time.Now()
	const calls = 100
	for i := 0; i < calls; i++ {
		if err := process.Ping(context.Background(), time.Second); err != nil {
			t.Fatal(err)
		}
	}
	perCall := time.Since(begin) / calls
	t.Logf("startup=%s ping=%s (%d calls)", startup, perCall, calls)
}

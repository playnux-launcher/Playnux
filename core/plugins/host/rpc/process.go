package rpc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

// Options configures the child process and its protocol policy.
type Options struct {
	// Env is the child environment. Nil inherits os.Environ(); pass an explicit
	// minimal environment in production to avoid leaking unrelated secrets.
	Env []string
	Dir string

	// ExpectedID/ExpectedVersion, when set, must match the handshake result.
	ExpectedID      string
	ExpectedVersion string
	// AllowedCapabilities, when non-nil, is the only set the plugin may declare.
	AllowedCapabilities []string

	StartupTimeout  time.Duration
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration
	MaxMessageBytes int
	// Stderr, when set, receives a bounded copy of the child's stderr for
	// diagnostics. The host never interprets stderr as protocol data.
	Stderr io.Writer
}

// Process is a started out-of-process plugin connection.
type Process struct {
	cmd *exec.Cmd
	in  io.WriteCloser

	writeMu   sync.Mutex
	mu        sync.Mutex
	pending   map[uint64]chan Response
	cancelled map[uint64]bool
	nextID    atomic.Uint64
	closed    bool
	closing   bool

	doneOnce sync.Once
	done     chan struct{}
	abortErr error

	handshake HandshakeResult
	maxBytes  int
	opts      Options
}

// Start launches command, waits for a valid handshake within StartupTimeout,
// and rejects incompatible protocol versions, identities, or capabilities.
func Start(ctx context.Context, command string, args []string, opts Options) (*Process, error) {
	if opts.StartupTimeout <= 0 {
		opts.StartupTimeout = 5 * time.Second
	}
	if opts.RequestTimeout <= 0 {
		opts.RequestTimeout = 30 * time.Second
	}
	if opts.ShutdownTimeout <= 0 {
		opts.ShutdownTimeout = 3 * time.Second
	}
	if opts.MaxMessageBytes <= 0 {
		opts.MaxMessageBytes = DefaultMaxMessageBytes
	}
	cmd := exec.Command(command, args...)
	cmd.Dir = opts.Dir
	if opts.Env != nil {
		cmd.Env = opts.Env
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("rpc: stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("rpc: stdout pipe: %w", err)
	}
	if opts.Stderr != nil {
		cmd.Stderr = &limitedWriter{w: opts.Stderr, remaining: 64 << 10}
	} else {
		cmd.Stderr = io.Discard
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("rpc: start plugin: %w", err)
	}
	p := &Process{
		cmd:       cmd,
		in:        stdin,
		pending:   make(map[uint64]chan Response),
		cancelled: make(map[uint64]bool),
		done:      make(chan struct{}),
		maxBytes:  opts.MaxMessageBytes,
		opts:      opts,
	}
	go p.readLoop(stdout)
	go func() {
		err := cmd.Wait()
		p.finish(err)
	}()

	handshakeCtx, cancel := context.WithTimeout(ctx, opts.StartupTimeout)
	defer cancel()
	raw, err := p.call(handshakeCtx, MethodHandshake, HandshakeParams{
		ProtocolVersion: ProtocolVersion,
		Capabilities:    opts.AllowedCapabilities,
	}, opts.StartupTimeout)
	if err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("rpc: handshake: %w", err)
	}
	var result HandshakeResult
	if err := json.Unmarshal(raw, &result); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("rpc: invalid handshake result: %w", err)
	}
	if result.ProtocolVersion != ProtocolVersion {
		_ = p.Close()
		return nil, fmt.Errorf("rpc: incompatible protocol version %d (host supports %d)", result.ProtocolVersion, ProtocolVersion)
	}
	if result.PluginID == "" || result.Version == "" {
		_ = p.Close()
		return nil, errors.New("rpc: handshake did not declare pluginId and version")
	}
	if opts.ExpectedID != "" && result.PluginID != opts.ExpectedID {
		_ = p.Close()
		return nil, fmt.Errorf("rpc: plugin id %q does not match expected %q", result.PluginID, opts.ExpectedID)
	}
	if opts.ExpectedVersion != "" && result.Version != opts.ExpectedVersion {
		_ = p.Close()
		return nil, fmt.Errorf("rpc: plugin version %q does not match expected %q", result.Version, opts.ExpectedVersion)
	}
	if opts.AllowedCapabilities != nil {
		allowed := make(map[string]bool, len(opts.AllowedCapabilities))
		for _, capability := range opts.AllowedCapabilities {
			allowed[capability] = true
		}
		for _, capability := range result.Capabilities {
			if !allowed[capability] {
				_ = p.Close()
				return nil, fmt.Errorf("rpc: plugin requested capability %q outside host allowlist", capability)
			}
		}
	}
	p.handshake = result
	return p, nil
}

// Handshake returns the validated handshake result.
func (p *Process) Handshake() HandshakeResult { return p.handshake }

// Done is closed when the plugin exits, crashes, or the host aborts it.
func (p *Process) Done() <-chan struct{} { return p.done }

// Err returns the process/protocol error after Done is closed.
func (p *Process) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.abortErr
}

func (p *Process) readLoop(stdout io.Reader) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64<<10), p.maxBytes)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var response Response
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&response); err != nil {
			p.abort(fmt.Errorf("rpc: invalid response JSON: %w", err))
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
			p.abort(errors.New("rpc: response line contains trailing JSON or data"))
			return
		}
		if (response.Result == nil) == (response.Error == nil) {
			p.abort(errors.New("rpc: response must contain exactly one of result or error"))
			return
		}
		if response.ID == 0 {
			p.abort(errors.New("rpc: response without request id"))
			return
		}
		p.mu.Lock()
		ch, ok := p.pending[response.ID]
		if ok {
			delete(p.pending, response.ID)
		}
		_, wasCancelled := p.cancelled[response.ID]
		if wasCancelled {
			delete(p.cancelled, response.ID)
		}
		p.mu.Unlock()
		if ok {
			ch <- response
			continue
		}
		if !wasCancelled {
			p.abort(fmt.Errorf("rpc: response id %d does not match a pending request", response.ID))
			return
		}
	}
	if err := scanner.Err(); err != nil {
		p.abort(fmt.Errorf("rpc: read stdout: %w", err))
		return
	}
	p.finish(io.EOF)
}

func (p *Process) abort(err error) {
	p.finish(err)
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}

func (p *Process) finish(err error) {
	p.doneOnce.Do(func() {
		p.mu.Lock()
		if p.abortErr == nil {
			if p.closing && (err == nil || errors.Is(err, io.EOF)) {
				p.abortErr = nil
			} else if err == nil || errors.Is(err, io.EOF) {
				p.abortErr = errors.New("rpc: plugin process exited")
			} else {
				p.abortErr = err
			}
		}
		p.closed = true
		pending := p.pending
		p.pending = make(map[uint64]chan Response)
		p.mu.Unlock()
		if p.in != nil {
			_ = p.in.Close()
		}
		close(p.done)
		for _, ch := range pending {
			close(ch)
		}
	})
}

func (p *Process) call(ctx context.Context, method string, params any, timeout time.Duration) (json.RawMessage, error) {
	if timeout <= 0 {
		timeout = p.opts.RequestTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return p.Call(ctx, method, params)
}

// Call sends one request and waits for its response, cancellation, timeout, or
// process exit. Params may be nil, []byte/json.RawMessage, or any JSON value.
func (p *Process) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	var rawParams json.RawMessage
	switch value := params.(type) {
	case nil:
	case json.RawMessage:
		rawParams = value
	case []byte:
		rawParams = value
	default:
		encoded, err := json.Marshal(params)
		if err != nil {
			return nil, fmt.Errorf("rpc: encode params: %w", err)
		}
		rawParams = encoded
	}
	id := p.nextID.Add(1)
	req := Request{ID: id, Method: method, Params: rawParams}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("rpc: encode request: %w", err)
	}
	if len(payload)+1 > p.maxBytes {
		return nil, errors.New("rpc: request exceeds max message size")
	}
	ch := make(chan Response, 1)
	p.mu.Lock()
	if p.closed {
		err := p.abortErr
		p.mu.Unlock()
		if err == nil {
			err = errors.New("rpc: process is closed")
		}
		return nil, err
	}
	p.pending[id] = ch
	p.mu.Unlock()

	p.writeMu.Lock()
	_, writeErr := p.in.Write(append(payload, '\n'))
	p.writeMu.Unlock()
	if writeErr != nil {
		p.mu.Lock()
		delete(p.pending, id)
		p.mu.Unlock()
		return nil, fmt.Errorf("rpc: write request %d: %w", id, writeErr)
	}

	select {
	case response, ok := <-ch:
		if !ok {
			select {
			case <-p.done:
				return nil, p.Err()
			default:
				return nil, errors.New("rpc: process closed while waiting for response")
			}
		}
		if response.Error != nil {
			return nil, response.Error
		}
		return response.Result, nil
	case <-ctx.Done():
		p.mu.Lock()
		if _, stillPending := p.pending[id]; stillPending {
			delete(p.pending, id)
			p.cancelled[id] = true
		}
		p.mu.Unlock()
		return nil, fmt.Errorf("rpc: call %s: %w", method, ctx.Err())
	case <-p.done:
		return nil, p.Err()
	}
}

// Ping checks that the plugin answers within timeout.
func (p *Process) Ping(ctx context.Context, timeout time.Duration) error {
	_, err := p.call(ctx, MethodPing, struct{}{}, timeout)
	return err
}

// Close asks the plugin to shut down, closes stdin, and kills it if it does not
// exit within the configured timeout. It is safe to call more than once.
func (p *Process) Close() error {
	p.mu.Lock()
	alreadyClosed := p.closed
	p.mu.Unlock()
	if !alreadyClosed {
		p.mu.Lock()
		p.closing = true
		p.mu.Unlock()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), p.opts.ShutdownTimeout)
		_, _ = p.call(shutdownCtx, MethodShutdown, struct{}{}, p.opts.ShutdownTimeout)
		cancel()
		p.mu.Lock()
		in := p.in
		p.mu.Unlock()
		if in != nil {
			_ = in.Close()
		}
	}
	select {
	case <-p.done:
		return p.Err()
	case <-time.After(p.opts.ShutdownTimeout):
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		select {
		case <-p.done:
		case <-time.After(time.Second):
		}
		return fmt.Errorf("rpc: plugin did not exit within %s; killed", p.opts.ShutdownTimeout)
	}
}

type limitedWriter struct {
	w         io.Writer
	remaining int
}

func (l *limitedWriter) Write(data []byte) (int, error) {
	if l.remaining <= 0 {
		return len(data), nil
	}
	if len(data) > l.remaining {
		data = data[:l.remaining]
	}
	n, err := l.w.Write(data)
	l.remaining -= n
	if err != nil {
		return n, err
	}
	return len(data), nil
}

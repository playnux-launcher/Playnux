package sources

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	authsession "github.com/playnux/core/auth/session"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

type authFake struct {
	loginSession *authsession.Session
	err          error
	calls        []string
}

func (f *authFake) Authenticate(context.Context, string) error {
	f.calls = append(f.calls, "authenticate")
	return f.err
}

func (f *authFake) Login(context.Context, string) (*authsession.Session, error) {
	f.calls = append(f.calls, "login")
	return f.loginSession, f.err
}

func (f *authFake) PersistProviderSession(context.Context, string) error {
	f.calls = append(f.calls, "persist")
	return f.err
}

func (f *authFake) ConnectAccount(context.Context, string, string) (*authsession.Session, error) {
	f.calls = append(f.calls, "connect")
	return &authsession.Session{}, f.err
}

type repositoryFake struct {
	sessions map[string]*authsession.Session
	saved    [][]*gamemodel.Game
	err      error
}

func (f *repositoryFake) LoadSession(_ context.Context, id string) (*authsession.Session, error) {
	session, ok := f.sessions[id]
	if !ok {
		return nil, errors.New("session not found")
	}
	return session, nil
}

func (f *repositoryFake) UpsertStoreGames(_ context.Context, games []*gamemodel.Game) error {
	f.saved = append(f.saved, games)
	return f.err
}

type providerFake struct {
	id        string
	name      string
	games     []*gamemodel.Game
	fetchErr  error
	panicName bool
}

func (f *providerFake) ID() string { return f.id }
func (f *providerFake) Name() string {
	if f.panicName {
		panic("bad provider name")
	}
	return f.name
}
func (f *providerFake) UseCredentials(context.Context, store.Credentials) error { return nil }
func (f *providerFake) IsAuthenticated() bool                                   { return true }
func (f *providerFake) ListOwnedGames(context.Context) ([]*gamemodel.Game, error) {
	return f.games, f.fetchErr
}
func (f *providerFake) LaunchCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *providerFake) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *providerFake) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}

type installedProviderFake struct {
	*providerFake
	installed []*gamemodel.Game
}

func (f *installedProviderFake) FetchInstalled(context.Context) ([]*gamemodel.Game, error) {
	return f.installed, nil
}

type recorderFake struct {
	calls int
	err   error
}

func (f *recorderFake) RememberSyncedSource(_ context.Context, _ string, games []*gamemodel.Game, syncErr error) ([]*gamemodel.Game, error) {
	f.calls++
	if syncErr != nil {
		return games, syncErr
	}
	return games, f.err
}

type guardFake struct {
	calls    int
	disabled map[string]bool
}

func (f *guardFake) CallStore(id, _ string, call func() error) (err error) {
	f.calls++
	if f.disabled[id] {
		return fmt.Errorf("disabled")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			f.disabled[id] = true
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
		if err != nil {
			f.disabled[id] = true
		}
	}()
	return call()
}

func TestSyncAuthenticatesFetchesAndPersistsGames(t *testing.T) {
	ctx := context.Background()
	game := &gamemodel.Game{GameID: "g1"}
	auth := &authFake{}
	repo := &repositoryFake{}
	provider := &providerFake{id: "steam", name: "Steam", games: []*gamemodel.Game{game}}
	recorder := &recorderFake{}
	service := New(auth, []store.StoreProvider{provider}, repo, nil, recorder, &guardFake{disabled: make(map[string]bool)})

	got, err := service.Sync(ctx, "steam")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != game || len(repo.saved) != 1 || repo.saved[0][0] != game {
		t.Fatalf("Sync() did not return and persist provider games: got=%v saved=%v", got, repo.saved)
	}
	if len(auth.calls) != 2 || auth.calls[0] != "authenticate" || auth.calls[1] != "persist" {
		t.Fatalf("auth calls = %v", auth.calls)
	}
	if recorder.calls != 1 {
		t.Fatalf("authoritative recorder calls = %d, want 1", recorder.calls)
	}
}

func TestSyncRepositoryFailureDoesNotDisableProvider(t *testing.T) {
	ctx := context.Background()
	auth := &authFake{}
	repo := &repositoryFake{err: errors.New("disk full")}
	provider := &providerFake{id: "steam", name: "Steam", games: []*gamemodel.Game{{GameID: "g1"}}}
	guard := &guardFake{disabled: make(map[string]bool)}
	service := New(auth, []store.StoreProvider{provider}, repo, nil, &recorderFake{}, guard)

	if _, err := service.Sync(ctx, "steam"); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("Sync() error = %v, want repository error", err)
	}
	if guard.disabled["steam"] {
		t.Fatal("repository failure disabled the provider")
	}
}

func TestLoginAuthenticatesThenImportsGames(t *testing.T) {
	ctx := context.Background()
	game := &gamemodel.Game{GameID: "g1"}
	auth := &authFake{loginSession: &authsession.Session{PluginID: "steam"}}
	repo := &repositoryFake{}
	provider := &providerFake{id: "steam", name: "Steam", games: []*gamemodel.Game{game}}
	service := New(auth, []store.StoreProvider{provider}, repo, nil, &recorderFake{}, &guardFake{disabled: make(map[string]bool)})

	got, err := service.Login(ctx, "steam")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(repo.saved) != 1 {
		t.Fatalf("Login() got=%v, persisted=%v", got, repo.saved)
	}
	if len(auth.calls) != 2 || auth.calls[0] != "login" || auth.calls[1] != "persist" {
		t.Fatalf("auth calls = %v", auth.calls)
	}
}

func TestImportInstalledFetchesAndPersistsWithoutAuthentication(t *testing.T) {
	ctx := context.Background()
	game := &gamemodel.Game{GameID: "installed"}
	auth := &authFake{}
	repo := &repositoryFake{}
	provider := &installedProviderFake{
		providerFake: &providerFake{id: "steam", name: "Steam"},
		installed:    []*gamemodel.Game{game},
	}
	service := New(auth, []store.StoreProvider{provider}, repo, nil, &recorderFake{}, &guardFake{disabled: make(map[string]bool)})

	got, err := service.ImportInstalled(ctx, "steam")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(repo.saved) != 1 || repo.saved[0][0] != game {
		t.Fatalf("ImportInstalled() got=%v persisted=%v", got, repo.saved)
	}
	if len(auth.calls) != 0 {
		t.Fatalf("installed import unexpectedly used auth: %v", auth.calls)
	}
}

func TestSyncPassesProviderFailureToLibraryRecorder(t *testing.T) {
	wantErr := errors.New("network unavailable")
	auth := &authFake{}
	repo := &repositoryFake{}
	provider := &providerFake{id: "steam", name: "Steam", fetchErr: wantErr}
	recorder := &recorderFake{}
	service := New(auth, []store.StoreProvider{provider}, repo, nil, recorder, &guardFake{disabled: make(map[string]bool)})

	_, err := service.Sync(context.Background(), "steam")
	if !errors.Is(err, wantErr) {
		t.Fatalf("Sync() error = %v, want %v", err, wantErr)
	}
	if recorder.calls != 1 || len(repo.saved) != 0 {
		t.Fatalf("recorder calls=%d persisted=%d", recorder.calls, len(repo.saved))
	}
}

func TestListContainsProviderPanicAndContinues(t *testing.T) {
	broken := &providerFake{id: "broken", name: "Broken", panicName: true}
	good := &providerFake{id: "good", name: "Good"}
	guard := &guardFake{disabled: make(map[string]bool)}
	service := New(&authFake{}, []store.StoreProvider{broken, good}, &repositoryFake{}, nil, nil, guard)

	items := service.List(context.Background())
	if len(items) != 2 {
		t.Fatalf("List() returned %d sources, want 2", len(items))
	}
	foundBroken, foundGood := false, false
	for _, item := range items {
		if item.ID == "broken" {
			foundBroken = true
			if item.Name != "broken" {
				t.Fatalf("broken provider fallback name = %q", item.Name)
			}
		}
		if item.ID == "good" && item.Name == "Good" {
			foundGood = true
		}
	}
	if !foundBroken || !foundGood {
		t.Fatalf("List() omitted a source after provider panic: %+v", items)
	}
	if !guard.disabled["broken"] {
		t.Fatal("provider panic was not passed through the plugin failure guard")
	}
}

package plugins

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/playnux/core/plugins/api"
)

// Failure describes a plugin that was disabled after returning an error or panicking.
type Failure struct {
	PluginID  string `json:"plugin_id"`
	Name      string `json:"name"`
	Message   string `json:"message"`
	CanEnable bool   `json:"can_enable"`
}

// Registry is the part of the active plugin registry needed for failure handling.
type Registry interface {
	Get(string) (pluginapi.Plugin, bool)
}

// Failures owns the failure policy while allowing an application to retain the
// state across calls. The application supplies its state during composition.
type Failures struct {
	Registry Registry
	State    *sync.Map
}

func (f Failures) Record(id, name string, cause error) {
	if id == "" || cause == nil || f.State == nil {
		return
	}
	message := strings.TrimSpace(cause.Error())
	if len(message) > 600 {
		message = message[:600]
	}
	_, canEnable := f.Registry.Get(id)
	f.State.Store(id, Failure{PluginID: id, Name: name, Message: message, CanEnable: canEnable})
}

func (f Failures) Get(id string) (Failure, bool) {
	if f.State == nil {
		return Failure{}, false
	}
	value, ok := f.State.Load(id)
	if !ok {
		return Failure{}, false
	}
	failure, valid := value.(Failure)
	return failure, valid
}

func (f Failures) Clear(id string) {
	if f.State != nil {
		f.State.Delete(id)
	}
}

func (f Failures) Restore(id string, failure Failure) {
	if f.State != nil {
		f.State.Store(id, failure)
	}
}

func (f Failures) List() []Failure {
	items := []Failure{}
	if f.State == nil {
		return items
	}
	f.State.Range(func(_, value any) bool {
		if failure, ok := value.(Failure); ok {
			items = append(items, failure)
		}
		return true
	})
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items
}

// Enable clears a previous failure for one retry. If reload fails, the prior
// disabled state is restored so a broken plugin cannot silently re-enable.
func (f Failures) Enable(id string, exists bool, reload func() error) error {
	if !exists {
		return errors.New("unknown plugin")
	}
	previous, wasDisabled := f.Get(id)
	f.Clear(id)
	if err := reload(); err != nil {
		if wasDisabled {
			f.Restore(id, previous)
		}
		return err
	}
	return nil
}

func (f Failures) Check(id string) error {
	if failure, disabled := f.Get(id); disabled {
		return fmt.Errorf("plugin %s is disabled: %s", id, failure.Message)
	}
	return nil
}

// Call invokes a plugin operation, disables it on an error or panic, and
// returns a zero value when the plugin has already been disabled.
func Call[T any](f Failures, id, name string, call func() (T, error)) (result T, err error) {
	if err := f.Check(id); err != nil {
		return result, err
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
			f.Record(id, name, err)
		}
	}()
	result, err = call()
	if err != nil {
		f.Record(id, name, err)
	}
	return result, err
}

func Value[T any](f Failures, id, name string, call func() T) (result T) {
	if _, disabled := f.Get(id); disabled {
		return result
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			f.Record(id, name, fmt.Errorf("plugin panic: %v", recovered))
		}
	}()
	return call()
}

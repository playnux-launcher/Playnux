package app

import (
	"fmt"
	"sort"
	"strings"
)

type PluginFailure struct {
	PluginID  string `json:"plugin_id"`
	Name      string `json:"name"`
	Message   string `json:"message"`
	CanEnable bool   `json:"can_enable"`
}

func (c *App) RecordPluginFailure(id, name, message string) {
	c.disablePlugin(id, name, fmt.Errorf("%s", message))
}

func (c *App) disablePlugin(id, name string, cause error) {
	if id == "" || cause == nil {
		return
	}
	message := strings.TrimSpace(cause.Error())
	if len(message) > 600 {
		message = message[:600]
	}
	_, canEnable := c.plugins.Get(id)
	failure := PluginFailure{PluginID: id, Name: name, Message: message, CanEnable: canEnable}
	c.disabledPlugins.Store(id, failure)
}

func (c *App) EnablePlugin(id string) bool { c.disabledPlugins.Delete(id); return true }

func (c *App) pluginDisabled(id string) (PluginFailure, bool) {
	value, ok := c.disabledPlugins.Load(id)
	if !ok {
		return PluginFailure{}, false
	}
	failure, valid := value.(PluginFailure)
	return failure, valid
}

func (c *App) PluginFailures() []PluginFailure {
	items := []PluginFailure{}
	c.disabledPlugins.Range(func(_, value any) bool {
		if failure, ok := value.(PluginFailure); ok {
			items = append(items, failure)
		}
		return true
	})
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items
}

func pluginCall[T any](c *App, id, name string, call func() (T, error)) (result T, err error) {
	if failure, disabled := c.pluginDisabled(id); disabled {
		return result, fmt.Errorf("plugin %s is disabled: %s", id, failure.Message)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
			c.disablePlugin(id, name, err)
		}
	}()
	result, err = call()
	if err != nil {
		c.disablePlugin(id, name, err)
	}
	return result, err
}

func pluginValue[T any](c *App, id, name string, call func() T) (result T) {
	if _, disabled := c.pluginDisabled(id); disabled {
		return result
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			c.disablePlugin(id, name, fmt.Errorf("plugin panic: %v", recovered))
		}
	}()
	return call()
}

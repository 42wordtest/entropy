package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type k9sPlugin struct {
	Shortcut    string   `json:"shortCut"`
	Description string   `json:"description"`
	Scopes      []string `json:"scopes"`
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	Confirm     bool     `json:"confirm"`
	Dangerous   bool     `json:"dangerous"`
}

func writePlugins(dir string, readonly bool) error {
	plugins := make(map[string]k9sPlugin)
	add := func(key, description string, live bool, args ...string) {
		if live && readonly {
			return
		}
		plugins["entropy-"+key] = k9sPlugin{
			Shortcut: key, Description: description, Scopes: []string{"pods", "deployments"},
			Command: "/bin/sh", Args: append([]string{filepath.Join(dir, "action.sh"), "$CONTEXT", "$NAMESPACE"}, args...),
			Confirm: live, Dangerous: live,
		}
	}
	add("F2", "Lab doctor", false, "doctor")
	add("F3", "Plan account pod replacement", false, "run", "pod-kill", "--dry-run")
	add("F4", "Run history", false, "history")
	add("F5", "Send lab traffic for 30s", true, "baseline")
	add("F6", "Delete one runner-selected lab account pod", true, "run", "pod-kill")
	data, err := json.Marshal(map[string]any{"plugins": plugins})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "plugins.yaml"), data, 0600)
}

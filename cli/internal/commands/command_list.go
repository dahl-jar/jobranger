package commands

import "strings"

const (
	program  = "jobranger"
	showPath = "config show"
)

type command struct {
	path     string
	children []command
	needsID  bool
}

func tree() command {
	return command{children: []command{
		{path: "pair"},
		{path: "init"},
		{path: "run"},
		{path: "devices", children: []command{{path: "devices list"}, {path: "devices revoke", needsID: true}}},
		{path: "unpair"},
		{path: "report"},
		{path: "logs"},
		{path: "config", children: []command{{path: showPath}, {path: "config edit"}}},
		{path: "guidance", children: []command{{path: "guidance show"}, {path: "guidance edit"}, {path: "guidance reset"}}},
		{path: "about", children: []command{{path: "about edit"}}},
		{path: "context", children: []command{{path: "context list"}}},
	}}
}

func (parent command) childName(child command) string {
	return strings.TrimPrefix(child.path, parent.path+" ")
}

func (parent command) child(word string) (command, bool) {
	for _, candidate := range parent.children {
		if parent.childName(candidate) == word {
			return candidate, true
		}
	}
	return command{}, false
}

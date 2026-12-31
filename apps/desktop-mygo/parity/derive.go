package parity

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Source trees the parity ledger derives from, relative to the repository root.
const (
	routerSourceDir      = "src/spa/router"
	settingsSourceDir    = "src/features/Settings"
	controllersSourceDir = "apps/desktop/src/main/controllers"
	packagesSourceDir    = "packages"
	builtinToolDirPrefix = "builtin-tool-"
)

var (
	// routePathPattern matches the single-quoted path literal in a router entry,
	// e.g. `path: '/chat'` or `path: 'agent/:aid'`. Template literals and
	// double-quoted strings do not match.
	routePathPattern = regexp.MustCompile(`path:[ \t]*'([^']*)'`)

	// ipcDecoratorPattern matches a decorator line, e.g. `  @IpcMethod()`.
	ipcDecoratorPattern = regexp.MustCompile(`^\s*@IpcMethod\(\)\s*$`)

	// ipcMethodPattern matches the method declaration that follows the
	// decorator, e.g. `  public async clientReady(): Promise<boolean> {`.
	ipcMethodPattern = regexp.MustCompile(`^\s*(?:(?:public|private|protected|static|async|override|abstract|declare)\s+)*([A-Za-z_$][A-Za-z0-9_$]*)\s*[(<]`)
)

// underRoot joins a repository-relative slash path onto root without cleaning
// the result. The drift test passes an uncleaned repository root
// ("<packageDir>/../../..") so every opened path stays lexically inside the Go
// module root, which is the part Go's test cache re-hashes between runs.
func underRoot(root, rel string) string {
	base := strings.TrimRight(root, "/")
	if rel == "" {
		return base
	}
	return base + "/" + strings.TrimPrefix(rel, "/")
}

type sourceFile struct {
	// rel is the repository-relative slash path of the file.
	rel string
	// path is the path used for reading: underRoot(root, rel), uncleaned.
	path string
}

// walkSourceFiles lists the files accepted by match under relDir in
// deterministic repository-relative path order.
func walkSourceFiles(root, relDir string, match func(name string) bool) ([]sourceFile, error) {
	var files []sourceFile
	var walk func(rel string) error
	walk = func(rel string) error {
		entries, err := os.ReadDir(underRoot(root, rel))
		if err != nil {
			return err
		}
		for _, entry := range entries {
			childRel := rel + "/" + entry.Name()
			if entry.IsDir() {
				if err := walk(childRel); err != nil {
					return err
				}
				continue
			}
			if !match(entry.Name()) {
				continue
			}
			files = append(files, sourceFile{rel: childRel, path: underRoot(root, childRel)})
		}
		return nil
	}
	if err := walk(relDir); err != nil {
		return nil, fmt.Errorf("walk %s: %w", relDir, err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, nil
}

// deriveRoutes collects the unique `path: '...'` string literals found in the
// non-test .ts/.tsx files under src/spa/router. The first file in sorted path
// order is recorded as the source when a path appears in several files.
func deriveRoutes(root string) ([]Item, error) {
	files, err := walkSourceFiles(root, routerSourceDir, isRouterSourceFile)
	if err != nil {
		return nil, err
	}

	sources := make(map[string]string)
	var routePaths []string
	for _, file := range files {
		data, err := os.ReadFile(file.path)
		if err != nil {
			return nil, fmt.Errorf("read route source %s: %w", file.rel, err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			for _, match := range routePathPattern.FindAllStringSubmatch(line, -1) {
				routePath := match[1]
				if _, seen := sources[routePath]; seen {
					continue
				}
				sources[routePath] = file.rel
				routePaths = append(routePaths, routePath)
			}
		}
	}

	sort.Strings(routePaths)
	items := make([]Item, 0, len(routePaths))
	for _, routePath := range routePaths {
		items = append(items, newItem("route:"+routePath, KindRoute, sources[routePath]))
	}
	return items, nil
}

func isRouterSourceFile(name string) bool {
	if strings.HasSuffix(name, ".test.ts") || strings.HasSuffix(name, ".test.tsx") {
		return false
	}
	return strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".tsx")
}

// deriveSettingsSections lists the immediate subdirectories of
// src/features/Settings.
func deriveSettingsSections(root string) ([]Item, error) {
	entries, err := os.ReadDir(underRoot(root, settingsSourceDir))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", settingsSourceDir, err)
	}
	items := make([]Item, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		items = append(items, newItem("settings-section:"+name, KindSettingsSection, settingsSourceDir+"/"+name))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

// deriveIPCEndpoints finds every @IpcMethod()-decorated method in the .ts
// files under apps/desktop/src/main/controllers and names it by controller
// (the controller file's base name, e.g. AuthCtr or NotificationCtr.mac) and
// method.
func deriveIPCEndpoints(root string) ([]Item, error) {
	files, err := walkSourceFiles(root, controllersSourceDir, func(name string) bool {
		return strings.HasSuffix(name, ".ts")
	})
	if err != nil {
		return nil, err
	}

	var items []Item
	for _, file := range files {
		data, err := os.ReadFile(file.path)
		if err != nil {
			return nil, fmt.Errorf("read controller source %s: %w", file.rel, err)
		}
		controller := strings.TrimSuffix(path.Base(file.rel), ".ts")
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if !ipcDecoratorPattern.MatchString(line) {
				continue
			}
			method, ok := decoratedIPCMethod(lines, i+1)
			if !ok {
				return nil, fmt.Errorf("%s:%d: @IpcMethod() is not followed by a method declaration", file.rel, i+1)
			}
			id := "ipc-endpoint:" + controller + "." + method
			items = append(items, newItem(id, KindIPCEndpoint, file.rel))
		}
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

// decoratedIPCMethod returns the method name declared after the decorator at
// lines[from-1]. Blank lines, line comments and further decorators between the
// two are skipped.
func decoratedIPCMethod(lines []string, from int) (string, bool) {
	for i := from; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "@") {
			continue
		}
		match := ipcMethodPattern.FindStringSubmatch(lines[i])
		if match == nil {
			return "", false
		}
		return match[1], true
	}
	return "", false
}

// deriveBuiltinTools lists the packages/builtin-tool-* directories.
func deriveBuiltinTools(root string) ([]Item, error) {
	entries, err := os.ReadDir(underRoot(root, packagesSourceDir))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", packagesSourceDir, err)
	}
	items := make([]Item, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, builtinToolDirPrefix) {
			continue
		}
		short := strings.TrimPrefix(name, builtinToolDirPrefix)
		if short == "" {
			continue
		}
		items = append(items, newItem("builtin-tool:"+short, KindBuiltinTool, packagesSourceDir+"/"+name))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

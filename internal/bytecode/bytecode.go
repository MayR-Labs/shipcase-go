// Package bytecode replaces an app's server code with V8 bytecode, so that
// the source is not on the client's computer. It makes the code harder to
// read, not impossible: tools can turn bytecode back into rough code.
package bytecode

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/files"
)

//go:embed compile.cjs
var script []byte

// stub takes the place of the source. The function is in bootstrap.cjs.
const stub = "__shipcase(module, exports, require, __filename, __dirname)\n"

// CanRun tells whether this computer can run the target's Node, which is what
// has to compile the code
func CanRun(ctx context.Context, node string) bool {
	return exec.CommandContext(ctx, node, "--version").Run() == nil
}

// Compile replaces the server code of a Next.js app in root. It puts the
// bytecode in tmp and returns how many files it replaced.
func Compile(ctx context.Context, s files.Set, root, node, tmp string) (int, error) {
	edge, err := edgeFiles(s, root)
	if err != nil {
		return 0, err
	}
	var list [][2]string
	var names []string
	for _, name := range s.Names() {
		in, ok := strings.CutPrefix(name, root+"/.next/server/")
		if f := s[name]; !ok || !strings.HasSuffix(name, ".js") || f.Link != "" || f.Path == "" || edge["server/"+in] ||
			strings.HasPrefix(in, "edge/") || strings.HasSuffix(name, "-manifest.js") { // Next.js reads these as text
			continue
		}
		names = append(names, name)
		list = append(list, [2]string{s[name].Path, filepath.Join(tmp, fmt.Sprintf("%d.jsc", len(list)))})
	}
	if len(list) == 0 {
		return 0, errors.New("no server code was found to compile")
	}
	b, err := json.Marshal(list)
	if err != nil {
		return 0, err
	}
	compiler, input := filepath.Join(tmp, "compile.cjs"), filepath.Join(tmp, "list.json")
	if err := errors.Join(os.WriteFile(compiler, script, 0o600), os.WriteFile(input, b, 0o600)); err != nil {
		return 0, err
	}
	cmd := exec.CommandContext(ctx, node, compiler, input)
	cmd.Env = append(os.Environ(), "NODE_OPTIONS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		return 0, fmt.Errorf("the server code could not be compiled: %w\n%s", err, out)
	}
	for i, name := range names {
		s[name] = files.File{Data: []byte(stub)}
		s[name+"c"] = files.File{Path: list[i][1]}
	}
	return len(names), nil
}

// edgeFiles lists the code for the Edge runtime, which Next.js reads as text
func edgeFiles(s files.Set, root string) (map[string]bool, error) {
	f, ok := s[root+"/.next/server/middleware-manifest.json"]
	if !ok {
		return nil, nil
	}
	b, err := f.Read()
	if err != nil {
		return nil, err
	}
	type entry struct{ Files []string }
	var m struct{ Middleware, Functions map[string]entry }
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("middleware-manifest.json: %w", err)
	}
	out := map[string]bool{}
	for _, list := range []map[string]entry{m.Middleware, m.Functions} {
		for _, e := range list {
			for _, name := range e.Files {
				out[name] = true
			}
		}
	}
	return out, nil
}

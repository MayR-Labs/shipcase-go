package bytecode

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/support"
)

const code = `const secret = 'x';
class Till { #sum = 0; add(n) { this.#sum += n; return this } get sum() { return this.#sum } }
exports.sum = (...ns) => ns.reduce((till, n) => till.add(n), new Till()).sum;
exports.words = async function* () { for (const w of ['a', 'é', '😀']) { await null; yield w } };
exports.load = (name) => import(name);
exports.where = () => [__filename, __dirname, typeof require('./other.js')];
exports.fail = () => { throw new Error('oops') };
//# sourceMappingURL=page.js.map
`

const check = `
const page = require('./app/.next/server/page.js');
(async () => {
  for (let i = 0; i < 1e5; i++) page.sum(1, 2, 3); // enough for V8 to optimise it
  const words = []; for await (const w of page.words()) words.push(w);
  let trace; try { page.fail() } catch (e) { trace = e.stack }
  console.log(JSON.stringify([page.sum(1, 2, 3), words.join(''), typeof (await page.load('node:os')).cpus, (await page.load('./mod.mjs')).default,
    page.where()[0] === require.resolve('./app/.next/server/page.js'), page.where()[2], trace.includes('page.js:')]));
})()`

func TestCompile(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs Node")
	}
	src, out := t.TempDir(), t.TempDir()
	s := files.Set{"app/.next/server/middleware-manifest.json": {Data: []byte(`{"middleware":{"/":{"files":["server/edge-mw.js"]}},"functions":{}}`)}}
	for name, text := range map[string]string{
		"page.js": code, "other.js": "module.exports = 1", "edge-mw.js": "edge", "edge/chunk.js": "edge",
		"page_client-reference-manifest.js": "text", "mod.mjs": "export default 7", "page.json": "{}",
	} {
		p := filepath.Join(src, name)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte(text), 0o600)
		s["app/.next/server/"+name] = files.File{Path: p}
	}
	n, err := Compile(t.Context(), s, "app", node, t.TempDir())
	if err != nil || n != 2 {
		t.Fatalf("compiled %d, %v", n, err)
	}
	s["check.cjs"] = files.File{Data: []byte(check)}
	s["bootstrap.cjs"] = files.File{Data: support.Bootstrap}
	for name, f := range s {
		b, err := f.Read()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "page.jsc") && bytes.Contains(b, []byte("reduce((till")) {
			t.Error("the source is still there")
		}
		p := filepath.Join(out, name)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, b, 0o600)
	}
	cmd := exec.Command(node, "--require", filepath.Join(out, "bootstrap.cjs"), "check.cjs")
	cmd.Dir = out
	got, err := cmd.CombinedOutput()
	if want := `[6,"aé😀","function",7,true,"number",true]`; err != nil || strings.TrimSpace(string(got)) != want {
		t.Errorf("got %s, %v", got, err)
	}
}

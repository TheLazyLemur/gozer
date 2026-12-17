package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

// fixtureModule copies testdata/islands into a temporary module that uses this
// repository's runtime, plus any extra files, and runs the generator on it.
func fixtureModule(t *testing.T, extra map[string]string) string {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module fixture\n\ngo 1.26\n\nrequire (\n\tgithub.com/TheLazyLemur/gozer v0.0.0\n\tgithub.com/coder/websocket v1.8.15 // indirect\n)\n\nreplace github.com/TheLazyLemur/gozer => " + repo + "\n",
	}
	sum, err := os.ReadFile(filepath.Join(repo, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	files["go.sum"] = string(sum)
	srcs, _ := filepath.Glob("testdata/islands/*")
	for _, s := range srcs {
		data, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		files["islands/"+filepath.Base(s)] = string(data)
	}
	for k, v := range extra {
		files[k] = v
	}
	for name, data := range files {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644))
	}
	if err := compileTree(dir, "github.com/TheLazyLemur/gozer"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func goBuild(dir string) (string, error) {
	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOPROXY=off")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestIslandTypeScriptFollowsEncodingJSON(t *testing.T) {
	// given
	// ... an island whose props cover the encoding/json mapping table
	p := scanPackage("testdata/islands")

	// when
	// ... its TypeScript module is generated
	ts, schema, warns := islandTS(p, p.islands[0])

	// then
	// ... the module matches the golden file and int64 and outside types are warned about
	golden := "testdata/NoteEditor.gozer.ts.golden"
	if *update {
		must(t, os.WriteFile(golden, []byte(ts), 0o644))
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if ts != string(want) {
		t.Errorf("TypeScript differs from %s (run go test -update):\n%s", golden, ts)
	}
	if !strings.Contains(ts, `SCHEMA = "`+schema+`"`) {
		t.Errorf("schema %s not in module", schema)
	}
	wantWarns := []string{
		"testdata/islands/types.go:27: field rev is int64 and may exceed 2^53 in the browser; tag it `json:\",string\"` to send it as a string",
	}
	if !slices.Equal(warns, wantWarns) {
		t.Errorf("warnings:\n%s", strings.Join(warns, "\n"))
	}
}

func TestGeneratedIslandModuleTypeChecks(t *testing.T) {
	npx, err := exec.LookPath("npx")
	if err != nil {
		t.Skip("npx not installed; cannot run tsc")
	}
	// given
	// ... the generated module, a correct use of it, and a use with a renamed field
	dir := fixtureModule(t, map[string]string{})
	for _, f := range []string{"use.ts", "bad.ts"} {
		data, err := os.ReadFile(filepath.Join("testdata", f))
		if err != nil {
			t.Fatal(err)
		}
		must(t, os.WriteFile(filepath.Join(dir, "islands", f), data, 0o644))
	}
	tsc := func(file string) (string, error) {
		cmd := exec.Command(npx, "--yes", "-p", "typescript@5.6.3", "tsc", "--noEmit", "--strict",
			"--target", "es2022", "--lib", "es2022,dom", "--module", "esnext", "--moduleResolution", "bundler", file)
		cmd.Dir = filepath.Join(dir, "islands")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// when
	// ... tsc checks each
	goodOut, goodErr := tsc("use.ts")
	badOut, badErr := tsc("bad.ts")

	// then
	// ... the correct use passes and the stale field fails
	if goodErr != nil {
		t.Fatalf("use.ts: %v\n%s", goodErr, goodOut)
	}
	if badErr == nil || !strings.Contains(badOut, "'text' does not exist in type 'SaveDraft'") {
		t.Fatalf("bad.ts should fail on the unknown field: %v\n%s", badErr, badOut)
	}
}

func TestIslandTemplateWithWrongPropFailsGoBuild(t *testing.T) {
	// given
	// ... the fixture module, and a copy with a template that misspells a prop
	good := fixtureModule(t, map[string]string{})
	bad := fixtureModule(t, map[string]string{
		"islands/Typo.gozer": "<NoteEditor Bodyy=\"x\" />\n",
	})

	// when
	// ... both are built
	goodOut, goodErr := goBuild(good)
	badOut, badErr := goBuild(bad)

	// then
	// ... only the misspelt prop fails, naming the field
	if goodErr != nil {
		t.Fatalf("fixture does not build: %v\n%s", goodErr, goodOut)
	}
	if badErr == nil || !strings.Contains(badOut, "unknown field Bodyy in struct literal of type NoteEditorProps") {
		t.Fatalf("want an unknown field error: %v\n%s", badErr, badOut)
	}
}

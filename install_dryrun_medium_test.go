//go:build medium

package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kubemoot/kmoot/internal/toolcache"
)

// Medium tier (Staging, the platforms job): the real kubectl-kmoot binary, built for the host platform, runs
// `install --dry-run` on a machine that has no helm and no kind, with an empty home. The dry run must print the plan
// with the pinned versions, fetch nothing (the cache stays empty) and exit 0, also where Docker is not installed or does
// not answer (hosted macOS and Windows runners): it says Docker is missing and does not crash. Where kind publishes no build
// (windows/arm64) it must refuse, say why, and fetch nothing. Run it by hand with
//
//	go test -tags medium -run DryRun .
//
// The timeout is a safety net: a freshly built .exe can wait on a virus scan before its first run.

const (
	dryRunSafetyNet  = 10 * time.Minute
	dryRunManifests  = "internal/install/testdata/manifests"
	dryRunFetchesNot = "a dry run fetches nothing"
	releaseCPUMemory = "memoryMiB: 6144" // what the test manifests declare for the CPU model server
	smallCPUMemory   = "memoryMiB: 64"
	pathVariable     = "PATH"
	dockerProgram    = "docker"
)

// hasProgram says whether dir holds a program called name (with the .exe a Windows program carries).
func hasProgram(dir, name string) bool {
	for _, file := range []string{name, name + ".exe"} {
		if st, err := os.Stat(filepath.Join(dir, file)); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// pathWithout is the PATH without the directories that hold one of the programs.
func pathWithout(path string, programs ...string) string {
	var keep []string
	for _, dir := range filepath.SplitList(path) {
		if !slices.ContainsFunc(programs, func(name string) bool { return hasProgram(dir, name) }) {
			keep = append(keep, dir)
		}
	}
	return strings.Join(keep, string(os.PathListSeparator))
}

// hiddenPrograms is what the dry run must not find: helm and kind, and a Docker that is installed but does not answer.
// The installer refuses such a Docker (internal/install tests that), and whether a hosted Windows runner has started
// its Docker yet varies. Hiding a program drops its whole directory, /usr/bin on some Linux machines: the plan needs
// nothing from there.
func hiddenPrograms(ctx context.Context) []string {
	hidden := []string{"helm", "kind"}
	if !dockerAnswers(ctx) {
		hidden = append(hidden, dockerProgram)
	}
	return hidden
}

// dockerAnswers says whether a Docker is installed and its engine answers, asked the way the installer asks. The
// timeout is a safety net for an engine that hangs.
func dockerAnswers(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	return exec.CommandContext(ctx, dockerProgram, "info", "--format", "{{.ServerVersion}}").Run() == nil
}

// dryRunEnv is the environment of the run: the machine's own, but with a PATH that holds none of the hidden programs, a home, a
// cache and a configuration directory that are empty and new, and no KUBEMOOT_HELM, KUBEMOOT_KIND or kubeconfig.
func dryRunEnv(home string, hidden []string) []string {
	set := map[string]string{
		"HOME": home, "USERPROFILE": home, "XDG_CACHE_HOME": filepath.Join(home, ".cache"), "XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"LocalAppData": filepath.Join(home, "AppData", "Local"), "AppData": filepath.Join(home, "AppData", "Roaming"),
		"KUBECONFIG": filepath.Join(home, "no-kubeconfig"),
	}
	drop := map[string]bool{"KUBEMOOT_HELM": true, "KUBEMOOT_KIND": true, "OLLAMA_HOST": true, "KMOOT_MANIFESTS": true}
	var env []string
	for _, kv := range os.Environ() {
		key, value, _ := strings.Cut(kv, "=")
		switch {
		case strings.EqualFold(key, pathVariable):
			env = append(env, key+"="+pathWithout(value, hidden...))
		case drop[strings.ToUpper(key)]:
		default:
			if _, ok := lookupFold(set, key); !ok {
				env = append(env, kv)
			}
		}
	}
	for key, value := range set {
		env = append(env, key+"="+value)
	}
	return env
}

// lookupFold finds key in set ignoring case (Windows names its variables either way).
func lookupFold(set map[string]string, key string) (string, bool) {
	for k, v := range set {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return "", false
}

// buildKmoot builds the plugin for the host platform into a new directory.
func buildKmoot(t *testing.T) string {
	t.Helper()
	name := "kubectl-kmoot"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(t.TempDir(), name)
	ctx, cancel := context.WithTimeout(context.Background(), dryRunSafetyNet)
	defer cancel()
	if b, err := exec.CommandContext(ctx, "go", "build", "-o", out, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	return out
}

// filesUnder lists the regular files under dir.
func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, path)
		}
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return files
}

// smallModelManifests is a copy of the test manifests whose CPU model server declares little memory. The installer
// refuses, also in a dry run, when the machine has less free memory than the install needs, and the free memory of a
// hosted runner varies: the plan is under test here, and internal/install tests the refusal. The install's own 3 GiB
// (install.BaseMemoryMiB) must still be free.
func smallModelManifests(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "manifests")
	if err := os.CopyFS(dir, os.DirFS(dryRunManifests)); err != nil {
		t.Fatal(err)
	}
	values := filepath.Join(dir, "operator-values.yaml")
	text, err := os.ReadFile(values)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(text), releaseCPUMemory); n != 1 {
		t.Fatalf("%s holds %q %d times, want once", values, releaseCPUMemory, n)
	}
	small := strings.Replace(string(text), releaseCPUMemory, smallCPUMemory, 1)
	if err := os.WriteFile(values, []byte(small), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// runDryRun runs the built plugin's install --dry-run in home and returns what it printed and how it ended.
func runDryRun(t *testing.T, binary, home string, hidden []string) (string, error) {
	t.Helper()
	manifests := smallModelManifests(t)
	ctx, cancel := context.WithTimeout(context.Background(), dryRunSafetyNet)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "install", "--dry-run", "--yes", "--plain", "--new-kind", "--model-server", "cpu", "--manifests", manifests)
	cmd.Env = dryRunEnv(home, hidden)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// fetchedUnder lists what the dry run left under home that looks like a fetched tool or its cache.
func fetchedUnder(t *testing.T, home string) []string {
	t.Helper()
	var fetched []string
	for _, f := range filesUnder(t, home) {
		base := strings.ToLower(filepath.Base(f))
		if strings.HasPrefix(base, "helm") || strings.HasPrefix(base, "kind") || strings.Contains(filepath.ToSlash(f), "/kubemoot/tools/") {
			fetched = append(fetched, f)
		}
	}
	return fetched
}

// expectText reports every want that text lacks.
func expectText(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("the output lacks %q:\n%s", want, text)
		}
	}
}

// expectPlan checks a dry run that ends well: the plan with the pinned versions, and a missing Docker named.
func expectPlan(t *testing.T, text string, err error, noDocker bool) {
	t.Helper()
	if err != nil {
		t.Fatalf("the dry run must exit 0: %v\n%s", err, text)
	}
	expectText(t, text, "Dry run: nothing was changed",
		"helm "+toolcache.Version(toolcache.Helm), "kind "+toolcache.Version(toolcache.Kind), dryRunFetchesNot)
	if noDocker && !strings.Contains(strings.ToLower(text), dockerProgram) {
		t.Errorf("Docker is missing and the plan does not say so:\n%s", text)
	}
}

// expectNoKindRefusal checks the documented refusal on a platform kind publishes no build for (windows/arm64): a new
// kind cluster cannot be made there, and the message says what to do instead.
func expectNoKindRefusal(t *testing.T, text string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("kind has no build for this platform and the dry run did not refuse:\n%s", text)
	}
	expectText(t, text, "Nothing was changed", runtime.GOOS+"/"+runtime.GOARCH, "KUBEMOOT_KIND", "--context")
}

func TestRealDryRunPrintsThePlanAndFetchesNothing(t *testing.T) {
	home := t.TempDir()
	hidden := hiddenPrograms(t.Context())
	text, err := runDryRun(t, buildKmoot(t), home, hidden)
	// Named, not read from the pins: a pin lost for another platform must fail here.
	if runtime.GOOS == "windows" && runtime.GOARCH == "arm64" {
		expectNoKindRefusal(t, text, err)
	} else {
		expectPlan(t, text, err, slices.Contains(hidden, dockerProgram))
	}
	for _, f := range fetchedUnder(t, home) {
		t.Errorf("the dry run fetched %s", f)
	}
}

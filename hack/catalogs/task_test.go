package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// This file holds what stands around the program: the task that pulls and
// writes, the signer that it accepts, and the weekly look. The task and the
// steps of the workflow run here in a copy of the repository, with a tool in
// the place of opm-docs and of gh.

const root = "../.."

// --- the signer ---

// TestOnlyTheWorkflowOfTheDocumentationSigns: the configuration of the pull
// names the one workflow that may sign, at its releases, for the repository of
// the catalog, and takes every version from 4.5 on.
func TestOnlyTheWorkflowOfTheDocumentationSigns(t *testing.T) {
	b, err := os.ReadFile("bundles.cue")
	if err != nil {
		t.Fatalf("the pull has no configuration: %v", err)
	}
	conf := strings.Join(strings.Fields(string(b)), "")
	for _, want := range []string{
		`registry:"ghcr.io/open-platform-model/docs"`,
		`issuer:"https://token.actions.githubusercontent.com"`,
		`workflow:"https://github.com/open-platform-model/docs-kit/.github/workflows/publish.yml"`,
		`refs:["refs/tags/v[0-9]*"]`,
		`repo:"open-platform-model/catalog_opm"`,
		`from:"4.5"`,
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("the configuration lacks %s", want)
		}
	}
	if n := strings.Count(conf, "workflow:"); n != 1 {
		t.Errorf("the configuration names %d workflows, want one", n)
	}
}

// --- the task ---

// tool writes a program for the PATH, or one that the task calls.
func tool(t *testing.T, file, script string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("#!/usr/bin/env bash\nset -euo pipefail\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

// copied is a copy of what the task needs of the repository, with an opm-docs
// that says the pinned version and pulls with this script.
func copied(t *testing.T, pull string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"Taskfile.yml", ".tasks", ".opm-docs-version", "go.mod", "go.sum", "hack/catalogs", "internal/catalogs"} {
		from := filepath.Join(root, name)
		info, err := os.Stat(from)
		if err != nil {
			t.Fatal(err)
		}
		if info.IsDir() {
			err = os.CopyFS(filepath.Join(dir, name), os.DirFS(from))
		} else {
			var b []byte
			if b, err = os.ReadFile(filepath.Clean(from)); err == nil {
				err = os.WriteFile(filepath.Join(dir, name), b, 0o600)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	pin := strings.TrimPrefix(strings.TrimSpace(read(t, filepath.Join(root, ".opm-docs-version"))), "v")
	tool(t, filepath.Join(dir, ".bin", "opm-docs"), `if [ "$1" = version ]; then echo "opm-docs `+pin+`"; exit 0; fi
echo "$*" >>"`+dir+`/asked"
out=.bundles
while [ $# -gt 0 ]; do case "$1" in --out) out=$2; shift ;; --out=*) out=${1#--out=} ;; esac; shift; done
`+pull)
	return dir
}

const dataFile = "internal/catalogs/catalogs.json"

// updated runs the task in dir, over a file with other data.
func updated(t *testing.T, dir string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("task"); err != nil {
		t.Skip("task is not installed")
	}
	if err := os.WriteFile(filepath.Join(dir, dataFile), []byte("the data of before"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "task", "catalogs:update")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestTheTaskWritesWhatWasPulled: it pulls with the configuration of the
// repository and nothing else, and the program writes the file.
func TestTheTaskWritesWhatWasPulled(t *testing.T) {
	from := pulled(t, map[string]string{"4.11": bundle(schema, "4.11.0")})
	dir := copied(t, `mkdir -p "$out" && cp -r "`+from+`/." "$out/"`)
	out, err := updated(t, dir)
	if err != nil {
		t.Fatalf("the task fails: %v\n%s", err, out)
	}
	if got := read(t, filepath.Join(dir, dataFile)); !strings.Contains(got, "The container of 4.11.0") {
		t.Errorf("the file does not hold what was pulled: %.200s", got)
	}
	asked := read(t, filepath.Join(dir, "asked"))
	if !strings.HasPrefix(asked, "pull ") || !strings.Contains(asked, "hack/catalogs/bundles.cue") || strings.Contains(asked, "--local") {
		t.Errorf("opm-docs was asked for %q, want a pull with hack/catalogs/bundles.cue and no local bundle", asked)
	}
}

// TestAPullThatIsRefusedChangesNothing: opm-docs refuses a bundle that another
// workflow signed, and may have unpacked others before that.
func TestAPullThatIsRefusedChangesNothing(t *testing.T) {
	from := pulled(t, map[string]string{"4.11": bundle(schema, "4.11.0")})
	dir := copied(t, `mkdir -p "$out" && cp -r "`+from+`/." "$out/"
echo "no signature of the accepted workflow" >&2; exit 1`)
	out, err := updated(t, dir)
	if err == nil {
		t.Errorf("the task does not fail: %s", out)
	}
	if !strings.Contains(out, "no signature of the accepted workflow") {
		t.Errorf("the task does not say why: %s", out)
	}
	if got := read(t, filepath.Join(dir, dataFile)); got != "the data of before" {
		t.Errorf("the file changed: %.200s", got)
	}
}

// --- the weekly look ---

type workflow struct {
	// YAML reads the word on as a yes.
	On          map[string]any    `json:"true"`
	Permissions map[string]string `json:"permissions"`
	Jobs        map[string]struct {
		If          string            `json:"if"`
		Permissions map[string]string `json:"permissions"`
		Env         map[string]string `json:"env"`
		Steps       []struct {
			Name string            `json:"name"`
			If   string            `json:"if"`
			Uses string            `json:"uses"`
			Run  string            `json:"run"`
			Env  map[string]string `json:"env"`
		} `json:"steps"`
	} `json:"jobs"`
}

func weekly(t *testing.T) workflow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "catalogs.yml"))
	if err != nil {
		t.Fatalf("there is no weekly look: %v", err)
	}
	var w workflow
	if err := yaml.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Jobs) != 1 {
		t.Fatalf("the workflow has %d jobs, want one", len(w.Jobs))
	}
	return w
}

// TestTheWeeklyLookMayReadAndWriteIssues: once a week, and no other right.
func TestTheWeeklyLookMayReadAndWriteIssues(t *testing.T) {
	w := weekly(t)
	schedule, ok := w.On["schedule"].([]any)
	if !ok || len(schedule) != 1 || !regexp.MustCompile(`cron:\d+ \d+ \* \* \d\b`).MatchString(fmt.Sprint(schedule[0])) {
		t.Errorf("it runs at %v, want once a week", w.On["schedule"])
	}
	for _, event := range []string{"pull_request", "pull_request_target", "push"} {
		if _, ok := w.On[event]; ok {
			t.Errorf("it runs on %s too", event)
		}
	}
	rights := w.Permissions
	for _, job := range w.Jobs {
		if job.Permissions != nil {
			rights = job.Permissions
		}
	}
	if len(rights) != 2 || rights["contents"] != "read" || rights["issues"] != "write" {
		t.Errorf("it has the rights %v, want to read the contents and to write issues", rights)
	}
}

// look runs the steps of the workflow in a repository. Where the bundles are
// newer the task changes the file, and gh knows the issues that were opened.
type look struct {
	dir, bin string
}

func newLook(t *testing.T) look {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	l := look{dir: t.TempDir(), bin: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(l.dir, filepath.Dir(dataFile)), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.dir, dataFile), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(l.dir, ".github"), os.DirFS(filepath.Join(root, ".github"))); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "start"}} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = l.dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	state := l.bin
	tool(t, filepath.Join(l.bin, "task"), `case "$*" in
*catalogs:update*) cat "`+state+`/published" >`+dataFile+`; if [ -e "`+state+`/refused" ]; then exit 1; fi ;;
esac`)
	tool(t, filepath.Join(l.bin, "gh"), `issues="`+state+`/issues"; touch "$issues"
echo "$*" >>"`+state+`/asked"
if [ "$1 $2" = "issue create" ]; then
  title= body=
  while [ $# -gt 0 ]; do case "$1" in
    --title|-t) title=$2; shift ;; --body|-b) body=$2; shift ;; --body-file|-F) body=$(cat "$2"); shift ;; esac; shift; done
  jq -nc --arg t "$title" --arg b "$body" '{number: 12, title: $t, body: $b, state: "OPEN", url: "https://example.com/12"}' >>"$issues"
elif [ "$1 $2" = "issue list" ]; then
  q=.; while [ $# -gt 0 ]; do case "$1" in --jq|-q) q=$2; shift ;; esac; shift; done
  jq -s . "$issues" | jq -r "$q"
fi`)
	l.publish(t, "old\n")
	return l
}

func (l look) publish(t *testing.T, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.bin, "published"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// run runs each command of the workflow, as one weekly run does.
func (l look) run(t *testing.T) error {
	t.Helper()
	w := weekly(t)
	checkout := exec.CommandContext(t.Context(), "git", "checkout", "-q", "--", ".")
	checkout.Dir = l.dir
	if out, err := checkout.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, job := range w.Jobs {
		for _, step := range job.Steps {
			if step.Run == "" {
				continue
			}
			if step.If != "" || strings.Contains(step.Run, "${{") {
				t.Fatalf("the step %q has an expression of GitHub, which the test cannot read: let the script decide", step.Name)
			}
			cmd := exec.CommandContext(t.Context(), "bash", "-eo", "pipefail", "-c", step.Run)
			cmd.Dir = l.dir
			cmd.Env = append(os.Environ(), "PATH="+l.bin+":"+os.Getenv("PATH"), "GITHUB_REPOSITORY=o/r")
			for _, env := range []map[string]string{job.Env, step.Env} {
				for k, v := range env {
					cmd.Env = append(cmd.Env, k+"="+v)
				}
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("the step %q: %w: %s", step.Name, err, out)
			}
		}
	}
	return nil
}

// opened are the issues that gh was asked to open, a line for each.
func (l look) opened(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(l.bin, "issues"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(strings.Split(string(b), "\n"), func(s string) bool { return s == "" })
}

// TestTheWeeklyLookOpensOneIssue: none when nothing is new, one that names the
// task when something is, and no second one while that is open.
func TestTheWeeklyLookOpensOneIssue(t *testing.T) {
	l := newLook(t)
	if err := l.run(t); err != nil {
		t.Fatal(err)
	}
	if got := l.opened(t); len(got) != 0 {
		t.Errorf("nothing is new, and it opened %q", got)
	}
	l.publish(t, "new\n")
	for run := range 2 {
		if err := l.run(t); err != nil {
			t.Fatal(err)
		}
		got := l.opened(t)
		if len(got) != 1 {
			t.Fatalf("after run %d there are %d issues, want one: %q", run+1, len(got), got)
		}
		if !strings.Contains(got[0], "task catalogs:update") {
			t.Errorf("the issue does not name the task: %s", got[0])
		}
	}
	asked := read(t, filepath.Join(l.bin, "asked"))
	if regexp.MustCompile(`(?m)^issue list.*(--state|-s)[ =](all|closed)`).MatchString(asked) {
		t.Errorf("it looks at issues that are closed too: %s", asked)
	}
}

// TestAWeeklyLookThatCannotVerifyFails: a bundle that is refused is no new
// version, so the run is red and opens no issue.
func TestAWeeklyLookThatCannotVerifyFails(t *testing.T) {
	l := newLook(t)
	l.publish(t, "new\n")
	if err := os.WriteFile(filepath.Join(l.bin, "refused"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := l.run(t); err == nil {
		t.Error("the run does not fail")
	}
	if got := l.opened(t); len(got) != 0 {
		t.Errorf("it opened %q", got)
	}
}

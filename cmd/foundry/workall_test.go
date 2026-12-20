package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// newAllWorld is newWorkWorld with one origin acme/<name> and one checkout under <home>/checkouts per name;
// each repo's fake gh state is <root>/gh-<name>.json.
func newAllWorld(t *testing.T, names ...string) *world {
	t.Helper()
	w := newWorkWorld(t)
	w.env = append(w.env, "FAKE_STATE="+filepath.Join(w.root, "gh-{repo}.json"))
	for _, name := range names {
		seed := filepath.Join(w.root, "seed-"+name)
		w.git("", "init", "-q", "-b", "main", seed)
		w.write(seed, "foundry.toml", "checks = [\"true\"]\nverify = [\"true\"]\n")
		w.write(seed, "calc.go", "package calc\n")
		w.git(seed, "add", ".")
		w.git(seed, "commit", "-qm", "seed")
		origin := filepath.Join(w.root, "remotes", "acme", name+".git")
		w.git("", "clone", "-q", "--bare", seed, origin)
		w.git("", "clone", "-q", origin, filepath.Join(w.home, "checkouts", name))
	}
	return w
}

func (w *world) setGHOf(name, js string) {
	os.WriteFile(filepath.Join(w.root, "gh-"+name+".json"), []byte(js), 0o644)
}

func (w *world) ghOf(name string) ghState {
	var s ghState
	b, _ := os.ReadFile(filepath.Join(w.root, "gh-"+name+".json"))
	json.Unmarshal(b, &s)
	return s
}

func (w *world) workAll() (string, string, int) { return w.foundry("work", "--all") }

func (w *world) config(line string) {
	f, _ := os.OpenFile(filepath.Join(w.home, "config.toml"), os.O_APPEND|os.O_WRONLY, 0o644)
	fmt.Fprintln(f, line)
	f.Close()
}

// mostAtOnce is the largest number of agents running at one instant, from the claude-<n>.span files.
func (w *world) mostAtOnce(issues ...int) int {
	type edge struct {
		at    int64
		delta int
	}
	var edges []edge
	for _, n := range issues {
		f, err := os.Open(filepath.Join(w.root, "claude-"+strconv.Itoa(n)+".span"))
		if err != nil {
			w.t.Fatalf("issue %d: no span file", n)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			kind, at, _ := strings.Cut(sc.Text(), " ")
			ns, _ := strconv.ParseInt(at, 10, 64)
			edges = append(edges, edge{ns, map[string]int{"start": 1, "end": -1}[kind]})
		}
		f.Close()
	}
	slices.SortFunc(edges, func(a, b edge) int {
		if a.at != b.at {
			return int(a.at - b.at)
		}
		return a.delta - b.delta
	})
	cur, most := 0, 0
	for _, e := range edges {
		cur += e.delta
		most = max(most, cur)
	}
	return most
}

func TestWorkAllRunsReposInParallelUpToTheCap(t *testing.T) {
	w := newAllWorld(t, "a", "b", "c")
	w.config("max_parallel = 2")
	for i, name := range []string{"a", "b", "c"} {
		w.setGHOf(name, `{"issues":[`+fmt.Sprintf(readyIssue, i+1, i+1, ago(time.Hour))+`]}`)
		w.scenario(i+1, "slow")
	}
	out, errOut, code := w.workAll()
	if code != 0 {
		t.Fatalf("code %d\n%s%s", code, out, errOut)
	}
	for _, name := range []string{"a", "b", "c"} {
		if prs := w.ghOf(name).PRs; len(prs) != 1 {
			t.Fatalf("%s: prs %+v\n%s", name, prs, out)
		}
		if !strings.Contains(out, "acme/"+name+" #") {
			t.Errorf("no line for acme/%s:\n%s", name, out)
		}
	}
	if most := w.mostAtOnce(1, 2, 3); most != 2 {
		t.Fatalf("at most %d agents at once, want 2", most)
	}
}

func TestWorkAllSkipsARepoAnotherRunHolds(t *testing.T) {
	w := newAllWorld(t, "a", "b", "c")
	for i, name := range []string{"a", "b", "c"} {
		w.setGHOf(name, `{"issues":[`+fmt.Sprintf(readyIssue, i+1, i+1, ago(time.Hour))+`]}`)
	}
	os.MkdirAll(filepath.Join(w.home, "locks", "acme"), 0o755)
	f, _ := os.OpenFile(filepath.Join(w.home, "locks", "acme", "b.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	out, _, code := w.workAll()
	if code != 0 || len(w.ghOf("a").PRs) != 1 || len(w.ghOf("c").PRs) != 1 || w.ghOf("b").Writes != 0 {
		t.Fatalf("code %d a %d c %d b writes %d\n%s", code, len(w.ghOf("a").PRs), len(w.ghOf("c").PRs), w.ghOf("b").Writes, out)
	}
	if !strings.Contains(out, "skip: another foundry work run holds acme/b") {
		t.Fatalf("no skip line:\n%s", out)
	}
}

func TestWorkAllGivesEachRepoItsOwnAgentHome(t *testing.T) {
	w := newAllWorld(t, "a", "b")
	for i, name := range []string{"a", "b"} {
		w.setGHOf(name, `{"issues":[`+fmt.Sprintf(readyIssue, i+1, i+1, ago(time.Hour))+`]}`)
		w.scenario(i+1, "slow")
	}
	if out, _, code := w.workAll(); code != 0 {
		t.Fatalf("code %d\n%s", code, out)
	}
	for n, want := range map[int]string{1: filepath.Join("agent", "acme", "a"), 2: filepath.Join("agent", "acme", "b")} {
		b, _ := os.ReadFile(filepath.Join(w.root, "claude-"+strconv.Itoa(n)+".env"))
		if !slices.ContainsFunc(strings.Split(string(b), "\n"), func(l string) bool { return strings.HasPrefix(l, "HOME=") && strings.HasSuffix(l, want) }) {
			t.Fatalf("issue %d: HOME not under %s", n, want)
		}
	}
	b, err := os.ReadFile(filepath.Join(w.home, "runs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if !json.Valid([]byte(line)) {
			t.Fatalf("runs.jsonl line does not parse: %q", line)
		}
	}
}

func TestWorkAllRunsTheRestWhenOneCheckoutIsBroken(t *testing.T) {
	w := newAllWorld(t, "a")
	os.MkdirAll(filepath.Join(w.home, "checkouts", "junk"), 0o755)
	w.setGHOf("a", `{"issues":[`+fmt.Sprintf(readyIssue, 1, 1, ago(time.Hour))+`]}`)
	out, errOut, code := w.workAll()
	if code != 1 || len(w.ghOf("a").PRs) != 1 || !strings.Contains(out+errOut, "junk") {
		t.Fatalf("code %d prs %d\n%s%s", code, len(w.ghOf("a").PRs), out, errOut)
	}
}

func TestWorkAllWithNoCheckoutsDoesNothing(t *testing.T) {
	w := newWorkWorld(t)
	out, _, code := w.workAll()
	if code != 0 || !strings.Contains(out, "nothing to work") {
		t.Fatalf("code %d\n%s", code, out)
	}
}

func TestWorkAllTraceHasOneChildPerRepo(t *testing.T) {
	sink := startSink(t)
	w := newAllWorld(t, "a", "b")
	w.exportTo(sink)
	for i, name := range []string{"a", "b"} {
		w.setGHOf(name, `{"issues":[`+fmt.Sprintf(readyIssue, i+1, i+1, ago(time.Hour))+`]}`)
	}
	if out, _, code := w.workAll(); code != 0 {
		t.Fatalf("code %d\n%s", code, out)
	}
	spans := sink.spans()
	roots := named(spans, "foundry.work.all")
	if len(roots) != 1 {
		t.Fatalf("roots %+v", roots)
	}
	runs := named(spans, "foundry.work")
	if len(runs) != 2 || runs[0].Parent != roots[0].ID || runs[1].Parent != roots[0].ID {
		t.Fatalf("runs %+v root %+v", runs, roots[0])
	}
}

func TestWorkAllStopsEveryRepoOnSIGTERM(t *testing.T) {
	w := newAllWorld(t, "a", "b")
	for i, name := range []string{"a", "b"} {
		w.setGHOf(name, `{"issues":[`+fmt.Sprintf(readyIssue, i+1, i+1, ago(time.Hour))+`]}`)
		w.scenario(i+1, "hang")
	}
	c := exec.Command(bin, "work", "--all")
	c.Dir, c.Env = w.root, w.env
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	pids := map[int]int{}
	deadline := time.Now().Add(20 * time.Second)
	for len(pids) < 2 && time.Now().Before(deadline) {
		for _, n := range []int{1, 2} {
			b, _ := os.ReadFile(filepath.Join(w.root, "claude-"+strconv.Itoa(n)+".child"))
			if pid, _ := strconv.Atoi(strings.TrimSpace(string(b))); pid != 0 {
				pids[n] = pid
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(pids) < 2 {
		c.Process.Kill()
		t.Fatalf("agents started: %v", pids)
	}
	c.Process.Signal(syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		c.Process.Kill()
		t.Fatal("foundry did not exit within 10s of SIGTERM")
	}
	for n, pid := range pids {
		if running(pid, 3*time.Second) {
			t.Fatalf("issue %d: child %d still running", n, pid)
		}
	}
}

func TestWorkAllRunsTheSameIssueNumberInTwoRepos(t *testing.T) {
	w := newAllWorld(t, "a", "b")
	for _, name := range []string{"a", "b"} {
		w.setGHOf(name, `{"issues":[`+fmt.Sprintf(readyIssue, 1, 1, ago(time.Hour))+`]}`)
	}
	out, errOut, code := w.workAll()
	if code != 0 || len(w.ghOf("a").PRs) != 1 || len(w.ghOf("b").PRs) != 1 {
		t.Fatalf("code %d a %d b %d\n%s%s", code, len(w.ghOf("a").PRs), len(w.ghOf("b").PRs), out, errOut)
	}
}

func TestWorkAllChecksTheBotLoginOnceAndExitsTwo(t *testing.T) {
	w := newAllWorld(t, "a", "b")
	for _, name := range []string{"a", "b"} {
		w.setGHOf(name, `{"user":"Foundry-Bot2","issues":[`+fmt.Sprintf(readyIssue, 1, 1, ago(time.Hour))+`]}`)
	}
	out, errOut, code := w.workAll()
	if code != 2 || strings.Count(errOut, `"Foundry-Bot2"`) != 1 || w.ghOf("a").Writes+w.ghOf("b").Writes != 0 {
		t.Fatalf("code %d\n%s%s", code, out, errOut)
	}
}

func TestWorkAllReadsTheBotLoginFromARealCheckout(t *testing.T) {
	w := newAllWorld(t, "a")
	os.MkdirAll(filepath.Join(w.home, "checkouts", "0junk"), 0o755)
	w.setGHOf("a", `{"user":"Foundry-Bot2","issues":[`+fmt.Sprintf(readyIssue, 1, 1, ago(time.Hour))+`]}`)
	out, errOut, code := w.workAll()
	if code != 2 || !strings.Contains(errOut, `"Foundry-Bot2"`) || w.ghOf("a").Writes != 0 {
		t.Fatalf("code %d\n%s%s", code, out, errOut)
	}
}

func TestWorkAllSkipsADirectoryThatOnlyResolvesToAParentRepo(t *testing.T) {
	w := newAllWorld(t, "a")
	w.git("", "init", "-q", "-b", "main", w.home)
	w.write(w.home, "foundry.toml", "checks = [\"true\"]\nverify = [\"true\"]\n")
	w.git("", "clone", "-q", "--bare", w.home, filepath.Join(w.root, "remotes", "acme", "home.git"))
	w.git(w.home, "remote", "add", "origin", filepath.Join(w.root, "remotes", "acme", "home.git"))
	os.MkdirAll(filepath.Join(w.home, "checkouts", "junk"), 0o755)
	issue := `{"issues":[` + fmt.Sprintf(readyIssue, 1, 1, ago(time.Hour)) + `]}`
	w.setGHOf("a", issue)
	w.setGHOf("home", issue)
	out, errOut, code := w.workAll()
	if code != 1 || !strings.Contains(out+errOut, "is not the top of a git repo") || len(w.ghOf("a").PRs) != 1 || w.ghOf("home").Writes != 0 {
		t.Fatalf("code %d home writes %d\n%s%s", code, w.ghOf("home").Writes, out, errOut)
	}
}

func TestWorkAllWorksASymlinkedCheckout(t *testing.T) {
	w := newAllWorld(t, "a")
	real := filepath.Join(w.root, "elsewhere", "a")
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.Rename(filepath.Join(w.home, "checkouts", "a"), real)
	os.Symlink(real, filepath.Join(w.home, "checkouts", "a"))
	w.setGHOf("a", `{"issues":[`+fmt.Sprintf(readyIssue, 1, 1, ago(time.Hour))+`]}`)
	out, errOut, code := w.workAll()
	if code != 0 || len(w.ghOf("a").PRs) != 1 {
		t.Fatalf("code %d\n%s%s", code, out, errOut)
	}
}

func TestWorkAllStartsNoQueuedRepoAfterSIGTERM(t *testing.T) {
	w := newAllWorld(t, "a", "b")
	w.config("max_parallel = 1")
	for i, name := range []string{"a", "b"} {
		w.setGHOf(name, `{"issues":[`+fmt.Sprintf(readyIssue, i+1, i+1, ago(time.Hour))+`]}`)
		w.scenario(i+1, "hang")
	}
	var out bytes.Buffer
	c := exec.Command(bin, "work", "--all")
	c.Dir, c.Env, c.Stdout, c.Stderr = w.root, w.env, &out, &out
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	queued := ""
	for deadline := time.Now().Add(20 * time.Second); queued == "" && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(w.root, "claude-1.child")); err == nil {
			queued = "b"
		} else if _, err := os.Stat(filepath.Join(w.root, "claude-2.child")); err == nil {
			queued = "a"
		}
	}
	if queued == "" {
		c.Process.Kill()
		t.Fatal("no agent started")
	}
	c.Process.Signal(syscall.SIGTERM)
	c.Wait()
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(l, queued+" ") || strings.HasPrefix(l, "acme/"+queued+" ") {
			t.Fatalf("queued repo %s ran after SIGTERM:\n%s", queued, out.String())
		}
	}
}

func TestWorkAllSkipsACheckoutThatIsNotOptedIn(t *testing.T) {
	w := newAllWorld(t, "a")
	plain := filepath.Join(w.home, "checkouts", "plain")
	w.git("", "init", "-q", "-b", "main", plain)
	w.setGHOf("a", `{"issues":[`+fmt.Sprintf(readyIssue, 1, 1, ago(time.Hour))+`]}`)
	out, errOut, code := w.workAll()
	if code != 0 || !strings.Contains(out, "plain skip: ") || errOut != "" || len(w.ghOf("a").PRs) != 1 {
		t.Fatalf("code %d\n%s%s", code, out, errOut)
	}
}

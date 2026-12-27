// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"jerformance/internal/sys"
)

// The test binary doubles as helper programs.
func TestMain(m *testing.M) {
	switch os.Getenv("JF_HELPER") {
	case "job": // appends "start"/"end" around a short piece of work
		log := func(s string) {
			f, _ := os.OpenFile(os.Getenv("JF_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			fmt.Fprintln(f, s, os.Args[len(os.Args)-1])
			f.Close()
		}
		log("start")
		time.Sleep(150 * time.Millisecond)
		log("end")
		os.Exit(0)
	case "exit7":
		os.Exit(7)
	case "args":
		for _, a := range os.Args[1:] {
			fmt.Println(a)
		}
		os.Exit(0)
	case "run": // jerformance run --class heavy
		os.Setenv("JF_HELPER", os.Getenv("JF_INNER"))
		e, err := Open()
		if err != nil {
			panic(err)
		}
		code, err := e.Run(os.Args[1:], os.Getenv("JF_CLASS"), true, os.Stderr)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	case "sleep":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func testEngine(t *testing.T, heavy, total int) *Engine {
	t.Helper()
	// Turkish letters and a space, as in many real user directories
	home := filepath.Join(t.TempDir(), "Çalışma ğüşiöç dizini")
	t.Setenv("JERFORMANCE_HOME", home)
	t.Setenv("JERFORMANCE_FAKE_SENSOR", "green")
	t.Setenv("JERFORMANCE_JOB", "")
	c := DefaultConfig()
	c.Limits = Limits{heavy, total}
	if err := SaveConfig(home, c); err != nil {
		t.Fatal(err)
	}
	e, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func rq(id string, c Class) Request {
	return Request{ID: id, Tool: "t", Session: "s", Verdict: Verdict{Class: c, Label: c.String()}}
}

func try(e *Engine, r Request) bool {
	o, _ := e.Acquire(context.Background(), r, time.Millisecond, nil)
	return o.Admitted
}

// Two different tools send ten heavy jobs at once; the shared limit is two.
func TestTwoToolsShareOneLimit(t *testing.T) {
	e := testEngine(t, 2, 4)
	log := filepath.Join(e.Home, "log.txt")
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 { // tool one: the launcher, in its own process
				c := exec.Command(os.Args[0], os.Args[0], fmt.Sprint("job", i))
				c.Env = append(os.Environ(), "JF_HELPER=run", "JF_INNER=job", "JF_CLASS=heavy", "JF_LOG="+log)
				if b, err := c.CombinedOutput(); err != nil {
					errs <- fmt.Errorf("%v: %s", err, b)
				}
				return
			}
			// tool two: the way a hook does it, reserve, let the agent run it, report
			id := JobID("agent", fmt.Sprint(i))
			o, err := e.Acquire(context.Background(), Request{ID: id, Tool: "agent", Session: "x", Verdict: Verdict{Class: Heavy, Label: "x"}}, time.Minute, nil)
			if err != nil || !o.Admitted {
				errs <- fmt.Errorf("job %d not admitted: %v %+v", i, err, o)
				return
			}
			c := exec.Command(os.Args[0], fmt.Sprint("job", i))
			c.Env = append(os.Environ(), "JF_HELPER=job", "JF_LOG="+log)
			if err := c.Run(); err != nil {
				errs <- err
			}
			e.Finish(id)
			e.Finish(id) // a repeated report must not free someone else's place
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	f, err := os.Open(log)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cur, peak, ends := 0, 0, map[string]int{}
	for sc := bufio.NewScanner(f); sc.Scan(); {
		w := strings.Fields(sc.Text())
		if w[0] == "start" {
			cur++
			peak = max(peak, cur)
		} else {
			cur--
			ends[w[1]]++
		}
	}
	if peak != 2 {
		t.Errorf("peak was %d, want exactly 2 (limit held and used)", peak)
	}
	if len(ends) != 10 {
		t.Errorf("%d of 10 jobs finished", len(ends))
	}
	for j, n := range ends {
		if n != 1 {
			t.Errorf("%s ran %d times", j, n)
		}
	}
	if s, _ := e.Status(); len(s.Jobs) != 0 {
		t.Errorf("queue not empty: %+v", s.Jobs)
	}
}

func TestDuplicateEventsCountOnce(t *testing.T) {
	e := testEngine(t, 1, 3)
	if !try(e, rq("a", Heavy)) || !try(e, rq("a", Heavy)) {
		t.Fatal("the same call reported twice must pass twice")
	}
	if s, _ := e.Status(); s.InUse.Heavy != 1 {
		t.Fatalf("counted %d times", s.InUse.Heavy)
	}
	if try(e, rq("b", Heavy)) {
		t.Fatal("limit exceeded")
	}
	e.Finish("a")
	e.Finish("a")
	if !try(e, rq("b", Heavy)) || try(e, rq("c", Heavy)) {
		t.Fatal("double release changed the count")
	}
}

func TestNormalPassesHeavyButCannotStarveIt(t *testing.T) {
	e := testEngine(t, 1, 2)
	try(e, rq("h1", Heavy))
	got := make(chan string, 2)
	wait := func(id string, c Class) {
		if o, _ := e.Acquire(context.Background(), rq(id, c), 20*time.Second, nil); o.Admitted {
			got <- id
		}
	}
	go wait("h2", Heavy)
	time.Sleep(400 * time.Millisecond)
	if !try(e, rq("n1", Normal)) {
		t.Fatal("a normal job was blocked by the heavy limit")
	}
	go wait("n2", Normal) // both places taken; h2 is older
	time.Sleep(400 * time.Millisecond)
	e.Finish("h1") // now h2 and n2 both fit: the older one goes first
	if first := <-got; first != "h2" {
		t.Fatalf("%s overtook the older heavy job", first)
	}
	e.Finish("n1")
	<-got
}

func TestCriticalHoldsHeavyWork(t *testing.T) {
	e := testEngine(t, 2, 4)
	f := filepath.Join(e.Home, "level")
	os.WriteFile(f, []byte("critical"), 0o600)
	e.Sensor = FakeSensor(f)
	o, _ := e.Acquire(context.Background(), rq("a", Heavy), 700*time.Millisecond, nil)
	if o.Admitted || !strings.Contains(o.Reason, "CRITICAL") {
		t.Fatalf("got %+v", o)
	}
	if !try(e, rq("n", Normal)) {
		t.Fatal("normal work should still be possible one at a time")
	}
	e.Finish("n")
	os.WriteFile(f, []byte("green"), 0o600)
	if o, _ = e.Acquire(context.Background(), rq("a", Heavy), 20*time.Second, nil); !o.Admitted {
		t.Fatalf("did not resume after recovery: %+v", o)
	}
}

func TestSensorFailureIsNotLoad(t *testing.T) {
	e := testEngine(t, 1, 2)
	for _, v := range []string{"error", "unknown"} {
		e.Sensor = FakeSensor(v)
		e.with(func(s *state) bool { s.Health = Health{}; return true })
		if !try(e, rq(v, Heavy)) {
			t.Errorf("%s: work was held back", v)
		}
		e.Finish(v)
	}
}

func TestCrashedOwnersAreCollected(t *testing.T) {
	e := testEngine(t, 1, 2)
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "JF_HELPER=sleep")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	r := rq("a", Heavy)
	r.Owner = sys.RefOf(c.Process.Pid)
	if !try(e, r) || try(e, rq("b", Heavy)) {
		t.Fatal("setup")
	}
	old := e.Now
	e.Now = func() time.Time { return old().Add(5 * time.Hour) }
	if try(e, rq("b", Heavy)) {
		t.Fatal("a living job was dropped because of its age")
	}
	e.Now = old
	c.Process.Kill()
	c.Wait()
	if !try(e, rq("b", Heavy)) {
		t.Fatal("place of a dead process was not freed")
	}
}

func TestReusedPIDIsNotTheSameProcess(t *testing.T) {
	r := sys.Self()
	if !r.Alive() {
		t.Fatal("self should be alive")
	}
	r.Start--
	if r.Alive() {
		t.Fatal("another start time means another process")
	}
}

func TestBackgroundKeepsItsPlaceUntilItEnds(t *testing.T) {
	e := testEngine(t, 1, 3)
	out := filepath.Join(e.Home, "out.txt")
	os.WriteFile(out, []byte("working\n"), 0o600)
	try(e, rq("bg", Heavy))
	e.ToBackground("bg", out)
	e.EndScope("t", "s", "", false) // the turn ends, the work goes on
	if try(e, rq("b", Heavy)) {
		t.Fatal("background work lost its place")
	}
	os.WriteFile(out, []byte("working\n[exited with code 0]\n"), 0o600)
	if !try(e, rq("b", Heavy)) {
		t.Fatal("place not freed after the end marker")
	}
}

func TestScopes(t *testing.T) {
	e := testEngine(t, 3, 5)
	main, sub := rq("main", Heavy), rq("sub", Heavy)
	sub.Agent = "helper"
	try(e, main)
	try(e, sub)
	e.EndScope("t", "s", "", false)
	if s, _ := e.Status(); len(s.Jobs) != 1 || s.Jobs[0].ID != "sub" {
		t.Fatalf("main turn end must leave the subagent's job: %+v", s.Jobs)
	}
	e.EndScope("t", "s", "", true)
	if s, _ := e.Status(); len(s.Jobs) != 0 {
		t.Fatal("session end must free everything")
	}
}

func TestDamagedStateRecovers(t *testing.T) {
	e := testEngine(t, 1, 2)
	os.WriteFile(filepath.Join(e.Home, "state.json"), []byte("{broken"), 0o600)
	if !try(e, rq("a", Heavy)) {
		t.Fatal("damaged state blocked work")
	}
}

func TestServerDoesNotHoldAPlaceForever(t *testing.T) {
	e := testEngine(t, 1, 1)
	r := rq("srv", Normal)
	r.Verdict.Server = true
	try(e, r)
	if try(e, rq("n", Normal)) {
		t.Fatal("a starting server counts")
	}
	old := e.Now
	e.Now = func() time.Time { return old().Add(time.Minute) }
	if !try(e, rq("n", Normal)) {
		t.Fatal("a settled server should not count")
	}
}

func helper(t *testing.T, inner, class string, argv ...string) (string, int) {
	t.Helper()
	c := exec.Command(os.Args[0], argv...)
	c.Env = append(os.Environ(), "JF_HELPER=run", "JF_INNER="+inner, "JF_CLASS="+class)
	b, err := c.Output()
	if _, ok := err.(*exec.ExitError); err != nil && !ok {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n"), c.ProcessState.ExitCode()
}

func TestRunKeepsArgumentsAndExitCode(t *testing.T) {
	testEngine(t, 1, 2)
	args := []string{"a b", `q"uote`, "%PATH%", "$HOME", "x&echo hacked", "", "ğüş ç", `back\slash\`, "*"}
	out, code := helper(t, "args", "heavy", append([]string{os.Args[0]}, args...)...)
	if want := strings.Join(args, "\n") + "\n"; code != 0 || out != want {
		t.Errorf("code %d\ngot  %q\nwant %q", code, out, want)
	}
	if _, code = helper(t, "exit7", "normal", os.Args[0]); code != 7 {
		t.Errorf("exit code %d, want 7", code)
	}
	if _, code = helper(t, "", "normal", "no-such-program-here"); code != 127 {
		t.Errorf("missing program gave %d", code)
	}
}

// A watcher left running in one session must not slow every other session down.
func TestOrdinaryBackgroundWorkStopsCountingHeavyDoesNot(t *testing.T) {
	e := testEngine(t, 1, 2)
	out := filepath.Join(e.Home, "out.txt")
	os.WriteFile(out, []byte("working\n"), 0o600)
	for id, c := range map[string]Class{"watch": Normal, "build": Heavy} {
		if !try(e, rq(id, c)) {
			t.Fatal("setup")
		}
		e.ToBackground(id, out)
	}
	if try(e, rq("n", Normal)) {
		t.Fatal("both places should count at first")
	}
	old := e.Now
	e.Now = func() time.Time { return old().Add(time.Minute) }
	if !try(e, rq("n", Normal)) {
		t.Fatal("ordinary background work still counts")
	}
	e.Finish("n")
	if try(e, rq("h", Heavy)) {
		t.Fatal("heavy background work must keep its place")
	}
}

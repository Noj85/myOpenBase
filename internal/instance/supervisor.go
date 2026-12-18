package instance

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// Line is one captured process log line.
type Line struct {
	At     time.Time `json:"at"`
	Stream string    `json:"stream"`
	Text   string    `json:"text"`
}

// Info describes a supervised process.
type Info struct {
	Running    bool
	PID        int
	StartedAt  time.Time
	Restarts   int
	Healthy    bool
	LastHealth time.Time
	Problem    bool
}

// Spec is how to launch one PocketBase instance.
type Spec struct {
	Slug        string
	Binary      string
	Port        int
	ProjectDir  string
	HookSecret  string
	Automigrate bool
	AutoRestart bool
	OnGiveUp    func(err error)
}

type ring struct {
	mu    sync.Mutex
	lines []Line
	subs  map[int]chan Line
	next  int
	file  *rotatingLog
}

func newRing() *ring {
	return &ring{subs: map[int]chan Line{}}
}

func (r *ring) add(stream, text string) Line {
	line := Line{At: time.Now().UTC(), Stream: stream, Text: text}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)
	if len(r.lines) > 1000 {
		r.lines = r.lines[len(r.lines)-1000:]
	}
	if r.file != nil {
		r.file.write(line.At.Format(time.RFC3339) + " " + stream + " " + text)
	}
	for _, ch := range r.subs {
		select {
		case ch <- line:
		default:
		}
	}
	return line
}

func (r *ring) snapshot() []Line {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Line, len(r.lines))
	copy(out, r.lines)
	return out
}

func (r *ring) subscribe() (<-chan Line, func()) {
	ch := make(chan Line, 64)
	r.mu.Lock()
	id := r.next
	r.next++
	r.subs[id] = ch
	r.mu.Unlock()
	return ch, func() {
		r.mu.Lock()
		delete(r.subs, id)
		r.mu.Unlock()
	}
}

type proc struct {
	spec       Spec
	cmd        *exec.Cmd
	started    time.Time
	stop       bool
	crashes    int
	logs       *ring
	healthy    bool
	lastHealth time.Time
	unhealthy  time.Time
	mu         sync.Mutex
	done       chan struct{}
}

// Supervisor starts, stops, and restarts PocketBase processes.
type Supervisor struct {
	mu       sync.Mutex
	procs    map[string]*proc
	problems map[string]bool
	exits    map[string][]time.Time
	crashes  map[string]int
	http     *http.Client
}

func NewSupervisor() *Supervisor {
	return &Supervisor{
		procs:    map[string]*proc{},
		problems: map[string]bool{},
		exits:    map[string][]time.Time{},
		crashes:  map[string]int{},
		http:     &http.Client{Timeout: 2 * time.Second},
	}
}

// restartAfter is the pause before another launch. A process that has crashed
// once waits 1s, then 2s, 4s, 8s and 16s. Tests replace it.
var restartAfter = defaultRestartAfter

func defaultRestartAfter(crashes int) time.Duration {
	if crashes < 1 {
		return time.Second
	}
	return time.Duration(1<<min(crashes-1, 4)) * time.Second
}

// stableUptime resets the crash count after a process has stayed up. Tests replace it.
var stableUptime = 30 * time.Second

func (s *Supervisor) Start(spec Spec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.procs[spec.Slug]; ok && existing.alive() {
		return fmt.Errorf("%s is already running", spec.Slug)
	}
	s.crashes[spec.Slug] = 0
	delete(s.problems, spec.Slug)
	return s.startLocked(spec, nil)
}

func (s *Supervisor) startLocked(spec Spec, logs *ring) error {
	if logs == nil {
		logs = newRing()
		path := filepath.Join(spec.ProjectDir, "logs", "pocketbase.log")
		logs.file = newRotatingLog(path)
		for _, line := range ReadTail(path, 1000) {
			logs.lines = append(logs.lines, line)
		}
	}
	cmd, err := command(spec)
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	p := &proc{
		spec:    spec,
		cmd:     cmd,
		started: time.Now(),
		logs:    logs,
		done:    make(chan struct{}),
	}
	s.procs[spec.Slug] = p
	go scan(stdout, "stdout", p.logs)
	go scan(stderr, "stderr", p.logs)
	go s.wait(p)
	go s.health(p)
	return nil
}

func command(spec Spec) (*exec.Cmd, error) {
	args := []string{
		"--dir", spec.ProjectDir + "/pb_data",
		"--hooksDir", spec.ProjectDir + "/pb_hooks",
		"--migrationsDir", spec.ProjectDir + "/pb_migrations",
		"--publicDir", spec.ProjectDir + "/pb_public",
	}
	if spec.Automigrate {
		args = append(args, "--automigrate")
	}
	args = append(args, "serve", "--http", fmt.Sprintf("127.0.0.1:%d", spec.Port))
	binary := spec.Binary
	if abs, err := filepath.Abs(binary); err == nil {
		binary = abs
	}
	cmd := exec.Command(binary, args...)
	cmd.Dir = spec.ProjectDir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"TMPDIR=" + os.TempDir(),
		"MYOPENBASE_HOOK_SECRET=" + spec.HookSecret,
	}
	return cmd, nil
}

func scan(r io.Reader, stream string, logs *ring) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 512*1024)
	for sc.Scan() {
		logs.add(stream, sc.Text())
	}
}

func (s *Supervisor) wait(p *proc) {
	err := p.cmd.Wait()
	p.mu.Lock()
	stop := p.stop
	spec := p.spec
	started := p.started
	p.mu.Unlock()
	close(p.done)
	if !stop {
		s.noteExit(spec.Slug)
	}
	if stop || !spec.AutoRestart {
		return
	}
	// A clean exit is the process stopping, not a crash. Relaunching it would loop.
	if err == nil {
		s.giveUp(spec, fmt.Errorf("process exited"))
		return
	}
	crashes := s.noteCrash(spec.Slug, time.Since(started))
	if crashes > 5 {
		s.giveUp(spec, err)
		return
	}
	time.Sleep(restartAfter(crashes))
	s.mu.Lock()
	current, ok := s.procs[spec.Slug]
	if !ok || current != p {
		s.mu.Unlock()
		return
	}
	p.mu.Lock()
	stopped := p.stop
	p.mu.Unlock()
	if stopped {
		s.mu.Unlock()
		return
	}
	startErr := s.startLocked(spec, p.logs)
	if startErr != nil {
		s.problems[spec.Slug] = true
	}
	s.mu.Unlock()
	if startErr != nil && spec.OnGiveUp != nil {
		spec.OnGiveUp(startErr)
	}
}

func (s *Supervisor) noteCrash(slug string, uptime time.Duration) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if uptime > stableUptime {
		s.crashes[slug] = 1
		return 1
	}
	s.crashes[slug]++
	return s.crashes[slug]
}

func (s *Supervisor) giveUp(spec Spec, err error) {
	s.markProblem(spec.Slug)
	if spec.OnGiveUp != nil {
		if err == nil {
			err = fmt.Errorf("process exited")
		}
		spec.OnGiveUp(err)
	}
}

// DisownRestart tells a running process not to be relaunched if it exits.
func (s *Supervisor) DisownRestart(slug string) {
	s.mu.Lock()
	p := s.procs[slug]
	s.mu.Unlock()
	if p == nil {
		return
	}
	p.mu.Lock()
	p.stop = true
	p.mu.Unlock()
}

func (s *Supervisor) health(p *proc) {
	url := fmt.Sprintf("http://127.0.0.1:%d/api/health", p.spec.Port)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-ticker.C:
			res, err := s.http.Get(url)
			ok := err == nil && res != nil && res.StatusCode < 500
			var proc *os.Process
			p.mu.Lock()
			if ok {
				p.healthy = true
				p.lastHealth = time.Now()
				p.unhealthy = time.Time{}
			} else {
				p.healthy = false
				if p.unhealthy.IsZero() {
					p.unhealthy = time.Now()
				}
				if time.Since(p.unhealthy) >= 60*time.Second && p.cmd != nil && p.cmd.Process != nil && !p.stop {
					p.unhealthy = time.Time{}
					proc = p.cmd.Process
				}
			}
			p.mu.Unlock()
			if ok {
				s.clearProblem(p.spec.Slug)
			}
			if proc != nil {
				_ = proc.Signal(os.Interrupt)
			}
			if res != nil {
				res.Body.Close()
			}
		}
	}
}

func (p *proc) alive() bool {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return p.cmd.ProcessState == nil
	}
}

// Stop signals the process and waits for it to exit.
func (s *Supervisor) Stop(slug string) error {
	s.mu.Lock()
	p := s.procs[slug]
	s.mu.Unlock()
	if p == nil || !p.alive() {
		return nil
	}
	p.mu.Lock()
	p.stop = true
	proc := p.cmd.Process
	done := p.done
	p.mu.Unlock()
	_ = proc.Signal(os.Interrupt)
	select {
	case <-done:
		return nil
	case <-time.After(8 * time.Second):
		_ = proc.Kill()
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
	return nil
}

// StopAll stops every supervised process.
func (s *Supervisor) StopAll() {
	s.mu.Lock()
	slugs := make([]string, 0, len(s.procs))
	for slug := range s.procs {
		slugs = append(slugs, slug)
	}
	s.mu.Unlock()
	for _, slug := range slugs {
		_ = s.Stop(slug)
	}
}

func (s *Supervisor) noteExit(slug string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var kept []time.Time
	for _, at := range s.exits[slug] {
		if now.Sub(at) <= 5*time.Minute {
			kept = append(kept, at)
		}
	}
	kept = append(kept, now)
	s.exits[slug] = kept
	if len(kept) >= 3 {
		s.problems[slug] = true
	}
}

func (s *Supervisor) markProblem(slug string) {
	s.mu.Lock()
	s.problems[slug] = true
	s.mu.Unlock()
}

func (s *Supervisor) clearProblem(slug string) {
	s.mu.Lock()
	delete(s.problems, slug)
	s.mu.Unlock()
}

func (s *Supervisor) Info(slug string) Info {
	s.mu.Lock()
	p := s.procs[slug]
	problem := s.problems[slug]
	restarts := s.crashes[slug]
	s.mu.Unlock()
	if p == nil {
		return Info{Problem: problem, Restarts: restarts}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	info := Info{
		Running:    p.alive(),
		StartedAt:  p.started,
		Restarts:   restarts,
		Healthy:    p.healthy,
		LastHealth: p.lastHealth,
		Problem:    problem,
	}
	if p.cmd != nil && p.cmd.Process != nil {
		info.PID = p.cmd.Process.Pid
	}
	return info
}

func (s *Supervisor) Logs(slug string) []Line {
	s.mu.Lock()
	p := s.procs[slug]
	s.mu.Unlock()
	if p == nil {
		return nil
	}
	return p.logs.snapshot()
}

func (s *Supervisor) Subscribe(slug string) ([]Line, <-chan Line, func(), bool) {
	s.mu.Lock()
	p := s.procs[slug]
	s.mu.Unlock()
	if p == nil {
		return nil, nil, func() {}, false
	}
	ch, cancel := p.logs.subscribe()
	return p.logs.snapshot(), ch, cancel, true
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

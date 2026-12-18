package instance

import (
	"bufio"
	"os"
	"path/filepath"
)

const logBytes = 10 << 20

type rotatingLog struct {
	path string
}

func newRotatingLog(path string) *rotatingLog {
	_ = os.MkdirAll(filepath.Dir(path), 0o750)
	return &rotatingLog{path: path}
}

func (r *rotatingLog) write(text string) {
	if r == nil {
		return
	}
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return
	}
	_, _ = f.WriteString(text + "\n")
	info, _ := f.Stat()
	_ = f.Close()
	if info != nil && info.Size() >= logBytes {
		r.rotate()
	}
}

func (r *rotatingLog) rotate() {
	_ = os.Remove(r.path + ".5")
	for i := 4; i >= 1; i-- {
		_ = os.Rename(numbered(r.path, i), numbered(r.path, i+1))
	}
	_ = os.Rename(r.path, r.path+".1")
}

func numbered(path string, n int) string {
	return path + "." + string(rune('0'+n))
}

// ReadTail returns the last lines of a project log, oldest first.
func ReadTail(path string, limit int) []Line {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 512*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	out := make([]Line, 0, len(lines))
	for _, text := range lines {
		out = append(out, Line{Stream: "file", Text: text})
	}
	return out
}

//go:build unix

package bge

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// cpuSeconds returns the processor time of this process and its peak memory in
// MiB.
func cpuSeconds(b *testing.B) (cpu, peak float64) {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		b.Fatal(err)
	}
	unit := 1024.0 // Linux counts in KiB, and macOS in bytes.
	if runtime.GOOS == "darwin" {
		unit = 1
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano()).Seconds(), float64(u.Maxrss) * unit / (1 << 20)
}

// BenchmarkEmbed measures one embedding. REXXAR_TEST_MODEL names the directory
// of the model, and REXXAR_BENCH_TEXTS a JSON file [{"Text": "..."}] with Job
// texts. Run it with a fixed count, for example -benchtime=24x.
func BenchmarkEmbed(b *testing.B) {
	dir, path := os.Getenv("REXXAR_TEST_MODEL"), os.Getenv("REXXAR_BENCH_TEXTS")
	if dir == "" || path == "" {
		b.Skip("set REXXAR_TEST_MODEL and REXXAR_BENCH_TEXTS")
	}
	content, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		b.Fatal(err)
	}
	var texts []struct{ Text string }
	if err := json.Unmarshal(content, &texts); err != nil || len(texts) == 0 {
		b.Fatalf("%d texts: %v", len(texts), err)
	}
	m, err := open(b.Context(), dir)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = m.Close() }()
	embed := func(i int) {
		// A step through the whole file gives a mix of texts.
		if _, err := m.Embed(b.Context(), texts[i*25%len(texts)].Text); err != nil {
			b.Fatal(err)
		}
	}
	embed(0)

	before, _ := cpuSeconds(b)
	start, n := time.Now(), 0
	for b.Loop() {
		embed(n)
		n++
	}
	wall := time.Since(start).Seconds()
	after, peak := cpuSeconds(b)
	b.ReportMetric((after-before)/float64(n), "cpu-s/job")
	b.ReportMetric((after-before)/wall, "cores")
	b.ReportMetric(wall/float64(n), "wall-s/job")
	b.ReportMetric(peak, "peak-MiB")
}

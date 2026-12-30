package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Measure the durable insert alone. No worker wake, network, catalog or
// acknowledgement is timed. The other writer uses a separate file on the
// same volume, so it can contend for disk service but not for SQLite locks.
func BenchmarkPendingCommit(b *testing.B) {
	for _, load := range []bool{false, true} {
		b.Run(fmt.Sprintf("sync=%t", load), func(b *testing.B) {
			dir := b.TempDir()
			w, err := NewWhatsApp(b.Context(), filepath.Join(dir, "session.db"))
			if err != nil {
				b.Fatal(err)
			}
			defer w.Close()
			q := &w.pending
			var mode int
			if err := q.db.QueryRow("PRAGMA synchronous").Scan(&mode); err != nil || mode != 2 {
				b.Fatalf("expected FULL, got %d (%v)", mode, err)
			}
			const slots = 32
			var chats [slots]string
			for i := range chats {
				chats[i] = fmt.Sprintf("%d@lid", i+1)
				if !q.enqueue("device", chats[i], 0) {
					b.Fatal("warmup failed")
				}
			}
			// Compare with another file on the same volume. Only the writer
			// touches syncs until the done channel establishes completion.
			type interval struct{ start, end time.Time }
			var syncs []interval
			var peak interval
			stop, done := make(chan struct{}), make(chan error, 1)
			if load {
				f, err := os.CreateTemp(dir, "sync")
				if err != nil {
					b.Fatal(err)
				}
				defer f.Close()
				ready := make(chan struct{})
				go func() {
					block := make([]byte, 64<<10)
					for i := 0; ; i++ {
						block[0] = byte(i)
						_, err := f.WriteAt(block, int64(i%16*len(block)))
						if err == nil {
							start := time.Now()
							err = f.Sync()
							syncs = append(syncs, interval{start, time.Now()})
						}
						if i == 0 {
							close(ready)
						}
						if err != nil {
							done <- err
							return
						}
						select {
						case <-stop:
							done <- nil
							return
						default:
						}
					}
				}()
				<-ready
				defer func() {
					close(stop)
					if err := <-done; err != nil {
						b.Error(err)
					}
					var overlap time.Duration
					for _, s := range syncs {
						if s.end.After(peak.start) && s.start.Before(peak.end) {
							overlap = max(overlap, s.end.Sub(s.start))
						}
					}
					b.ReportMetric(float64(overlap)/1e6, "sync-at-peak-ms")
				}()
			}
			var versions [slots]int
			var d []time.Duration
			wait := q.db.Stats().WaitDuration
			for b.Loop() {
				i := len(d)
				start := time.Now()
				ok := q.enqueue("device", chats[i%slots], int64(i+1))
				end := time.Now()
				d = append(d, end.Sub(start))
				if end.Sub(start) > peak.end.Sub(peak.start) {
					peak = interval{start, end}
				}
				versions[i%slots] = i + 1
				if !ok {
					b.Fatal("write failed")
				}
			}
			b.ReportMetric(float64(q.db.Stats().WaitDuration-wait)/1e6, "pool-total-ms")
			for i, chat := range chats {
				var saved int
				if err := q.db.QueryRow("SELECT at_ms FROM pending WHERE chat=?", chat).Scan(&saved); err != nil ||
					saved != versions[i] {
					b.Fatalf("wrong durable version for slot %d (%v)", i, err)
				}
			}
			slices.Sort(d)
			for _, p := range []int{50, 95, 99, 100} {
				b.ReportMetric(float64(d[(len(d)*p-1)/100])/1e6, fmt.Sprintf("p%d-ms", p))
			}
			n, _ := slices.BinarySearch(d, 100*time.Millisecond+1)
			b.ReportMetric(float64(len(d)-n), "over100ms")
		})
	}
}

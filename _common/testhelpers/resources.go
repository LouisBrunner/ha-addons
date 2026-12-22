package testhelpers

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"github.com/testcontainers/testcontainers-go"
)

// CPU limits are cores in use, 1 being one full core.
const (
	idleMemoryLimitMiB   = 32
	activeMemoryLimitMiB = 128
	idleCPULimit         = 0.05
	activeCPULimit       = 0.25

	idleSettle      = 2 * time.Second
	idleWindow      = 6 * time.Second
	activeWindowMin = 5 * time.Second
	sampleEvery     = time.Second
	statsTimeout    = 10 * time.Second
	bytesPerMiB     = 1 << 20
)

type sample struct {
	at     time.Time
	cpuNS  uint64
	memMiB float64
}

type usage struct {
	memMiB float64
	cpu    float64
}

type peak struct {
	memMiB float64
	err    error
}

type monitor struct {
	cli *testcontainers.DockerClient
	id  string
}

func (me *monitor) snapshot(ctx context.Context) (sample, error) {
	res, err := me.cli.ContainerStats(ctx, me.id, client.ContainerStatsOptions{})
	if err != nil {
		return sample{}, fmt.Errorf("reading container stats: %w", err)
	}
	defer res.Body.Close()
	var stats container.StatsResponse
	err = json.NewDecoder(res.Body).Decode(&stats)
	if err != nil {
		return sample{}, fmt.Errorf("decoding container stats: %w", err)
	}
	// Same working set as `docker stats`: page cache that can be dropped doesn't count.
	working := stats.MemoryStats.Usage - stats.MemoryStats.Stats["inactive_file"]
	return sample{at: stats.Read, cpuNS: stats.CPUStats.CPUUsage.TotalUsage, memMiB: float64(working) / bytesPerMiB}, nil
}

func (me *monitor) mustSnapshot(t *testing.T) sample {
	t.Helper()
	s, err := me.snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A floor on the window keeps a test that ends right after a burst of work from reading as a full core.
func cpuLoad(from, to sample, floor time.Duration) float64 {
	return float64(to.cpuNS-from.cpuNS) / float64(max(to.at.Sub(from.at), floor))
}

func (me *monitor) trackPeak(ctx context.Context, from float64) peak {
	res := peak{memMiB: from}
	ticker := time.NewTicker(sampleEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return res
		case <-ticker.C:
			s, err := me.snapshot(ctx)
			if ctx.Err() != nil {
				return res
			}
			if err != nil {
				res.err = err
				return res
			}
			res.memMiB = max(res.memMiB, s.memMiB)
		}
	}
}

func exceeds(t *testing.T, what string, got, limit float64, unit string) {
	t.Helper()
	if got > limit {
		t.Errorf("%s is %.3f %s, over the %.3f %s limit", what, got, unit, limit, unit)
	}
}

func (me *monitor) report(t *testing.T, idle usage, idleEnd sample, p peak) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), statsTimeout)
	defer cancel()
	end, err := me.snapshot(ctx)
	if err != nil {
		t.Errorf("sampling active resources: %v", err)
		return
	}
	if p.err != nil {
		t.Errorf("tracking peak memory: %v", p.err)
	}
	active := usage{memMiB: max(p.memMiB, end.memMiB), cpu: cpuLoad(idleEnd, end, activeWindowMin)}
	t.Logf("resources: idle %.1f MiB %.3f cores, active %.1f MiB %.3f cores", idle.memMiB, idle.cpu, active.memMiB, active.cpu)
	exceeds(t, "idle memory", idle.memMiB, idleMemoryLimitMiB, "MiB")
	exceeds(t, "active memory", active.memMiB, activeMemoryLimitMiB, "MiB")
	exceeds(t, "idle CPU", idle.cpu, idleCPULimit, "cores")
	exceeds(t, "active CPU", active.cpu, activeCPULimit, "cores")
}

// watchResources measures the idle usage now, then tracks the active usage until the test ends and checks both against the limits.
func (me *Instance) watchResources() {
	t := me.t
	cli, err := testcontainers.NewDockerClientWithOpts(t.Context())
	if err != nil {
		t.Fatalf("connecting to docker for stats: %v", err)
	}
	t.Cleanup(func() {
		cerr := cli.Close()
		if cerr != nil {
			t.Errorf("closing docker client: %v", cerr)
		}
	})
	mon := &monitor{cli: cli, id: me.container.GetContainerID()}
	time.Sleep(idleSettle)
	from := mon.mustSnapshot(t)
	time.Sleep(idleWindow)
	to := mon.mustSnapshot(t)
	idle := usage{memMiB: max(from.memMiB, to.memMiB), cpu: cpuLoad(from, to, 0)}
	peaks := make(chan peak, 1)
	go func() { peaks <- mon.trackPeak(t.Context(), to.memMiB) }()
	t.Cleanup(func() { mon.report(t, idle, to, <-peaks) })
}

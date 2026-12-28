package domain_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"qits.wohlben.eu/qits-network-access-goservice/internal/domain"
	"qits.wohlben.eu/qits-network-access-goservice/internal/store"
	"qits.wohlben.eu/qits-network-access-goservice/internal/testkit"
)

// qits-5756: concurrent tunnel address allocations serialize on LockTunnelIPPool.

func TestParallelEnrollDeviceDistinctAddresses(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	ctx := context.Background()

	const n = 16
	start := make(chan struct{})
	peers := make([]domain.Peer, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			peers[i], errs[i] = env.Registry.EnrollDevice(
				ctx,
				fmt.Sprintf("enroll-dev-%02d", i),
				testkit.Key(100+i),
				domain.ManagementClient,
				person,
				idpCaller,
			)
		})
	}
	close(start)
	wg.Wait()

	seen := make(map[string]int, n)
	for i := range n {
		if errs[i] != nil {
			t.Errorf("device %d failed: %v", i, errs[i])
			continue
		}
		if peers[i].TunnelIP == "" {
			t.Errorf("device %d got empty tunnel IP", i)
			continue
		}
		if prev, dup := seen[peers[i].TunnelIP]; dup {
			t.Errorf("device %d and %d share tunnel IP %s", prev, i, peers[i].TunnelIP)
		}
		seen[peers[i].TunnelIP] = i
	}
	if len(seen) != n {
		t.Fatalf("got %d distinct tunnel IPs, want %d", len(seen), n)
	}
}

func TestParallelRegisterDeviceDistinctAddresses(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	ctx := context.Background()

	const n = 16
	start := make(chan struct{})
	peers := make([]domain.Peer, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			peers[i], errs[i] = env.Registry.RegisterDevice(
				ctx,
				fmt.Sprintf("register-dev-%02d", i),
				testkit.Key(200+i),
				domain.ManagementManual,
				person,
				person,
			)
		})
	}
	close(start)
	wg.Wait()

	seen := make(map[string]int, n)
	for i := range n {
		if errs[i] != nil {
			t.Errorf("device %d failed: %v", i, errs[i])
			continue
		}
		if peers[i].TunnelIP == "" {
			t.Errorf("device %d got empty tunnel IP", i)
			continue
		}
		if prev, dup := seen[peers[i].TunnelIP]; dup {
			t.Errorf("device %d and %d share tunnel IP %s", prev, i, peers[i].TunnelIP)
		}
		seen[peers[i].TunnelIP] = i
	}
	if len(seen) != n {
		t.Fatalf("got %d distinct tunnel IPs, want %d", len(seen), n)
	}
}

func TestParallelJoinNodeDistinctAddresses(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	ctx := context.Background()

	const n = 16
	targets := make([]string, n)
	for i := range n {
		targets[i] = uuid.NewString()
	}

	start := make(chan struct{})
	peers := make([]domain.Peer, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			peers[i], errs[i] = env.Registry.JoinNode(
				ctx,
				targets[i],
				fmt.Sprintf("node-%02d", i),
				testkit.Key(300+i),
				"dev-qits-system",
			)
		})
	}
	close(start)
	wg.Wait()

	seen := make(map[string]int, n)
	for i := range n {
		if errs[i] != nil {
			t.Errorf("node %d failed: %v", i, errs[i])
			continue
		}
		if peers[i].TunnelIP == "" {
			t.Errorf("node %d got empty tunnel IP", i)
			continue
		}
		if prev, dup := seen[peers[i].TunnelIP]; dup {
			t.Errorf("node %d and %d share tunnel IP %s", prev, i, peers[i].TunnelIP)
		}
		seen[peers[i].TunnelIP] = i
	}
	if len(seen) != n {
		t.Fatalf("got %d distinct tunnel IPs, want %d", len(seen), n)
	}
}

func TestMixedParallelAllocationsAndRevokes(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	ctx := context.Background()

	const (
		enrollCount   = 6
		registerCount = 6
		newNodeCount  = 6
		rotateCount   = 2
		revokeCount   = 4
	)

	// Seed peers to revoke and nodes to rotate concurrently with new allocations.
	revokeIDs := make([]string, revokeCount)
	for i := range revokeCount {
		p, err := env.Registry.RegisterDevice(
			ctx,
			fmt.Sprintf("seed-dev-%02d", i),
			testkit.Key(400+i),
			domain.ManagementManual,
			other,
			other,
		)
		if err != nil {
			t.Fatalf("seed device %d: %v", i, err)
		}
		revokeIDs[i] = p.ID
	}

	rotateTargets := make([]string, rotateCount)
	for i := range rotateCount {
		rotateTargets[i] = uuid.NewString()
		if _, err := env.Registry.JoinNode(
			ctx,
			rotateTargets[i],
			fmt.Sprintf("rot-node-%02d", i),
			testkit.Key(420+i),
			"dev-qits-system",
		); err != nil {
			t.Fatalf("seed node %d: %v", i, err)
		}
	}

	newNodeTargets := make([]string, newNodeCount)
	for i := range newNodeCount {
		newNodeTargets[i] = uuid.NewString()
	}

	type result struct {
		label string
		peer  domain.Peer
		err   error
	}
	totalAlloc := enrollCount + registerCount + newNodeCount + rotateCount
	results := make(chan result, totalAlloc+revokeCount)
	start := make(chan struct{})
	var wg sync.WaitGroup

	for i := range enrollCount {
		wg.Go(func() {
			<-start
			p, err := env.Registry.EnrollDevice(
				ctx,
				fmt.Sprintf("mix-enroll-%02d", i),
				testkit.Key(500+i),
				domain.ManagementClient,
				person,
				idpCaller,
			)
			results <- result{label: fmt.Sprintf("enroll-%d", i), peer: p, err: err}
		})
	}
	for i := range registerCount {
		wg.Go(func() {
			<-start
			p, err := env.Registry.RegisterDevice(
				ctx,
				fmt.Sprintf("mix-register-%02d", i),
				testkit.Key(520+i),
				domain.ManagementManual,
				person,
				person,
			)
			results <- result{label: fmt.Sprintf("register-%d", i), peer: p, err: err}
		})
	}
	for i := range newNodeCount {
		wg.Go(func() {
			<-start
			p, err := env.Registry.JoinNode(
				ctx,
				newNodeTargets[i],
				fmt.Sprintf("mix-node-%02d", i),
				testkit.Key(540+i),
				"dev-qits-system",
			)
			results <- result{label: fmt.Sprintf("join-%d", i), peer: p, err: err}
		})
	}
	for i := range rotateCount {
		wg.Go(func() {
			<-start
			p, err := env.Registry.JoinNode(
				ctx,
				rotateTargets[i],
				fmt.Sprintf("rot-node-%02d", i),
				testkit.Key(560+i),
				"dev-qits-system",
			)
			results <- result{label: fmt.Sprintf("rotate-%d", i), peer: p, err: err}
		})
	}
	for i := range revokeCount {
		wg.Go(func() {
			<-start
			p, err := env.Registry.Revoke(ctx, revokeIDs[i], "admin", domain.ReasonRevoked)
			results <- result{label: fmt.Sprintf("revoke-%d", i), peer: p, err: err}
		})
	}

	close(start)
	wg.Wait()
	close(results)

	for r := range results {
		if r.err != nil {
			t.Errorf("%s failed: %v", r.label, r.err)
		}
	}

	active, err := env.Registry.ActiveSet(ctx)
	if err != nil {
		t.Fatalf("ActiveSet: %v", err)
	}
	if len(active.Peers) != totalAlloc {
		t.Fatalf("got %d active peers, want %d", len(active.Peers), totalAlloc)
	}
	seen := make(map[string]string, len(active.Peers))
	for _, p := range active.Peers {
		if prev, dup := seen[p.TunnelIP]; dup {
			t.Errorf("active peers %s and %s share tunnel IP %s", prev, p.ID, p.TunnelIP)
		}
		seen[p.TunnelIP] = p.ID
	}
}

func TestTunnelIPPoolLockBlocksAllocatorsNotRepeats(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	ctx := context.Background()

	// Seed an enrolled device and a joined node for the non-blocking repeat checks.
	existingDevice, err := env.Registry.EnrollDevice(ctx, "existing-dev", testkit.Key(600), domain.ManagementClient, person, idpCaller)
	if err != nil {
		t.Fatalf("seed EnrollDevice: %v", err)
	}
	existingNodeTarget := uuid.NewString()
	existingNode, err := env.Registry.JoinNode(ctx, existingNodeTarget, "existing-node", testkit.Key(601), "dev-qits-system")
	if err != nil {
		t.Fatalf("seed JoinNode: %v", err)
	}

	t.Run("repeats do not wait on LockTunnelIPPool", func(t *testing.T) {
		holder, err := env.Pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin holder tx: %v", err)
		}
		defer holder.Rollback(ctx)
		if err := store.New(holder).LockTunnelIPPool(ctx); err != nil {
			t.Fatalf("LockTunnelIPPool: %v", err)
		}

		fastCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()

		againDevice, err := env.Registry.EnrollDevice(fastCtx, "renamed-dev", testkit.Key(600), domain.ManagementClient, person, idpCaller)
		if err != nil {
			t.Fatalf("repeat EnrollDevice failed while pool lock held: %v", err)
		}
		if againDevice.ID != existingDevice.ID || againDevice.TunnelIP != existingDevice.TunnelIP {
			t.Fatalf("repeat EnrollDevice = %+v, want ID=%s TunnelIP=%s", againDevice, existingDevice.ID, existingDevice.TunnelIP)
		}

		againNode, err := env.Registry.JoinNode(fastCtx, existingNodeTarget, "existing-node", testkit.Key(601), "dev-qits-system")
		if err != nil {
			t.Fatalf("same-key JoinNode failed while pool lock held: %v", err)
		}
		if againNode.ID != existingNode.ID || againNode.TunnelIP != existingNode.TunnelIP {
			t.Fatalf("same-key JoinNode = %+v, want ID=%s TunnelIP=%s", againNode, existingNode.ID, existingNode.TunnelIP)
		}
	})

	cases := []struct {
		name string
		call func(ctx context.Context) (domain.Peer, error)
	}{
		{
			name: "EnrollDevice waits on LockTunnelIPPool",
			call: func(ctx context.Context) (domain.Peer, error) {
				return env.Registry.EnrollDevice(ctx, "blocked-enroll", testkit.Key(610), domain.ManagementClient, person, idpCaller)
			},
		},
		{
			name: "RegisterDevice waits on LockTunnelIPPool",
			call: func(ctx context.Context) (domain.Peer, error) {
				return env.Registry.RegisterDevice(ctx, "blocked-register", testkit.Key(611), domain.ManagementManual, person, person)
			},
		},
		{
			name: "JoinNode waits on LockTunnelIPPool",
			call: func(ctx context.Context) (domain.Peer, error) {
				return env.Registry.JoinNode(ctx, uuid.NewString(), "blocked-node", testkit.Key(612), "dev-qits-system")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			holder, err := env.Pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin holder tx: %v", err)
			}
			defer holder.Rollback(ctx)

			var holderPID int32
			if err := holder.QueryRow(ctx, "select pg_backend_pid()").Scan(&holderPID); err != nil {
				t.Fatalf("pg_backend_pid: %v", err)
			}
			if err := store.New(holder).LockTunnelIPPool(ctx); err != nil {
				t.Fatalf("LockTunnelIPPool: %v", err)
			}

			type outcome struct {
				peer domain.Peer
				err  error
			}
			done := make(chan outcome, 1)
			go func() {
				p, err := tc.call(ctx)
				done <- outcome{peer: p, err: err}
			}()

			deadline := time.Now().Add(5 * time.Second)
			for {
				select {
				case out := <-done:
					t.Fatalf("allocator did not wait for LockTunnelIPPool: peer=%+v err=%v", out.peer, out.err)
				default:
				}
				var waits int
				err := env.Pool.QueryRow(
					ctx,
					`select count(*)
					 from pg_locks
					 where locktype = 'advisory'
					   and not granted
					   and $1 = any(pg_blocking_pids(pid))`,
					holderPID,
				).Scan(&waits)
				if err != nil {
					t.Fatalf("query pg_locks: %v", err)
				}
				if waits > 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("timed out waiting for advisory lock wait blocked by pid %d", holderPID)
				}
				time.Sleep(5 * time.Millisecond)
			}

			if err := holder.Commit(ctx); err != nil {
				t.Fatalf("commit holder tx: %v", err)
			}

			select {
			case out := <-done:
				if out.err != nil {
					t.Fatalf("allocator failed after lock release: %v", out.err)
				}
				if out.peer.TunnelIP == "" {
					t.Fatalf("allocator returned empty tunnel IP: %+v", out.peer)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for allocator to finish after lock release")
			}
		})
	}
}

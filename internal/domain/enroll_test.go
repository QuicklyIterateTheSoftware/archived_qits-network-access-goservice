package domain_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"qits.wohlben.eu/qits-network-access-goservice/internal/domain"
	"qits.wohlben.eu/qits-network-access-goservice/internal/store"
	"qits.wohlben.eu/qits-network-access-goservice/internal/testkit"
)

// qits-5479: qits-idp repeats a join whose answer was lost.

const (
	idpCaller = "dev-qits-idp-goservice"
	person    = "7c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f"
	other     = "8d2e3f4a-5b6c-4d7e-9f80-a1b2c3d4e5f6"

	seededPeer = "0b7e2a54-1c3d-4e5f-8a6b-7c8d9e0f1a2b"
)

func reasonOf(err error) string {
	if e, ok := domain.AsError(err); ok && e.Kind == domain.KindConflict {
		return e.Reason
	}
	return ""
}

func TestADeviceIsEnrolledOnceHoweverOftenItAsks(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	ctx := context.Background()
	enroll := func(name string, key int, owner string) (domain.Peer, error) {
		return env.Registry.EnrollDevice(ctx, name, testkit.Key(key), domain.ManagementClient, owner, idpCaller)
	}
	first, err := enroll("phone", 1, person)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"phone", "another-name"} {
		again, err := enroll(name, 1, person)
		if err != nil || again.ID != first.ID || again.Name != "phone" || again.TunnelIP != first.TunnelIP {
			t.Fatalf("%s: %+v, %v", name, again, err)
		}
	}
	if got, err := env.Registry.List(ctx, nil, nil, nil, nil); err != nil || len(got) != 1 {
		t.Fatalf("one device has one entry: %+v, %v", got, err)
	}

	if _, err := enroll("phone", 2, person); reasonOf(err) != domain.CodeNameTaken {
		t.Errorf("another device of that name: %v", err)
	}
	if _, err := enroll("phone", 1, other); reasonOf(err) != domain.CodeKeyTaken {
		t.Errorf("the key of another owner: %v", err)
	}

	// Taken away, it does not come back by itself, under no name.
	if _, err := env.Registry.Revoke(ctx, first.ID, "admin", domain.ReasonRevoked); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"phone", "another-name"} {
		if _, err := enroll(name, 1, person); reasonOf(err) != domain.CodeRevoked {
			t.Errorf("a revoked device: %v", err)
		}
	}
	// Its owner may still add it by hand, which is another door, and then it is there.
	back, err := env.Registry.RegisterDevice(ctx, "phone", testkit.Key(1), domain.ManagementManual, person, person)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := enroll("phone", 1, person); err != nil || again.ID != back.ID {
		t.Errorf("the active one counts, not the revoked one: %+v, %v", again, err)
	}
}

func TestTheSameDeviceAsksInParallel(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	var wg sync.WaitGroup
	peers, errs := make([]domain.Peer, 12), make([]error, 12)
	for i := range peers {
		wg.Go(func() {
			// A third come through the door of the owner's own page.
			if i%3 == 0 {
				_, _ = env.Registry.RegisterDevice(context.Background(), "phone", testkit.Key(1), domain.ManagementManual, person, person)
			}
			peers[i], errs[i] = env.Registry.EnrollDevice(context.Background(), "phone", testkit.Key(1), domain.ManagementClient, person, idpCaller)
		})
	}
	wg.Wait()
	for i := range peers {
		if errs[i] != nil || peers[i].ID != peers[0].ID {
			t.Errorf("%d: %+v, %v", i, peers[i], errs[i])
		}
	}
	if got, err := env.Registry.List(context.Background(), nil, nil, nil, nil); err != nil || len(got) != 1 {
		t.Errorf("one device has one entry: %+v, %v", got, err)
	}
}

func TestAFullPoolIsNoTakenName(t *testing.T) {
	env := testkit.Start(t, testkit.Options{TunnelCIDR: "100.96.0.0/29", FirstHost: 6})
	enroll := func(name string, key int) error {
		_, err := env.Registry.EnrollDevice(context.Background(), name, testkit.Key(key), domain.ManagementClient, person, idpCaller)
		return err
	}
	if err := enroll("one", 1); err != nil {
		t.Fatal(err)
	}
	if err := enroll("two", 2); reasonOf(err) != domain.CodeFull {
		t.Errorf("%v", err)
	}
	if err := enroll("one", 1); err != nil {
		t.Errorf("a repeat needs no address: %v", err)
	}
}

// holdKey takes the lock on a public key in a transaction of its own. release ends that transaction.
// waits returns once another transaction waits for it, and fails the test if the request answers instead.
func holdKey(t *testing.T, env *testkit.Env, key string) (waits func(answer <-chan error), release func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := env.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if err := store.New(tx).LockPublicKey(ctx, key); err != nil {
		t.Fatal(err)
	}
	holder := tx.Conn().PgConn().PID()
	waits = func(answer <-chan error) {
		t.Helper()
		for n := 0; n == 0; time.Sleep(5 * time.Millisecond) {
			select {
			case err := <-answer:
				t.Fatalf("it did not wait: %v", err)
			default:
			}
			if err := env.Pool.QueryRow(ctx, "select count(*) from pg_locks where locktype = 'advisory' and not granted and $1::int = any(pg_blocking_pids(pid))", holder).Scan(&n); err != nil {
				t.Fatal(err)
			}
		}
	}
	return waits, func() {
		t.Helper()
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// A request that waited behind another one of the same device sees what became of it meanwhile.
func TestADeviceRemovedDuringARepeatStaysRemoved(t *testing.T) {
	env := testkit.Start(t, testkit.Options{})
	ctx := context.Background()
	waits, release := holdKey(t, env, testkit.Key(1))
	answer := make(chan error, 1)
	go func() {
		_, err := env.Registry.EnrollDevice(ctx, "phone", testkit.Key(1), domain.ManagementClient, person, idpCaller)
		answer <- err
	}()
	waits(answer)
	// Seeded, because RegisterDevice would wait too.
	env.SeedDevice(t, seededPeer, "phone", testkit.Key(1), "100.96.0.10", person)
	if _, err := env.Registry.Revoke(ctx, seededPeer, "admin", domain.ReasonRevoked); err != nil {
		t.Fatal(err)
	}
	release()
	if err := <-answer; reasonOf(err) != domain.CodeRevoked {
		t.Fatalf("%v", err)
	}
}

// The door of the owner's own page waits for an enrollment of the same key, and then judges what is there.
func TestRegisterDeviceWaitsForTheSameKey(t *testing.T) {
	for name, c := range map[string]struct {
		meanwhile func(t *testing.T, env *testkit.Env)
		reason    string
	}{
		"nothing happened": {func(*testing.T, *testkit.Env) {}, ""},
		"the key was taken": {func(t *testing.T, env *testkit.Env) {
			env.SeedDevice(t, seededPeer, "tablet", testkit.Key(1), "100.96.0.10", other)
		}, domain.CodeKeyTaken},
		"the name was taken": {func(t *testing.T, env *testkit.Env) {
			env.SeedDevice(t, seededPeer, "phone", testkit.Key(2), "100.96.0.10", person)
		}, domain.CodeNameTaken},
	} {
		t.Run(name, func(t *testing.T) {
			env := testkit.Start(t, testkit.Options{})
			waits, release := holdKey(t, env, testkit.Key(1))
			answer := make(chan error, 1)
			go func() {
				_, err := env.Registry.RegisterDevice(context.Background(), "phone", testkit.Key(1), domain.ManagementManual, person, person)
				answer <- err
			}()
			waits(answer)
			c.meanwhile(t, env)
			release()
			if err := <-answer; reasonOf(err) != c.reason || (c.reason == "" && err != nil) {
				t.Fatalf("%v", err)
			}
		})
	}
}

package privatefilestests

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

func TestMain(m *testing.M) {
	path := os.Getenv("JOBRANGER_TEST_LOCK")
	if path == "" {
		os.Exit(m.Run())
	}
	var lock *privatefiles.Lock
	if os.Getenv("JOBRANGER_TEST_INHERITED") != "1" {
		var err error
		lock, err = privatefiles.TryLock(path, nil)
		if err != nil {
			panic(err)
		}
	}
	if _, err := os.Stdout.WriteString("ready\n"); err != nil {
		panic(err)
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		panic(err)
	}
	runtime.KeepAlive(lock)
}

func startChild(t *testing.T, path string, inherited *os.File) func() {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	child := exec.CommandContext(ctx, os.Args[0])
	child.Env = []string{"HOME=" + t.TempDir(), "GOCOVERDIR=" + t.TempDir(), "JOBRANGER_TEST_LOCK=" + path}
	child.Stderr = os.Stderr
	if inherited != nil {
		child.ExtraFiles = []*os.File{inherited}
		child.Env = append(child.Env, "JOBRANGER_TEST_INHERITED=1")
	}
	input, err := child.StdinPipe()
	checkFile(t, err)
	output, err := child.StdoutPipe()
	checkFile(t, err)
	err = child.Start()
	if inherited != nil {
		if closeErr := inherited.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}
	checkFile(t, err)
	stop := sync.OnceFunc(func() {
		defer cancel()
		if err := errors.Join(input.Close(), child.Wait(), ctx.Err()); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("lock child readiness = %q, %v", line, err)
	}
	return stop
}

func duplicateLock(t *testing.T, path string) *os.File {
	t.Helper()
	var target syscall.Stat_t
	checkFile(t, syscall.Stat(path, &target))
	var matches []int
	for descriptor := 3; descriptor <= 255; descriptor++ {
		var current syscall.Stat_t
		err := syscall.Fstat(descriptor, &current)
		if errors.Is(err, syscall.EBADF) {
			continue
		}
		checkFile(t, err)
		if current.Dev == target.Dev && current.Ino == target.Ino {
			matches = append(matches, descriptor)
		}
	}
	if len(matches) != 1 {
		t.Fatalf("descriptors for %s = %v, want one", path, matches)
	}
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	duplicate, err := syscall.Dup(matches[0])
	checkFile(t, err)
	syscall.CloseOnExec(duplicate)
	return os.NewFile(uintptr(duplicate), path)
}

func releaseLock(t *testing.T, lock *privatefiles.Lock) {
	t.Helper()
	if err := lock.Release(); err != nil {
		t.Error(err)
	}
}

func holdLock(t *testing.T, path string) *privatefiles.Lock {
	t.Helper()
	lock, err := privatefiles.TryLock(path, nil)
	if err != nil || lock == nil {
		t.Fatalf("TryLock(%q) = %v, %v", path, lock, err)
	}
	t.Cleanup(func() { releaseLock(t, lock) })
	return lock
}

func checkBusyLock(t *testing.T, path string) {
	t.Helper()
	if lock, err := privatefiles.TryLock(path, nil); lock != nil || !errors.Is(err, privatefiles.ErrLocked) {
		t.Fatalf("TryLock(%q) = %v, %v, want nil, ErrLocked", path, lock, err)
	}
}

func lockInfo(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	checkFile(t, err)
	return info
}

func TestShouldCreatePrivateLock(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "state")
	path := filepath.Join(dir, "run.lock")

	lock, err := privatefiles.TryLock(path, nil)

	checkFile(t, err)
	if lock == nil {
		t.Fatalf("TryLock(%q) returned no lock", path)
	}
	t.Cleanup(func() { releaseLock(t, lock) })
	if mode := lockInfo(t, dir).Mode(); mode != os.ModeDir|0o700 {
		t.Errorf("state mode = %v, want directory 0700", mode)
	}
	if info := lockInfo(t, path); info.Mode() != 0o600 || info.Size() != 0 {
		t.Errorf("lock = %v, want empty regular file 0600", info)
	}
}

func checkLockContents(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	wantContents(t, path, "abc")
	if actual := lockInfo(t, path).Mode(); actual != mode {
		t.Errorf("mode of %s = %v, want %v", path, actual, mode)
	}
}

func TestShouldTightenBusyLock(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "run.lock")
	checkFile(t, os.WriteFile(path, []byte("abc"), 0o600))
	holdLock(t, path)
	checkFile(t, os.Chmod(path, 0o644))
	var reports changes

	lock, err := privatefiles.TryLock(path, reports.record)

	if lock != nil || !errors.Is(err, privatefiles.ErrLocked) {
		t.Fatalf("busy lock = %v, %v", lock, err)
	}
	checkLockContents(t, path, 0o600)
	reports.want(t, privatefiles.Tightened{Name: "run.lock"})
}

func TestShouldRefuseUnsafeLock(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, reason string
		create       func(string, string) error
	}{
		{"should refuse symbolic link", "symbolic link", os.Symlink},
		{"should refuse named pipe", "not a regular file", func(_, path string) error { return syscall.Mkfifo(path, 0o600) }},
		{"should refuse folder", "not a regular file", func(_, path string) error { return os.Mkdir(path, 0o700) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path, target := filepath.Join(dir, "run.lock"), filepath.Join(dir, "target")
			seedFile(t, target, "abc", 0o644)
			checkFile(t, test.create(target, path))
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				lock, err := privatefiles.WaitForLock(t.Context(), path, 10*time.Second, nil)

				failure, ok := errors.AsType[*privatefiles.FileError](err)
				if lock != nil || !ok || failure.Path != path || failure.Reason != test.reason || time.Since(start) != 0 {
					t.Errorf("WaitForLock = %v, %v after %v, want immediate %s at %s", lock, err, time.Since(start), test.reason, path)
				}
			})
			checkLockContents(t, target, 0o644)
		})
	}
}

func TestShouldReportBlockedParent(t *testing.T) {
	t.Parallel()
	parent := filepath.Join(t.TempDir(), "state")
	checkFile(t, os.WriteFile(parent, []byte("abc"), 0o600))

	lock, err := privatefiles.TryLock(filepath.Join(parent, "run.lock"), nil)

	failure, ok := errors.AsType[*privatefiles.FolderError](err)
	if lock != nil || !ok || failure.Path != parent || failure.IsFile || !errors.Is(failure.Err, syscall.ENOTDIR) {
		t.Errorf("TryLock = %v, %#v, want FolderError at %s with ENOTDIR", lock, err, parent)
	}
}

func TestShouldKeepLockAfterSecondRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.lock")
	first := holdLock(t, path)
	original := lockInfo(t, path)
	releaseLock(t, first)
	second := holdLock(t, path)

	releaseLock(t, first)

	if !os.SameFile(original, lockInfo(t, path)) {
		t.Error("release replaced lock file")
	}
	checkBusyLock(t, path)
	releaseLock(t, second)
	holdLock(t, path)
}

func TestShouldRefuseLockHeldByChild(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "run.lock")
	stop := startChild(t, path, nil)
	original := lockInfo(t, path)

	checkBusyLock(t, path)
	stop()

	holdLock(t, path)
	if !os.SameFile(original, lockInfo(t, path)) {
		t.Error("child lock file replaced")
	}
}

func TestShouldKeepInheritedLockUntilChildExits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.lock")
	lock := holdLock(t, path)
	stop := startChild(t, path, duplicateLock(t, path))

	releaseLock(t, lock)

	checkBusyLock(t, path)
	stop()
	holdLock(t, path)
}

func TestShouldTakeFreeLockAfterCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.lock")
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		lock, err := privatefiles.WaitForLock(ctx, path, 0, nil)

		if err != nil || lock == nil {
			t.Fatalf("cancelled free lock = %v, %v", lock, err)
		}
		checkBusyLock(t, path)
		releaseLock(t, lock)
	})
}

func heldLockPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "run.lock")
	holdLock(t, path)
	return path
}

func TestShouldStopWaitingOnCancellation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		path := heldLockPath(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		time.AfterFunc(17*time.Millisecond, cancel)

		lock, err := privatefiles.WaitForLock(ctx, path, 10*time.Second, nil)

		if lock != nil || !errors.Is(err, context.Canceled) || time.Since(start) != 17*time.Millisecond {
			t.Errorf("wait = %v, %v after %v, want cancellation at 17ms", lock, err, time.Since(start))
		}
	})
}

func TestShouldTakeLockOnNextRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.lock")
	synctest.Test(t, func(t *testing.T) {
		first := holdLock(t, path)
		released := make(chan error, 1)
		start := time.Now()
		time.AfterFunc(51*time.Millisecond, func() { released <- first.Release() })

		lock, err := privatefiles.WaitForLock(t.Context(), path, 10*time.Second, nil)
		elapsed := time.Since(start)

		if releaseErr := <-released; releaseErr != nil {
			t.Fatal(releaseErr)
		}
		if err != nil || lock == nil {
			t.Fatalf("retry = %v, %v", lock, err)
		}
		if elapsed != 100*time.Millisecond {
			t.Errorf("retry at %v, want 100ms", elapsed)
		}
		checkBusyLock(t, path)
		releaseLock(t, lock)
	})
}

func TestShouldCountFirstAttemptTowardTimeout(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "run.lock")
	synctest.Test(t, func(t *testing.T) {
		holdLock(t, path)
		checkFile(t, os.Chmod(path, 0o644))
		reports := 0
		report := func(privatefiles.Tightened) {
			reports++
			<-time.After(23 * time.Millisecond)
		}
		start := time.Now()

		lock, err := privatefiles.WaitForLock(t.Context(), path, 90*time.Second, report)

		if lock != nil || !errors.Is(err, privatefiles.ErrLockTimeout) || err.Error() != "lock still held after 90s file=run.lock" {
			t.Errorf("timeout = %v, %v, want 90s timeout naming run.lock", lock, err)
		}
		if elapsed := time.Since(start); elapsed != 90*time.Second || reports != 1 {
			t.Errorf("wait = %v with %d reports, want 90s with one", elapsed, reports)
		}
	})
}

func TestShouldTimeOutBeforeCheckingCancellation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		path := heldLockPath(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		start := time.Now()

		lock, err := privatefiles.WaitForLock(ctx, path, 0, nil)

		if lock != nil || !errors.Is(err, privatefiles.ErrLockTimeout) || time.Since(start) != 0 {
			t.Errorf("wait = %v, %v after %v, want immediate timeout", lock, err, time.Since(start))
		}
	})
}

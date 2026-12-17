package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// slotsIn are the names in the directory root, sorted.
func slotsIn(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// slotAt claims a slot of root for repo, with a worktree of repo's commit in it.
func slotAt(t *testing.T, root, repo string) *worktreeSlot {
	t.Helper()
	s, err := claimSlot(root, repo)
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "worktree", "add", "--detach", s.tree, "HEAD")
	return s
}

// kill leaves the slot as a killed run does: everything in place, and the lock gone with its process.
func (s *worktreeSlot) kill(t *testing.T) {
	t.Helper()
	unlockOwner(s.owner)
}

func TestRunRemovesWhatADeadRunLeftAndNothingOfALiveOne(t *testing.T) {
	t.Parallel()
	root, repo := t.TempDir(), gitRepo(t, tinyModuleFiles())
	dead, live, locked := slotAt(t, root, repo), slotAt(t, root, repo), slotAt(t, root, repo)
	gitIn(t, repo, "worktree", "lock", locked.tree)
	dead.kill(t)
	locked.kill(t)
	if err := os.Mkdir(filepath.Join(root, slotPrefix+"9"), 0o700); err != nil { // of a program that locks no slot
		t.Fatal(err)
	}
	next, err := claimSlot(root, repo)
	if err != nil {
		t.Fatal(err)
	}
	if next.dir != dead.dir {
		t.Errorf("the next run's slot is %s; want the dead run's, %s", next.dir, dead.dir)
	}
	want := []string{slotPrefix + "0", slotPrefix + "1", slotPrefix + "9"}
	if got := slotsIn(t, root); !slices.Equal(got, want) {
		t.Errorf("slots %q; want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(live.tree, "go.mod")); err != nil {
		t.Errorf("the live run's worktree: %v", err)
	}
	if list := gitIn(t, repo, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 2 ||
		!strings.Contains(list, filepath.Base(live.dir)+"/wt\n") {
		t.Errorf("git lists the worktrees\n%s\nwant the repository's own and the live run's", list)
	}
	for _, s := range []*worktreeSlot{live, next} {
		s.release(repo)
	}
	want = []string{slotPrefix + "9"}
	if got := slotsIn(t, root); !slices.Equal(got, want) || worktreeCount(t, repo) != 1 {
		t.Errorf("after the release: slots %q, %d worktrees; want %q and 1", got, worktreeCount(t, repo), want)
	}
}

// A slot whose worktree cannot be removed whole keeps its lock's file, so that a later run finds it and tries again.
func TestSlotThatIsNotRemovedWholeStaysADeadRuns(t *testing.T) {
	t.Parallel()
	root, repo := t.TempDir(), gitRepo(t, tinyModuleFiles())
	dead := slotAt(t, root, repo)
	dead.kill(t)
	held := filepath.Join(dead.tree, "p")
	if err := os.Chmod(held, 0o500); err != nil {
		t.Fatal(err)
	}
	clearDeadSlots(root)
	if _, err := os.Stat(held); err == nil { // it is gone for a user whom no mode stops
		if _, err := os.Stat(filepath.Join(dead.dir, slotOwner)); err != nil {
			t.Errorf("the worktree is still there and the lock's file is not: %v", err)
		}
		if err := os.Chmod(held, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	clearDeadSlots(root)
	if left := slotsIn(t, root); len(left) > 0 || worktreeCount(t, repo) != 1 {
		t.Errorf("slots %q and %d worktrees are left; want none and the repository's own", left, worktreeCount(t, repo))
	}
}

// A run that opened a dead run's lock, and finds the slot made anew by the time it has it, leaves the slot alone.
func TestLockOfASlotMadeAnewIsNotTheDeadRunsAnyMore(t *testing.T) {
	t.Parallel()
	root, repo := t.TempDir(), gitRepo(t, tinyModuleFiles())
	dead := slotAt(t, root, repo)
	dead.kill(t)
	opened, err := os.Open(filepath.Join(dead.dir, slotOwner))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	live, err := claimSlot(root, repo) // removes the dead run's and takes its place
	if err != nil {
		t.Fatal(err)
	}
	defer live.release(repo)
	if live.dir != dead.dir {
		t.Fatalf("the live run's slot is %s; want the dead run's place, %s", live.dir, dead.dir)
	}
	if lockOwner(opened) {
		t.Error("the lock of a removed slot was taken for the lock of the slot in its place")
	}
	if owner := lockDeadSlot(live.dir); owner != nil {
		t.Error("a live run's slot was taken for a dead one's")
	}
}

// A command that this process is just starting has a copy of each open file for a moment, a slot's lock among them. The
// slot is free as soon as its run lets go, not when the last copy closes.
func TestReleasedSlotIsFreeWhileACopyOfItsLockIsOpen(t *testing.T) {
	t.Parallel()
	root, repo := t.TempDir(), gitRepo(t, tinyModuleFiles())
	dead := slotAt(t, root, repo)
	fd, err := syscall.Dup(int(dead.owner.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(fd) }()
	dead.kill(t)
	clearDeadSlots(root)
	if left := slotsIn(t, root); len(left) > 0 {
		t.Errorf("slots %q are left; want none", left)
	}
}

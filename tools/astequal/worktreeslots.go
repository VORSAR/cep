package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// A run puts each revision's worktree in a slot, a directory of the temporary one that the next run uses again. A run
// that is killed leaves its slot, and the worktree git registered there, for good. So each slot holds its run's lock,
// which the system lets go when the process ends, however it ends: a slot whose lock is free is a dead run's.

const (
	slotPrefix = "astequal-wt-"
	// slotOwner is the file of a slot that its run holds locked; its text is the repository of the slot's worktree.
	slotOwner = "owner"
)

// worktreeSlot is a slot this process holds: tree is where its worktree goes.
type worktreeSlot struct {
	dir, tree string
	owner     *os.File
}

// claimSlot makes the first of the slots 0, 1, … of the directory root that no run holds, for a worktree of repo,
// once the dead runs' are gone (clearDeadSlots). The go command keys what it compiles by the package's directory, so
// a run whose worktrees lie where an earlier one's did compiles again only what changed, where a new name each time
// fills the cache with copies. Its -trimpath would leave the directory out of the key, but it also shortens a
// standard package's file names to io/io.go and the like, which a module's own file may be called, and a file's name
// is how an imported object is told from the module's (typeCheckedSide.files).
func claimSlot(root, repo string) (*worktreeSlot, error) {
	clearDeadSlots(root)
	for n := 0; ; n++ {
		dir := filepath.Join(root, slotPrefix+strconv.Itoa(n))
		switch err := os.Mkdir(dir, 0o700); {
		case errors.Is(err, fs.ErrExist):
			continue
		case err != nil:
			return nil, err
		}
		owner, err := ownSlot(dir, repo)
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		return &worktreeSlot{dir: dir, tree: filepath.Join(dir, "wt"), owner: owner}, nil
	}
}

// ownSlot locks a new slot for this process. The file takes its name once it is locked, so no other run finds it free.
func ownSlot(dir, repo string) (*os.File, error) {
	unnamed := filepath.Join(dir, slotOwner+".new")
	owner, err := os.OpenFile(unnamed, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(owner.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		_, err = owner.WriteString(repo)
	}
	if err == nil {
		err = os.Rename(unnamed, filepath.Join(dir, slotOwner))
	}
	if err != nil {
		_ = owner.Close()
		return nil, err
	}
	return owner, nil
}

// release removes the slot with its worktree, which is no longer registered with repo, and lets its lock go.
func (s *worktreeSlot) release(repo string) {
	removeSlot(s.dir, repo)
	unlockOwner(s.owner)
}

// unlockOwner lets the lock of an owner's file go at once. Closed alone, the file stays locked while a command this
// process is just starting still has its copy.
func unlockOwner(owner *os.File) {
	_ = syscall.Flock(int(owner.Fd()), syscall.LOCK_UN)
	_ = owner.Close()
}

// removeSlot removes the slot dir and unregisters its worktree from repo. The tree goes first: git removes the record
// of a worktree that is gone whatever state a killed git left it in, the second --force also one still locked. While
// the tree cannot be removed whole the slot keeps its owner's file, so that a later run tries again.
func removeSlot(dir, repo string) {
	tree := filepath.Join(dir, "wt")
	if os.RemoveAll(tree) != nil {
		return
	}
	_, _ = git(repo, "worktree", "remove", "--force", "--force", tree)
	_ = os.RemoveAll(dir)
}

// clearDeadSlots removes the slots of root whose runs are gone. A slot with no owner's file is left: it is being made,
// or a program that locks none made it, and nothing tells whether that one still runs.
func clearDeadSlots(root string) {
	dirs, _ := filepath.Glob(filepath.Join(root, slotPrefix+"*"))
	for _, dir := range dirs {
		if owner := lockDeadSlot(dir); owner != nil {
			repo, _ := os.ReadFile(owner.Name())
			removeSlot(dir, string(repo))
			unlockOwner(owner)
		}
	}
}

// lockDeadSlot is the owner's file of the slot dir, locked by this process, when no process held it; else nil.
func lockDeadSlot(dir string) *os.File {
	owner, err := os.Open(filepath.Join(dir, slotOwner))
	if err != nil {
		return nil
	}
	if !lockOwner(owner) {
		unlockOwner(owner)
		return nil
	}
	return owner
}

// lockOwner locks an owner's file for this process; false when another holds it, or when the file is no slot's any
// more: another run removed it since it was opened, and the slot of its name may be a live one's by now.
func lockOwner(owner *os.File) bool {
	err := syscall.Flock(int(owner.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	held, errHeld := owner.Stat()
	named, errNamed := os.Stat(owner.Name())
	return errors.Join(err, errHeld, errNamed) == nil && os.SameFile(held, named)
}

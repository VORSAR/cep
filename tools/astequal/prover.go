package main

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/vorsar/cep/tools/archcheck/startupfx"
)

// prover proves commits, one at a time, and keeps what it reads of the packages outside a proven module, which are most
// of what a side links: both sides of a commit link the same ones. Nothing it keeps depends on the tree it was read
// for: the standard library as the start-up judge type-checks it (startupfx.Loader), and the init task of each
// compiled archive, which the go command names by the hash of its bytes.
type prover struct {
	judge *startupfx.Loader
	tasks map[string]string // by archive, "" for one that holds no init task
	nm    string            // the file of the go command's tool nm, once asked for
}

// newProver is a prover that has read nothing.
func newProver() *prover { return &prover{judge: startupfx.NewLoader(), tasks: map[string]string{}} }

// initTasks maps each listed package, by go list's ImportPath, to the symbol of its init task: the record the compiler
// writes in the package's archive when it has variables to set or init functions to run at start-up, or imports a
// package that has one. A package with no task has no entry.
func (p *prover) initTasks(tree string, entries []goListPackage) (map[string]string, error) {
	if err := p.readArchives(tree, entries); err != nil {
		return nil, fmt.Errorf("go tool nm: %w", err)
	}
	tasks := map[string]string{}
	for _, e := range entries {
		if task := p.tasks[e.Export]; task != "" {
			tasks[e.ImportPath] = task
		}
	}
	if tasks["runtime"] == "" { // the compiler gives runtime one always
		return nil, errors.New("go tool nm: no init task read from the packages' archives")
	}
	return tasks, nil
}

// readArchives reads the init task of each archive of entries not read before, from the symbols go tool nm lists.
func (p *prover) readArchives(tree string, entries []goListPackage) error {
	args := []string{"-sort", "none"}
	read := map[string]string{}
	for _, e := range entries {
		if _, known := p.tasks[e.Export]; !known && e.Export != "" {
			args = append(args, e.Export)
			read[e.Export] = ""
		}
	}
	if len(read) == 0 {
		return nil
	}
	nm, err := p.nmFile(tree)
	if err != nil {
		return err
	}
	if err := eachLine(tree, func(line []byte) {
		// "<archive>:\t<address> <code> <symbol>", "(_go_.o)" after the archive of a package with assembly; a symbol
		// the archive only refers to, as an imported package's task, has no address.
		if !bytes.HasSuffix(line, []byte("..inittask")) {
			return
		}
		file, symbol, _ := strings.Cut(string(line), ":\t")
		if f := strings.Fields(symbol); len(f) == 3 {
			read[strings.TrimSuffix(file, "(_go_.o)")] = f[2]
		}
	}, nm, args...); err != nil {
		return err
	}
	maps.Copy(p.tasks, read)
	return nil
}

// nmFile is the file of the go command's tool nm. A Go release holds the tool's source alone, so each go tool nm first
// works out whether the tool is built, which takes the go command far longer than nm takes to read a few archives.
func (p *prover) nmFile(tree string) (string, error) {
	if p.nm == "" {
		file, err := goOutput(tree, "tool", "-n", "nm")
		if err != nil {
			return "", err
		}
		p.nm = strings.TrimSpace(string(file))
	}
	return p.nm, nil
}

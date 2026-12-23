package bash

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// The interpreter's background jobs run within this process, and $! is a number of its own (g1).
// A script means a process: one to end from another command line, one that runs on after this. So
// each `x &` is told apart (jobVar, set by __job), $! is the process it started (__pid), and the
// script's end waits till each has started.

const (
	lastVar = "__ir_last" // the last job this shell started
	nameVar = "__ir_name" // and the interpreter's $! for it
	jobVar  = "__ir_job"  // the job a command is part of
)

// jobStart is the most one waits for a job to start its program.
const jobStart = 2 * time.Second

type job struct {
	known chan struct{} // closed once it started a program, or runs none
	once  sync.Once
	pid   int // the program it runs now
}

type jobs struct {
	mu   sync.Mutex
	all  []*job
	name map[string]string // a pid $! gave → the interpreter's name of its job
}

// asJobs rewrites each `x &` as { __ir_last=$(__job); { __ir_job=$__ir_last; x; __end $?; } & __ir_name=$!; }
// and each $! as $(__pid $__ir_name $__ir_last).
func asJobs(f *syntax.File) error {
	piece := func(src string) (*syntax.File, error) {
		return syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(src), "")
	}
	var found [][]syntax.WordPart // each beginning with a $!
	last := func(parts []syntax.WordPart) {
		for i, p := range parts {
			if x, ok := p.(*syntax.ParamExp); ok && x.Param != nil && x.Param.Value == "!" && x.Exp == nil && !x.Length {
				found = append(found, parts[i:])
			}
		}
	}
	syntax.Walk(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Word:
			last(n.Parts)
		case *syntax.DblQuoted:
			last(n.Parts)
		}
		return true
	})
	for _, parts := range found {
		f, err := piece("$(__pid \"$" + nameVar + "\" \"$" + lastVar + "\")")
		if err != nil {
			return err
		}
		parts[0] = f.Stmts[0].Cmd.(*syntax.CallExpr).Args[0].Parts[0]
	}
	var bg []*syntax.Stmt
	syntax.Walk(f, func(n syntax.Node) bool {
		if s, ok := n.(*syntax.Stmt); ok && s.Background {
			bg = append(bg, s)
		}
		return true
	})
	for _, s := range bg {
		f, err := piece("{ " + lastVar + "=$(__job); { " + jobVar + "=$" + lastVar + "; x; __end $?; } & " + nameVar + "=$!; }")
		if err != nil {
			return err
		}
		x := *s
		x.Background = false
		started := f.Stmts[0].Cmd.(*syntax.Block).Stmts[1]
		started.Cmd.(*syntax.Block).Stmts[1] = &x
		*s = syntax.Stmt{Position: s.Position, Cmd: f.Stmts[0].Cmd}
	}
	return nil
}

func (j *jobs) get(id string) *job {
	n, _ := strconv.Atoi(id)
	j.mu.Lock()
	defer j.mu.Unlock()
	if n < 1 || n > len(j.all) {
		return nil
	}
	return j.all[n-1]
}

// of is the job hc's command is part of; nil: none.
func (j *jobs) of(hc interp.HandlerContext) *job { return j.get(hc.Env.Get(jobVar).String()) }

func (j *job) runs(js *jobs, pid int) {
	if j == nil {
		return
	}
	js.mu.Lock()
	j.pid = pid
	js.mu.Unlock()
	j.once.Do(func() { close(j.known) })
}

// newJob is __job.
func newJob(t *tool) int {
	j := &t.sh.jobs
	j.mu.Lock()
	j.all = append(j.all, &job{known: make(chan struct{})})
	n := len(j.all)
	j.mu.Unlock()
	t.printf("%d\n", n)
	return 0
}

// endJob is __end <x's exit code>: the job x is over, and that its code.
func endJob(t *tool) int {
	t.sh.jobs.of(t.hc).runs(&t.sh.jobs, 0)
	code, _ := strconv.Atoi(strings.Join(t.args, ""))
	return code
}

// jobPid is __pid <the interpreter's name> <job>: the process, or that name if it has none.
func jobPid(t *tool) int {
	if len(t.args) != 2 || t.args[0] == "" {
		return 0
	}
	name, j := t.args[0], t.sh.jobs.get(t.args[1])
	if j != nil {
		select {
		case <-j.known:
		case <-time.After(jobStart):
		case <-t.ctx.Done():
		}
		t.sh.jobs.mu.Lock()
		defer t.sh.jobs.mu.Unlock()
		if j.pid != 0 {
			pid := strconv.Itoa(j.pid)
			if t.sh.jobs.name == nil {
				t.sh.jobs.name = map[string]string{}
			}
			t.sh.jobs.name[pid] = name
			name = pid
		}
	}
	t.printf("%s\n", name)
	return 0
}

// named is args with each pid $! gave as the interpreter names it.
func (j *jobs) named(args []string) []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := append([]string(nil), args...)
	for i, a := range out[1:] {
		if n, ok := j.name[a]; ok {
			out[i+1] = n
		}
	}
	return out
}

// settle waits, as r's script has ended, till each job left has started its program: that one runs
// on by itself. What is no program ends with this process.
func (j *jobs) settle(ctx context.Context, r *interp.Runner) {
	j.mu.Lock()
	all := j.all
	j.mu.Unlock()
	if len(all) == 0 {
		return
	}
	over, late := make(chan struct{}), time.After(jobStart)
	go func() { r.WaitBackground(); close(over) }()
	for _, one := range all {
		select {
		case <-one.known:
		case <-over:
			return
		case <-late:
			return
		case <-ctx.Done():
			return
		}
	}
}

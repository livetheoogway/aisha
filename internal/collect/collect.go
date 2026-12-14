// Package collect gathers request context within strict time budgets.
package collect

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Input describes the client's environment.
type Input struct {
	Cwd     string
	Shell   string
	OS      string
	Term    string
	Path    string
	Session string
}

// Collector produces one context section.
type Collector interface {
	Name() string
	Collect(ctx context.Context, in Input) (string, error)
}

// Section is one collected block.
type Section struct {
	Name string
	Text string
}

// Run executes collectors in parallel. Late or failing ones are dropped.
func Run(ctx context.Context, in Input, budget time.Duration, cs ...Collector) []Section {
	out := make([]Section, len(cs))
	var wg sync.WaitGroup
	for i, c := range cs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, budget)
			defer cancel()
			ch := make(chan string, 1)
			go func() {
				s, err := c.Collect(cctx, in)
				if err != nil {
					s = ""
				}
				ch <- s
			}()
			select {
			case s := <-ch:
				out[i] = Section{Name: c.Name(), Text: s}
			case <-cctx.Done():
			}
		}()
	}
	wg.Wait()
	kept := out[:0]
	for _, s := range out {
		if strings.TrimSpace(s.Text) != "" {
			kept = append(kept, s)
		}
	}
	return kept
}

// Format renders sections for the prompt.
func Format(ss []Section) string {
	var b strings.Builder
	for _, s := range ss {
		b.WriteString("## " + s.Name + "\n" + strings.TrimRight(s.Text, "\n") + "\n")
	}
	return b.String()
}

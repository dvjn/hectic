package commands

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"go.laravel.com/console"
)

// Start runs all of Hectic in one process tree, for a single container: the
// roles a larger deployment runs one per container.
type Start struct {
	migrate bool
}

func (*Start) Name() string { return "start" }
func (*Start) Description() string {
	return "Migrate, then run the server, a queue worker and the scheduler until one stops"
}
func (*Start) LongRunning() bool    { return true }
func (*Start) Signals() []os.Signal { return console.ShutdownSignals() }

func (s *Start) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&s.migrate, "migrate", true, "Run the pending migrations first")
}

// Run starts each role as a child process, so each shuts down gracefully on
// its own. When one ends, the rest are stopped too and the command fails, so
// the container's restart policy brings them back together.
func (s *Start) Run(ctx context.Context, c *console.Console) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if s.migrate {
		migrate := child(self, "migrate", "--force")
		if err := migrate.Run(); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}

	roles := []string{"serve", "queue:work", "schedule:work"}
	procs := make([]*exec.Cmd, 0, len(roles))
	stop := func() {
		for _, p := range procs {
			_ = p.Process.Signal(syscall.SIGTERM)
		}
	}
	type exit struct {
		role string
		err  error
	}
	exited := make(chan exit, len(roles))
	for _, role := range roles {
		p := child(self, role)
		if err := p.Start(); err != nil {
			stop()
			return fmt.Errorf("%s: %w", role, err)
		}
		procs = append(procs, p)
		go func() { exited <- exit{role, p.Wait()} }()
	}

	running := len(procs)
	var failed error
	select {
	case <-c.Signals:
	case e := <-exited:
		running--
		failed = fmt.Errorf("%s stopped: %w", e.role, cmp.Or(e.err, errors.New("exited")))
	}
	stop()
	for ; running > 0; running-- {
		<-exited
	}
	return failed
}

func child(self string, args ...string) *exec.Cmd {
	cmd := exec.Command(self, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd
}

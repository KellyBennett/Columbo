package feedback

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (o *PilotOptions) bindFlags(flags *flag.FlagSet) {
	flags.StringVar(&o.Repository, "repo", "", "repository as owner/name")
	flags.StringVar(&o.Store, "store", defaultStore(), "feedback store")
	flags.StringVar(&o.Out, "out", "", "pilot directory; use the same path to resume")
	flags.StringVar(&o.Agent, "agent", "claude", "agent executable; receives prompt on stdin")
	flags.Var(&o.AgentArgs, "agent-arg", "agent argument; repeat to replace the default Claude arguments")
	flags.StringVar(&o.Model, "model", "", "requested model (default agent's configured model)")
	flags.StringVar(&o.Columbo, "columbo", "columbo", "analyzer executable for before/after reconstructions")
	flags.Var(&o.Checks, "check", "validation shell command; repeat to replace the default go build, vet and test checks")
	flags.Var(&o.ReuseChecks, "reuse-check", "exact validation command safe to skip in another checkout; repeat to opt in")
	flags.IntVar(&o.Limit, "limit", 12, "maximum findings, balanced across reaction groups and rules")
	flags.IntVar(&o.Turns, "turns", 30, "maximum turns per default Claude invocation")
	flags.IntVar(&o.Attempts, "attempts", 2, "maximum refactoring attempts per finding")
	flags.DurationVar(&o.Timeout, "timeout", 10*time.Minute, "time limit per agent phase")
	flags.DurationVar(&o.CheckTimeout, "check-timeout", 5*time.Minute, "time limit per validation command")
	flags.StringVar(&o.Seed, "seed", "pilot-1", "repeatable sample selection seed")
	flags.Int64Var(&o.PR, "pr", 0, "restrict to one pull request")
	flags.Var(&o.Cases, "case", "restrict to a case ID; repeat for more")
	flags.BoolVar(&o.AllowReconstructed, "allow-reconstructed", false, "allow reconstructed starting revisions when the exact analyzed revision is unavailable")
	flags.StringVar(&o.Module, "module", ".", "Go module subdirectory relative to the repository")
	flags.Var(&o.PassEnv, "pass-env", "additional environment variable name to pass to agents and checks; repeat for more")
	flags.IntVar(&o.Parallel, "parallel", 1, "number of trials to run at once")
	flags.IntVar(&o.CheckParallel, "check-parallel", 0, "limit concurrent trials running validation checks; 0 uses the trial limit")
	flags.BoolVar(&o.FullTests, "full-tests", false, "run the default go test check on the whole module instead of affected packages")
	flags.StringVar(&o.Config, "config", "", "configuration path within the module (default captured CI config, then .columbo.yml)")
}

func (o *PilotOptions) configure(positional int) error {
	if err := o.validate(positional); err != nil {
		return err
	}
	var err error
	if o.Out, err = filepath.Abs(o.Out); err != nil {
		return err
	}
	if o.Store, err = filepath.Abs(o.Store); err != nil {
		return err
	}
	if o.Agent, o.AgentSHA256, err = identifyExecutable(o.Agent); err != nil {
		return err
	}
	if o.Columbo, o.ColumboSHA256, err = identifyExecutable(o.Columbo); err != nil {
		return err
	}
	if self, err := os.Executable(); err == nil {
		_, o.RunnerSHA256, _ = identifyExecutable(self)
	}
	return nil
}

func (o PilotOptions) validate(positional int) error {
	if o.CheckParallel < 0 {
		return errors.New("--check-parallel must be non-negative")
	}
	if positional != 0 || !repositoryPattern.MatchString(o.Repository) || o.Out == "" || o.Limit < 1 || o.Parallel < 1 || o.Turns < 1 || o.Attempts < 1 || o.Timeout <= 0 || o.CheckTimeout <= 0 {
		return errors.New("pilot requires --repo owner/name, --out path, and positive limits")
	}
	if filepath.IsAbs(o.Module) || o.Module == ".." || strings.HasPrefix(filepath.Clean(o.Module), ".."+string(filepath.Separator)) {
		return errors.New("--module must stay within the repository")
	}
	if filepath.IsAbs(o.Config) || o.Config == ".." || strings.HasPrefix(filepath.Clean(o.Config), ".."+string(filepath.Separator)) {
		return errors.New("--config must name a file within the module")
	}
	for _, name := range o.PassEnv {
		if name == "" || strings.ContainsAny(name, "=\x00") {
			return errors.New("--pass-env takes a variable name, not a value")
		}
	}
	return nil
}

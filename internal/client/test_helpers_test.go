package client

func newInsecureCommandRunner(cfg CommandRunnerConfig) *CommandRunner {
	cfg.AllowInsecureTLS = true
	return NewCommandRunner(cfg)
}

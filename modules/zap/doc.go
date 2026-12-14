// Package zap holds the compiler passes for go.uber.org/zap.
//
// The package does not import zap. Its passes only write the calls to zap
// into the config, so the project that registers them has zap in its own
// go.mod, and the module of GenDI does not.
//
// Register a pass in the generator of the project:
//
//	cmd.MustRun(flag.CommandLine, []di.Pass{zap.NewNamedLoggerPass()}, cmd.BuiltinSelectablePasses())
package zap

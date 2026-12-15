package main

// Logger has the Named method of *zap.Logger. The fixture does not import zap,
// because the module of the test has no access to the network.
type Logger struct{ name string }

func NewLogger() *Logger { return &Logger{} }

func (l *Logger) Named(name string) *Logger { return &Logger{name: name} }

type Worker struct{ log *Logger }

func NewWorker(log *Logger) *Worker { return &Worker{log: log} }

func (w *Worker) Channel() string { return w.log.name }

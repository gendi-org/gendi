package zap

import (
	di "github.com/gendi-org/gendi"
)

// NewNamedLoggerPass returns the pass that gives each service with the logger
// tag and a channel attribute its own logger: the result of
// logger.Named(<channel>).
func NewNamedLoggerPass() *di.ScopedDependencyPass {
	return &di.ScopedDependencyPass{
		PassName:   "zap",
		Tag:        "logger",
		Attribute:  "channel",
		Dependency: "logger",
		Suffix:     ".logger",
		Build: func(dependency, channel string) di.Constructor {
			return di.Constructor{
				Method: "@" + dependency + ".Named",
				Args: []di.Argument{
					{Kind: di.ArgLiteral, Literal: di.NewStringLiteral(channel)},
				},
			}
		},
	}
}

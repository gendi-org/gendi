package stdlib

import (
	di "github.com/gendi-org/gendi"
)

// NewSLogPass returns the pass that gives each service with the logger tag
// and a channel attribute its own logger: the result of
// logger.With("channel", <channel>).
func NewSLogPass() *di.ScopedDependencyPass {
	return &di.ScopedDependencyPass{
		PassName:   "slog",
		Tag:        "logger",
		Attribute:  "channel",
		Dependency: "logger",
		Suffix:     ".logger",
		Build: func(dependency, channel string) di.Constructor {
			return di.Constructor{
				Method: "@" + dependency + ".With",
				Args: []di.Argument{
					{Kind: di.ArgLiteral, Literal: di.NewStringLiteral("channel")},
					{Kind: di.ArgLiteral, Literal: di.NewStringLiteral(channel)},
				},
			}
		},
	}
}

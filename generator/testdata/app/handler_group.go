package app

import "iter"

type HandlerGroup struct{}

func NewHandlerSlice([]*HandlerA) *HandlerGroup {
	return &HandlerGroup{}
}

func NewHandlerMap(map[string]*HandlerA) *HandlerGroup {
	return &HandlerGroup{}
}

func NewHandlerSequence(iter.Seq2[string, *HandlerA]) *HandlerGroup {
	return &HandlerGroup{}
}

type localHandler = Handler

func NewHandlerList([]localHandler) *HandlerGroup {
	return &HandlerGroup{}
}

func NewCallbackSlice([]func()) *HandlerGroup {
	return &HandlerGroup{}
}

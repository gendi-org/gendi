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

func NewCallback() func() {
	return func() {}
}

func NewCallbackSlice([]func()) *HandlerGroup {
	return &HandlerGroup{}
}

func NewCallbackMap(map[string]func()) *HandlerGroup {
	return &HandlerGroup{}
}

func NewCallbackSequence(iter.Seq2[string, func()]) *HandlerGroup {
	return &HandlerGroup{}
}

type Record = struct{ id int }

func NewPrivateRecord() struct{ id int } {
	return Record{}
}

func NewPrivateRecords([]struct{ id int }) *HandlerGroup {
	return &HandlerGroup{}
}

func NewPrivateMethods([]interface{ handle() }) *HandlerGroup {
	return &HandlerGroup{}
}

type hiddenHandler interface{ Handle() }

func NewHandlers() []*HandlerA {
	return nil
}

func NewHiddenHandlers([]hiddenHandler) *HandlerGroup {
	return &HandlerGroup{}
}

type hiddenName string

func NewNamedGroup(hiddenName) *HandlerGroup {
	return &HandlerGroup{}
}

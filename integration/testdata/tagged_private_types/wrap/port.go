package wrap

import "test/lib"

type Port = lib.Port

func Count(ports []*Port, records []lib.Record, count int) int {
	return len(ports) + len(records) + count
}

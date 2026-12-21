package lists

import "fmt"

type label = string
type First []label
type Second []string
type FirstAlias = First
type privateList []label
type secondAlias = privateList

func NewFirst() First { return First{"test"} }
func NewEmpty() First { return nil }

func NewResult(first FirstAlias, second Second, alias secondAlias, plain []string,
	fromPlain Second, empty Second, boxed []any,
) string {
	shared := &first[0] == &second[0] && &first[0] == &alias[0] && &first[0] == &plain[0]
	return fmt.Sprintf("shared=%t plain=%s nil=%t boxed=%s", shared, fromPlain[0], empty == nil, boxed[0])
}

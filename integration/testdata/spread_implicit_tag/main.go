package main

import "fmt"

func main() {
	c := NewContainer(nil)
	fmt.Printf("%q\n", c.MustValue())
}

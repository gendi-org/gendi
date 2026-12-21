package main

import "fmt"

func main() {
	c := NewContainer(nil)
	c.MustApp().Run()
	fmt.Printf("%#v\n%#v\n", c.MustResult(), c.MustEmpty())
	for _, g := range c.MustGreeters() {
		fmt.Println(g.Name())
	}
}

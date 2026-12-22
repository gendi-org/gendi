package main

import "fmt"

func main() {
	c := NewContainer(nil)
	fmt.Println(c.MustDescribeDefined())
	fmt.Println(c.MustDescribeUnnamed())
	fmt.Println(c.MustClosers())
	fmt.Println(c.MustCountWords())
	fmt.Println(c.MustCountCallbacks())
	fmt.Println(c.MustSumPoints())
}

package main

import "fmt"

func main() {
	c := NewContainer(nil)
	// Channel() == "worker" proves NewNamedLoggerPass rewired @logger -> @logger.Named("worker").
	fmt.Println(c.MustWorker().Channel())
}

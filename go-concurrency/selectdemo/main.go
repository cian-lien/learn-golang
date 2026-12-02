package main

import (
	"fmt"
	"time"
)

func main() {
	right := make(chan int, 1)

	// right <- 20

	select {
	case <-time.After(time.Second):
		fmt.Println("等待超时")
	case value := <-right:
		fmt.Println("right", value)
	}
}

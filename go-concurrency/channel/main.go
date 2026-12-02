package main

import (
	"fmt"
	"sync"
)

func main() {
	ch := make(chan int)
	var wg sync.WaitGroup
	for _, n := range []int{2, 3, 4} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- n * n
		}()
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	for {
		result, ok := <-ch
		if !ok {
			break
		}
		fmt.Println("结果：", result)
	}

	fmt.Println("结束")

}

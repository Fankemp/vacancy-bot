package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Fankemp/vacancy-bot/bot"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var wg sync.WaitGroup
	var taskWg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				fmt.Println("Завершаем работту епта")
				return
			default:
				fmt.Print(".")
				time.Sleep(500 * time.Millisecond)
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		fmt.Println("Бот запускается")
		bot.Start(ctx, &taskWg)
	}()
	<-ctx.Done()
	wg.Wait()
	fmt.Println("  выключаем все")
}

package bot

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Fankemp/vacancy-bot/hh"
	"github.com/joho/godotenv"
	"gopkg.in/telebot.v3"
)

func Start(ctx context.Context, taskWg *sync.WaitGroup) {
	if err := godotenv.Load(); err != nil {
		return
	}
	token := os.Getenv("BOT_TOKEN")

	b, err := telebot.NewBot(telebot.Settings{
		Token:  token,
		Poller: &telebot.LongPoller{Timeout: 10 * time.Second},
	})

	if err != nil {
		panic(err)
	}

	b.Handle("/start", func(c telebot.Context) error {
		return c.Send("Привет! Я помогу найти работу на HH.ru.\nИспользуй команду: /find [название]")
	})

	b.Handle("/stats", func(c telebot.Context) error {
		taskWg.Add(1)
		defer taskWg.Done()
		total := atomic.LoadInt64(&hh.TotalRequests)

		hh.StatsMu.RLock()
		stats := fmt.Sprintf("📊 Статистика:\n- Всего запросов: %d\n- Популярные слова: %v", total, hh.QueryStats)
		hh.StatsMu.RUnlock()

		return c.Send(stats)
	})

	b.Handle("/find", func(c telebot.Context) error {
		taskWg.Add(1)
		defer taskWg.Done()
		query := c.Message().Payload
		if query == "" {
			return c.Send("Напишите название должности, например: /find Golang")
		}
		c.Send("🔍 Ищу лучшие предложения...")
		vacancies := hh.FetchAll(strings.ToLower(query))

		if len(vacancies) == 0 {
			return c.Send("Ничего не нашел по вашему запросу 😔")
		}

		for _, v := range vacancies {
			c.Send(v.ToMessage())
			time.Sleep(250 * time.Millisecond)
		}
		c.Send(fmt.Sprintf("✅ Показ завершен. Найдено всего: %d", len(vacancies)))

		return nil
	})

	go func() {
		fmt.Println("Бот запущен и слушает сообщения: ")
		b.Start()
	}()

	<-ctx.Done()
	fmt.Println("Получена команда на выключение...")
	b.Stop()
}

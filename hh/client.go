package hh

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	url2 "net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type HHResponse struct {
	Items []Vacancy `json:"items"`
	Found int       `json:"found"`
}

type Vacancy struct {
	Name                  string        `json:"name"`
	Employer              NamedEntity   `json:"employer"`
	Snippet               Snippet       `json:"snippet"`
	Schedule              NamedEntity   `json:"schedule"`
	Address               Address       `json:"address"`
	ApplyAlternateUrl     string        `json:"apply_alternate_url"`
	WorkFormat            []NamedEntity `json:"work_format"`
	WorkingHours          []NamedEntity `json:"working_hours"`
	WorkingScheduleByDays []NamedEntity `json:"work_schedule_by_days"`
	Experience            NamedEntity   `json:"experience"`
	Employment            NamedEntity   `json:"employment"`
}

type NamedEntity struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

type Address struct {
	City     string `json:"city"`
	Street   string `json:"street"`
	Building string `json:"building"`
}

type Snippet struct {
	Requirement    string `json:"requirement"`
	Responsibility string `json:"responsibility"`
}

func cleanHTML(s string) string {
	r := strings.NewReplacer(
		"<highlighttext>", "",
		"</highlighttext>", "",
		"<br/>", "\n",
	)
	return r.Replace(s)
}

func (v Vacancy) ToMessage() string {
	var b strings.Builder

	b.WriteString(fmt.Sprintf("Вакансия: %s\n", v.Name))
	b.WriteString(fmt.Sprintf("Компания: %s\n", v.Employer.Name))
	b.WriteString(fmt.Sprintf("Опыт: %s\n", v.Experience.Name))
	b.WriteString(fmt.Sprintf("Занятость: %s, %s\n", v.Employment.Name, v.Schedule.Name))

	if len(v.WorkFormat) > 0 {
		var formats []string
		for _, f := range v.WorkFormat {
			formats = append(formats, f.Name)
		}
		b.WriteString(fmt.Sprintf("Формат: %s\n", strings.Join(formats, ", ")))
	}

	if v.Address.City != "" {
		b.WriteString(fmt.Sprintf("Город: %s\n", v.Address.City))
	}

	if v.Snippet.Requirement != "" {
		b.WriteString(fmt.Sprintf("Требования: %s\n", cleanHTML(v.Snippet.Requirement)))
	}

	b.WriteString(fmt.Sprintf("Ссылка: %s\n", v.ApplyAlternateUrl))

	return b.String()
}

var TotalRequests int64
var (
	StatsMu    sync.RWMutex
	QueryStats = make(map[string]int)
)

func searchAsync(ctx context.Context, query string, page int) <-chan []Vacancy {
	out := make(chan []Vacancy)
	go func() {
		defer close(out)

		atomic.AddInt64(&TotalRequests, 1)

		safeQuery := url2.QueryEscape(query)
		url := fmt.Sprintf("https://api.hh.ru/vacancies?text=%s&area=40&page=%d&per_page=5", safeQuery, page)

		req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
		req.Header.Set("User-Agent", "VacancyBot/1.0")
		client := &http.Client{}
		resp, err := client.Do(req)

		if err != nil {
			return
		}
		defer resp.Body.Close()

		var result HHResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err == nil {
			out <- result.Items
		}
	}()
	return out
}

func FanIn(ctx context.Context, channels ...<-chan []Vacancy) <-chan []Vacancy {
	finalOut := make(chan []Vacancy)
	var wg sync.WaitGroup

	multipex := func(c <-chan []Vacancy) {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case res, ok := <-c:
				if !ok {
					return
				}
				finalOut <- res
			}
		}
	}
	wg.Add(len(channels))
	for _, ch := range channels {
		go multipex(ch)
	}

	go func() {
		wg.Wait()
		close(finalOut)
	}()
	return finalOut
}

func FetchAll(query string) []Vacancy {
	StatsMu.Lock()
	QueryStats[query]++
	StatsMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ch1 := searchAsync(ctx, query, 0)
	ch2 := searchAsync(ctx, query, 1)
	ch3 := searchAsync(ctx, query, 2)

	merged := FanIn(ctx, ch1, ch2, ch3)

	var allVacancies []Vacancy

	for m := range merged {
		allVacancies = append(allVacancies, m...)
	}

	return allVacancies
}

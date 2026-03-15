package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"regexp"
	"sort"
)

func main() {

	file, err := os.Open("access.log")
	if err != nil {
		log.Fatalf("Error opening file: %v", err)
	}

	var logRegex = regexp.MustCompile(`^(?P<ip>\S+) \S+ \S+ \[.*?\] ".*?" (?P<status>\d{3})`)

	defer file.Close()

	scanner := bufio.NewScanner(file)

	linesCount := 0

	analytics := make(map[string]*IpStat)

	for scanner.Scan() {
		line := scanner.Text()

		matches := logRegex.FindStringSubmatch(line)

		if matches != nil {
			ip := matches[1]
			status := matches[2]
			if analytics[ip] == nil {
				analytics[ip] = &IpStat{
					TotalRequests: 0,
					StatusCodes:   make(map[string]int),
				}
			}
			analytics[ip].TotalRequests++
			analytics[ip].StatusCodes[status]++
		}

		linesCount++
	}

	if err := scanner.Err(); err != nil {
		log.Fatalf("error reading file: %v", err)
	}

	entries := make([]IPStatEntry, 0, len(analytics))

	for ip, stats := range analytics {
		entries = append(entries, IPStatEntry{
			IP:    ip,
			Stats: stats,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Stats.TotalRequests > entries[j].Stats.TotalRequests
	})

	fmt.Println("=== Топ IP-адресов по активности ===")

	// Защита от выхода за пределы массива, если адресов меньше 10
	limit := 10
	if len(entries) < limit {
		limit = len(entries)
	}

	for i := 0; i < limit; i++ {
		entry := entries[i]
		fmt.Printf("%d. IP: %s | Всего запросов: %d\n", i+1, entry.IP, entry.Stats.TotalRequests)

		// Выводим разбивку по кодам (обходим вложенную мапу)
		fmt.Print("   Коды ответов: ")
		for code, count := range entry.Stats.StatusCodes {
			fmt.Printf("[%s: %d] ", code, count)
		}
		fmt.Println("\n------------------------------------")
	}

	fmt.Printf("\nУспешно прочитано строк: %d\n", linesCount)

}

type IpStat struct {
	TotalRequests int
	StatusCodes   map[string]int
}

type IPStatEntry struct {
	IP    string
	Stats *IpStat
}

package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// Стандартный NTP v3/v4 запрос времени
	ntpQuery = []byte{0x1b, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	// Стандартный DNS запрос (A-запись для example.com)
	dnsQuery = []byte{0xaa, 0xaa, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07, 0x65, 0x78, 0x61, 0x6d, 0x70, 0x6c, 0x65, 0x03, 0x63, 0x6f, 0x6d, 0x00, 0x00, 0x01, 0x00, 0x01}
)

func main() {
	var scanTCP, scanUDP bool
	var startPort, endPort int
	var host string

	args := os.Args[1:]

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-t":
			scanTCP = true
		case "-u":
			scanUDP = true
		case "-p", "--ports":
			if i+2 < len(args) {
				p1, err1 := strconv.Atoi(args[i+1])
				p2, err2 := strconv.Atoi(args[i+2])

				if err1 == nil && err2 == nil {
					startPort = p1
					endPort = p2
					i += 2
				} else {
					fmt.Println("Ошибка: порты N1 и N2 должны быть числами")
					return
				}
			} else {
				fmt.Println("Ошибка: после -p нужно указать два порта (например: -p 80 100)")
				return
			}
		default:
			if host == "" {
				host = args[i]
			}
		}
	}

	if startPort == 0 || endPort == 0 || host == "" {
		fmt.Println("Использование: portscan [-t] [-u] -p N1 N2 <хост>")
		fmt.Println("Пример: go run main.go -t -u -p 1 1000 scanme.nmap.org")
		return
	}

	if startPort < 1 || startPort > 65535 || endPort < 1 || endPort > 65535 {
		fmt.Println("Ошибка: номера портов должны быть в диапазоне от 1 до 65535")
		return
	}

	if startPort > endPort {
		startPort, endPort = endPort, startPort
	}

	var wg sync.WaitGroup
	sema := make(chan struct{}, 150)
	var printMutex sync.Mutex

	printResult := func(protocol, port, service string) {
		printMutex.Lock()
		if service != "" {
			fmt.Printf("%s %s %s\n", protocol, port, service)
		} else {
			fmt.Printf("%s %s\n", protocol, port)
		}
		printMutex.Unlock()
	}

	for port := startPort; port <= endPort; port++ {
		if scanTCP {
			wg.Add(1)
			sema <- struct{}{}

			go func(p int) {
				defer wg.Done()
				defer func() { <-sema }()

				service, isOpen := checkTCP(host, p)
				if isOpen {
					printResult("TCP", strconv.Itoa(p), service)
				}

			}(port)
		}
		if scanUDP {
			wg.Add(1)
			sema <- struct{}{}

			go func(p int) {
				defer wg.Done()
				defer func() { <-sema }()

				service, isOpen := checkUDP(host, p)
				if isOpen {
					printResult("UDP", strconv.Itoa(p), service)
				}

			}(port)
		}
	}

	wg.Wait()

	fmt.Println("Сканирование завершено")
}

func checkTCP(host string, port int) (string, bool) {
	address := fmt.Sprintf("%s:%d", host, port)
	conn, err := net.DialTimeout("tcp", address, 2*time.Second)
	if err != nil {
		return "", false //порт закрыт
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(1 * time.Second))
	buffer := make([]byte, 1024)
	n, err := conn.Read(buffer)

	if err != nil && n > 0 {
		response := string(buffer[:n])
		responseUpper := strings.ToUpper(response)

		if strings.Contains(response, "220") || strings.Contains(responseUpper, "SMTP") {
			return "SMTP", true
		}
		if strings.Contains(response, "+OK") {
			return "POP3", true
		}
		if strings.Contains(response, "* OK") || strings.Contains(responseUpper, "IMAP") {
			return "IMAP", true
		}
	}

	signature := fmt.Sprintf("HEAD / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host)

	conn.SetReadDeadline(time.Now().Add(1 * time.Second))
	conn.Write([]byte(signature))

	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err = conn.Read(buffer)
	if err == nil && n > 0 {
		response := string(buffer[:n])
		if strings.Contains(response, "HTTP/") {
			return "HTTP", true
		}
	}

	return "", true
}

func checkUDP(host string, port int) (string, bool) {
	address := fmt.Sprintf("%s:%d", host, port)

	conn, err := net.Dial("udp", address)
	if err != nil {
		if strings.Contains(err.Error(), "permission denied") {
			fmt.Printf("Недостаточно прав для UDP сканирования порта %d\n", port)
		}
		return "", false
	}
	defer conn.Close()

	buffer := make([]byte, 1024)

	// проверка на NTP
	conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
	conn.Write(ntpQuery)
	conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))

	n, err := conn.Read(buffer)
	if err == nil && n > 0 {
		return "NTP", true
	}

	// проверка на DNS
	conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
	conn.Write(dnsQuery)
	conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	n, err = conn.Read(buffer)
	if err == nil && n > 0 {
		return "DNS", true
	}
	return "", false
}

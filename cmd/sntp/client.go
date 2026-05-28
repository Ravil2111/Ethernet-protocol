package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"time"
)

func main() {
	// Подключаемся к нашему серверу на Windows (localhost)
	// Укажи здесь тот же порт, на котором запущен твой sntp.go
	serverAddr := "127.0.0.1:1234"

	conn, err := net.Dial("udp", serverAddr)
	if err != nil {
		log.Fatalf("Failed to connect to server: %v", err)
	}
	defer conn.Close()

	// Формируем запрос клиента (48 байт)
	request := make([]byte, 48)
	// 0x1B (в двоичном 00011011) = LI: 0 (2 бита), VN: 3 (3 бита), Mode: 3 (Клиент, 3 бита)
	request[0] = 0x1B

	fmt.Println("Sending request to", serverAddr, "...")
	_, err = conn.Write(request)
	if err != nil {
		log.Fatalf("Error sending data: %v", err)
	}

	// Ждем ответ от сервера
	response := make([]byte, 48)
	// Устанавливаем таймаут, чтобы клиент не завис навсегда, если сервер молчит
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, err = conn.Read(response)
	if err != nil {
		log.Fatalf("Error reading response (maybe server is not running?): %v", err)
	}

	// Читаем время из ответа (байты 40-43)
	ntpSeconds := binary.BigEndian.Uint32(response[40:44])

	// Переводим обратно из NTP-времени (от 1900 года) в обычное (от 1970 года)
	unixTime := int64(ntpSeconds) - 2208988800
	parsedTime := time.Unix(unixTime, 0)

	fmt.Println("--- SUCCESS ---")
	fmt.Printf("Time received from server: %v\n", parsedTime)
	fmt.Printf("Current real time:         %v\n", time.Now().Truncate(time.Second))
}

package main

import (
	"flag"
	"fmt"
	"log"
	"net"
)

func main() {
	// 1. Настраиваем флаги командной строки
	// flag.Int принимает: имя флага, значение по умолчанию, описание
	delay := flag.Int("d", 0, "Delay in seconds (can be negative)")
	port := flag.Int("p", 123, "Port to listen on")

	// Обязательно нужно вызвать Parse(), чтобы флаги считались
	flag.Parse()

	fmt.Printf("Starting SNTP server on port %d with delay %d seconds...\n", *port, *delay)

	// 2. Формируем адрес для прослушивания
	// UDPAddr требует IP и порт. Если IP пустой, сервер слушает все интерфейсы
	addr := net.UDPAddr{
		Port: *port,
		IP:   net.ParseIP("0.0.0.0"),
	}

	// 3. Открываем UDP соединение
	conn, err := net.ListenUDP("udp", &addr)
	if err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
	// Не забываем закрыть соединение при завершении работы программы
	defer conn.Close()

	// 4. Подготавливаем буфер для чтения входящих пакетов
	// Пакет SNTP всегда занимает ровно 48 байт
	buffer := make([]byte, 48)

	fmt.Println("Server is running and waiting for clients...")

	// Бесконечный цикл сервера
	for {
		// Читаем данные из сокета.
		// ReadFromUDP возвращает количество прочитанных байт, адрес клиента и ошибку
		n, clientAddr, err := conn.ReadFromUDP(buffer)
		if err != nil {
			log.Printf("Error reading from UDP: %v", err)
			continue
		}

		// Убеждаемся, что получили пакет правильного размера
		if n < 48 {
			log.Printf("Received packet is too small from %s", clientAddr.String())
			continue
		}

		// Выводим IP клиента, как того требует задача
		fmt.Printf("Received request from: %s\n", clientAddr.IP.String())

		// TODO: Здесь будет логика обработки пакета и отправки ответа
	}
}

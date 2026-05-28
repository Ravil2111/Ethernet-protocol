package main

//
//import (
//	"fmt"
//	"net"
//	"time"
//)
//
//func main() {
//	// scanme.nmap.org — это специальный сервер, созданный разработчиками Nmap
//	// специально для легального тестирования сканеров портов.
//	host := "scanme.nmap.org"
//
//	fmt.Printf("Начинаем сканирование %s...\n", host)
//
//	// Сканируем небольшой диапазон портов последовательно
//	for port := 75; port <= 85; port++ {
//		address := fmt.Sprintf("%s:%d", host, port)
//		timeout := 2 * time.Second
//
//		// Пытаемся подключиться по TCP
//		conn, err := net.DialTimeout("tcp", address, timeout)
//		if err != nil {
//			// Если произошла ошибка (таймаут или отказ), значит порт закрыт/отфильтрован
//			// fmt.Printf("Порт %d закрыт\n", port) // Можно раскомментировать для отладки
//			continue
//		}
//
//		// Если ошибки нет, соединение установлено! Не забываем его закрыть.
//		conn.Close()
//		fmt.Printf("TCP %d открыт\n", port)
//	}
//
//	fmt.Println("Сканирование завершено.")
//}

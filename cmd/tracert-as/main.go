package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

type WhoisData struct {
	Netname string
	AS      string
	Country string
}

func main() {
	if len(os.Args) < 2 {
		os.Exit(1)
	}

	rawAddress := os.Args[1]

	// пытаемся распарсить как IP или разрешить DNS
	ip := resolveAddress(rawAddress)
	if ip == nil {
		// если указан некорректный адрес
		fmt.Printf("%s is invalid\n", rawAddress)
		os.Exit(1)
	}

	targetIP, err := net.ResolveIPAddr("ip4", ip.String())
	if err != nil {
		fmt.Printf("%s is invalid\r\n", rawAddress)
		os.Exit(1)
	}

	runTraceroute(targetIP)
}

func resolveAddress(address string) net.IP {
	// сначала проверяем, не ввел ли пользователь готовый IP-адрес
	parsedIP := net.ParseIP(address)
	if parsedIP != nil {
		// если это IPv4, конвертируем его к 4-байтовому формату
		return parsedIP.To4()
	}

	// если это не IP, пытаемся разрешить DNS-имя
	ips, err := net.LookupIP(address)
	if err != nil || len(ips) == 0 {
		return nil
	}

	// берем первый попавшийся IPv4-адрес
	for _, resolvedIP := range ips {
		if ipv4 := resolvedIP.To4(); ipv4 != nil {
			return ipv4
		}
	}

	return nil
}

func GetWhoisInfo(ip string) (WhoisData, error) {
	var result WhoisData

	ianaResponse, err := sendWhoisRequest(ip, "whois.iana.org")
	if err != nil {
		return result, fmt.Errorf("ошибка запроса к IANA: %w", err)
	}

	// ищем к какому регистратору нас перенаправили
	referralServer := extractRegex(ianaResponse, `(?i)refer:\s*([^\s]+)`)
	if referralServer == "" {
		return result, fmt.Errorf("не найден сервер перенаправления в ответе IANA")
	}

	rirResponse, err := sendWhoisRequest(ip, referralServer)
	if err != nil {
		return result, fmt.Errorf("ошибка запроса к %s: %w", referralServer, err)
	}

	// ищем поля без учета регистра (флаг ?i) и многострочно (флаг ?m)
	result.Netname = extractRegex(rirResponse, `(?im)^(?:netname):\s*([^\r\n]+)`)
	result.Country = extractRegex(rirResponse, `(?im)^(?:country):\s*([A-Za-z]+)`)

	// AS может называться origin, origin-as или aut-num
	rawAS := extractRegex(rirResponse, `(?im)^(?:origin|origin-as|aut-num):\s*([^\r\n]+)`)

	result.AS = strings.TrimPrefix(strings.ToUpper(rawAS), "AS")

	if strings.ToUpper(result.Country) == "EU" {
		result.Country = ""
	}

	return result, nil
}

func sendWhoisRequest(query, server string) (string, error) {
	conn, err := net.DialTimeout("tcp", server+":43", 5*time.Second)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	_, err = fmt.Fprintf(conn, "%s\r\n", query)
	if err != nil {
		return "", err
	}

	buffer, err := io.ReadAll(conn)
	if err != nil {
		return "", err
	}

	return string(buffer), nil
}

func extractRegex(text, pattern string) string {
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(text)
	if len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

func runTraceroute(targetIP *net.IPAddr) {
	conn, err := icmp.ListenPacket("ip4:icmp", "0.0.0.0")
	if err != nil {
		// проверяем, связана ли ошибка с правами доступа
		if strings.Contains(err.Error(), "operation not permitted") || strings.Contains(err.Error(), "permission denied") {
			fmt.Println("Для выполнения трассировки не хватает прав. Пожалуйста, запустите скрипт с правами администратора (sudo)")
			return
		}
		fmt.Printf("Ошибка при открытии сокета: %v\n", err)
		return
	}
	defer conn.Close()

	pconn := conn.IPv4PacketConn()

	maxHops := 30
	timeout := 2 * time.Second

	for ttl := 1; ttl <= maxHops; ttl++ {

		pconn.SetTTL(ttl)

		msg := icmp.Message{
			Type: ipv4.ICMPTypeEcho,
			Code: 0,
			Body: &icmp.Echo{
				ID:   os.Getpid() & 0xffff,
				Seq:  ttl,
				Data: []byte("TRACEROUTE-TEST-DATA"),
			},
		}

		msgBytes, err := msg.Marshal(nil)
		if err != nil {
			fmt.Println("Ошибка сборки пакета:", err)
			return
		}

		_, err = conn.WriteTo(msgBytes, targetIP)
		if err != nil {
			fmt.Println("Ошибка отправки:", err)
			return
		}

		conn.SetReadDeadline(time.Now().Add(timeout))
		replyBytes := make([]byte, 1500)
		n, peer, err := conn.ReadFrom(replyBytes)

		if err != nil {
			fmt.Printf("%d. *\n\n", ttl)
			continue
		}

		fmt.Printf("%d. %s\n\n", ttl, peer.String())

		parsedPeer := net.ParseIP(peer.String())
		if parsedPeer != nil && (parsedPeer.IsPrivate() || parsedPeer.IsLoopback()) {
			fmt.Printf("local\r\n\r\n")
		} else {
			time.Sleep(500 * time.Millisecond)

			whois, err := GetWhoisInfo(peer.String())
			if err == nil {

				var parts []string

				if whois.Netname != "" {
					parts = append(parts, whois.Netname)
				}
				if whois.AS != "" {
					parts = append(parts, whois.AS)
				}

				if whois.Country != "" {
					parts = append(parts, whois.Country)
				}

				if len(parts) > 0 {
					fmt.Printf("%s\r\n", strings.Join(parts, ", "))
				}

			} else {
				fmt.Printf("\r\n")
			}
		}

		rm, err := icmp.ParseMessage(1, replyBytes[:n])
		if err != nil {
			continue
		}

		if rm.Type == ipv4.ICMPTypeEchoReply {
			break
		}
	}
}

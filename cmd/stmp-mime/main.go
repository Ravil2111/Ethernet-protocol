package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/term"
)

var (
	helpFlag    = flag.Bool("help", false, "справка")
	hFlag       = flag.Bool("h", false, "справка")
	sslFlag     = flag.Bool("ssl", false, "использовать SSL/TLS (STARTTLS)")
	serverFlag  = flag.String("server", "", "адрес SMTP-сервера (адрес[:порт])")
	sFlag       = flag.String("s", "", "адрес SMTP-сервера (адрес[:порт])")
	toFlag      = flag.String("to", "", "почтовый адрес получателя")
	tFlag       = flag.String("t", "", "почтовый адрес получателя")
	fromFlag    = flag.String("from", "<>", "почтовый адрес отправителя")
	fFlag       = flag.String("f", "<>", "почтовый адрес отправителя")
	subjectFlag = flag.String("subject", "Happy Pictures", "тема письма")
	authFlag    = flag.Bool("auth", false, "запрашивать ли авторизацию")
	verboseFlag = flag.Bool("verbose", false, "отображение протокола работы")
	vFlag       = flag.Bool("v", false, "отображение протокола работы")
	dirFlag     = flag.String("directory", ".", "каталог с изображениями")
	dFlag       = flag.String("d", ".", "каталог с изображениями")
)

func logProtocol(verbose bool, prefix, message string) {
	if verbose {
		fmt.Printf("%s %s", prefix, message)
	}
}

func readSMTPResponse(reader *bufio.Reader, verbose bool) (int, string, error) {
	var fullResponse strings.Builder
	var code int

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return 0, "", err
		}
		logProtocol(verbose, "<-", line)
		fullResponse.WriteString(line)

		if len(line) < 4 {
			return 0, "", fmt.Errorf("неверный формат ответа: %s", line)
		}

		fmt.Sscanf(line[:3], "%d", &code)

		if line[3] == ' ' {
			break
		}
	}
	return code, fullResponse.String(), nil
}

func sendCommand(conn io.Writer, reader *bufio.Reader, cmd string, verbose bool) (int, string, error) {
	logProtocol(verbose, "->", cmd+"\r\n")
	fmt.Fprintf(conn, "%s\r\n", cmd)
	return readSMTPResponse(reader, verbose)
}

func buildMIMEMessage(from, to, subject, dir string) ([]byte, error) {
	buf := new(bytes.Buffer)
	writer := multipart.NewWriter(buf)

	buf.WriteString(fmt.Sprintf("From: %s\r\n", from))
	buf.WriteString(fmt.Sprintf("To: %s\r\n", to))
	buf.WriteString(fmt.Sprintf("Subject: %s\r\n", subject))
	buf.WriteString("MIME-Version: 1.0\r\n")
	buf.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=%s\r\n\r\n", writer.Boundary()))

	// Текст письма (опционально)
	textHeader := make(textproto.MIMEHeader)
	textHeader.Set("Content-Type", "text/plain; charset=utf-8")
	textPart, _ := writer.CreatePart(textHeader)
	textPart.Write([]byte("See attached pictures!\r\n"))

	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	for _, file := range files {
		ext := strings.ToLower(filepath.Ext(file.Name()))
		if !file.IsDir() && (ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".gif") {
			content, err := os.ReadFile(filepath.Join(dir, file.Name()))
			if err != nil {
				continue
			}

			attHeader := make(textproto.MIMEHeader)
			attHeader.Set("Content-Type", fmt.Sprintf("image/%s; name=\"%s\"", strings.TrimPrefix(ext, "."), file.Name()))
			attHeader.Set("Content-Transfer-Encoding", "base64")
			attHeader.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", file.Name()))

			attPart, _ := writer.CreatePart(attHeader)

			b64 := base64.StdEncoding.EncodeToString(content)
			for i := 0; i < len(b64); i += 76 {
				end := i + 76
				if end > len(b64) {
					end = len(b64)
				}
				attPart.Write([]byte(b64[i:end] + "\r\n"))
			}
		}
	}
	writer.Close()
	return buf.Bytes(), nil
}

func main() {
	flag.Parse()

	if *helpFlag || *hFlag {
		flag.Usage()
		return
	}

	server := *serverFlag
	if *sFlag != "" {
		server = *sFlag
	}
	to := *toFlag
	if *tFlag != "" {
		to = *tFlag
	}
	from := *fromFlag
	if *fFlag != "" {
		from = *fFlag
	}
	verbose := *verboseFlag || *vFlag
	dir := *dirFlag
	if *dFlag != "." {
		dir = *dFlag
	}

	if server == "" || to == "" {
		log.Fatal("Ошика: параметры --server и --to обязательны.")
	}
	if !strings.Contains(server, ":") {
		server += ":25"
	}

	emailData, err := buildMIMEMessage(from, to, *subjectFlag, dir)
	if err != nil {
		log.Fatalf("Ошибка формирования письма: %v", err)
	}
	emailSize := len(emailData)

	var password string
	if *authFlag {
		fmt.Print("Введите пароль для SMTP: ")
		bytePassword, err := term.ReadPassword(int(syscall.Stdin))
		if err != nil {
			log.Fatalf("\nОшибка чтения пароля: %v", err)
		}
		password = string(bytePassword)
		fmt.Println()
	}

	conn, err := net.Dial("tcp", server)
	if err != nil {
		log.Fatalf("Ошибка подключения к серверу: %v", err)
	}
	defer conn.Close()

	reader := bufio.NewReader(conn)
	readSMTPResponse(reader, verbose)

	host, _, _ := net.SplitHostPort(server)
	code, resp, _ := sendCommand(conn, reader, "EHLO localhost", verbose)
	if code != 250 {
		log.Fatalf("Сервер не поддерживает ESMTP")
	}

	supportsStartTLS := strings.Contains(strings.ToUpper(resp), "STARTTLS")
	supportsPipelining := strings.Contains(strings.ToUpper(resp), "PIPELINING")

	if *sslFlag && supportsStartTLS {
		code, _, _ = sendCommand(conn, reader, "STARTTLS", verbose)
		if code == 220 {
			tlsConn := tls.Client(conn, &tls.Config{ServerName: host})
			err = tlsConn.Handshake()
			if err != nil {
				log.Fatalf("Ошибка TLS рукопожатия: %v", err)
			}
			conn = tlsConn
			reader = bufio.NewReader(conn)
			sendCommand(conn, reader, "EHLO localhost", verbose)
		}
	}

	if *authFlag {
		authStr := "\x00" + from + "\x00" + password
		authB64 := base64.StdEncoding.EncodeToString([]byte(authStr))
		code, _, _ = sendCommand(conn, reader, "AUTH PLAIN "+authB64, verbose)
		if code != 235 {
			log.Fatalf("Ошибка авторизации. Код: %d", code)
		}
	}

	mailFromCmd := fmt.Sprintf("MAIL FROM:<%s> SIZE=%d", from, emailSize)
	rcptToCmd := fmt.Sprintf("RCPT TO:<%s>", to)
	dataCmd := "DATA"

	if supportsPipelining {
		logProtocol(verbose, "->", mailFromCmd+" (pipelining)\r\n")
		logProtocol(verbose, "->", rcptToCmd+" (pipelining)\r\n")
		logProtocol(verbose, "->", dataCmd+" (pipelining)\r\n")

		fmt.Fprintf(conn, "%s\r\n%s\r\n%s\r\n", mailFromCmd, rcptToCmd, dataCmd)

		readSMTPResponse(reader, verbose)
		readSMTPResponse(reader, verbose)
		code, _, _ = readSMTPResponse(reader, verbose)
		if code != 354 {
			log.Fatalf("Сервер не готов принять данные, код: %d", code)
		}
	} else {
		sendCommand(conn, reader, mailFromCmd, verbose)
		sendCommand(conn, reader, rcptToCmd, verbose)
		code, _, _ = sendCommand(conn, reader, dataCmd, verbose)
		if code != 354 {
			log.Fatalf("Сервер не готов принять данные, код: %d", code)
		}
	}

	if verbose {
		fmt.Println("-> [Отправка тела письма...]")
	}
	conn.Write(emailData)
	sendCommand(conn, reader, ".", verbose)

	sendCommand(conn, reader, "QUIT", verbose)
}

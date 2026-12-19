// Клиент FastCGI: передаёт запрос в PHP-FPM и возвращает ответ.
package php

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

func fcgiWrite(w io.Writer, kind byte, data []byte) error {
	for {
		n := min(len(data), 65535)
		h := [8]byte{1, kind, 0, 1}
		binary.BigEndian.PutUint16(h[4:], uint16(n))
		if _, err := w.Write(append(h[:], data[:n]...)); err != nil {
			return err
		}
		if data = data[n:]; len(data) == 0 {
			return nil
		}
	}
}

// fcgi отправляет запрос в PHP-FPM и пишет его ответ в w; строки из потока ошибок PHP уходят в logf.
// Возвращает код ответа; ошибка — только если ответ ещё не начат и вызывающий может ответить сам.
func fcgi(sock string, env map[string]string, body io.Reader, w http.ResponseWriter, logf func(string)) (int, error) {
	c, err := net.DialTimeout("unix", sock, 3*time.Second)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	out := bufio.NewWriterSize(c, 64<<10)
	fcgiWrite(out, fcgiBegin, []byte{0, 1, 0, 0, 0, 0, 0, 0}) // роль «ответчик», соединение после запроса закрывается
	var params []byte
	size := func(n int) []byte {
		if n < 128 {
			return []byte{byte(n)}
		}
		return binary.BigEndian.AppendUint32(nil, uint32(n)|1<<31)
	}
	for k, v := range env {
		params = append(append(append(append(params, size(len(k))...), size(len(v))...), k...), v...)
	}
	fcgiWrite(out, fcgiParams, params)
	fcgiWrite(out, fcgiParams, nil)
	buf := make([]byte, 32<<10)
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if err := fcgiWrite(out, fcgiStdin, buf[:n]); err != nil {
				return 0, err
			}
		}
		if rerr != nil {
			break
		}
	}
	fcgiWrite(out, fcgiStdin, nil)
	if err := out.Flush(); err != nil {
		return 0, err
	}

	// ответ: поток stdout начинается с заголовков, как у CGI
	pr, pw := io.Pipe()
	go func() {
		in := bufio.NewReader(c)
		for {
			var h [8]byte
			if _, err := io.ReadFull(in, h[:]); err != nil {
				pw.CloseWithError(err)
				return
			}
			data := make([]byte, int(binary.BigEndian.Uint16(h[4:]))+int(h[6]))
			if _, err := io.ReadFull(in, data); err != nil {
				pw.CloseWithError(err)
				return
			}
			data = data[:len(data)-int(h[6])]
			switch h[1] {
			case fcgiStdout:
				pw.Write(data)
			case fcgiStderr:
				logf(strings.TrimSpace(string(data)))
			case fcgiEnd:
				pw.Close()
				return
			}
		}
	}()
	defer pr.Close()
	br := bufio.NewReader(pr)
	head, err := textproto.NewReader(br).ReadMIMEHeader()
	if err != nil && len(head) == 0 {
		return 0, err
	}
	status := http.StatusOK
	if v := head.Get("Status"); v != "" {
		status, _ = strconv.Atoi(strings.Fields(v)[0])
		head.Del("Status")
	} else if head.Get("Location") != "" {
		status = http.StatusFound
	}
	for k, v := range head {
		w.Header()[k] = v
	}
	w.WriteHeader(status)
	io.Copy(w, br)
	return status, nil
}

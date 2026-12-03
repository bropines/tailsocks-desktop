package managed

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
)

// receive reads one answer. Nothing else is sent meanwhile, so the reader
// never takes a part of the next one.
func receive(c net.Conn, req *http.Request) (status int, body map[string]any, raw string, err error) {
	res, err := http.ReadResponse(bufio.NewReader(c), req)
	if err != nil {
		return 0, nil, "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err == nil {
		err = json.Unmarshal(b, &body)
	}
	return res.StatusCode, body, string(b), err
}

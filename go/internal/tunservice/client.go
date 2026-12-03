package tunservice

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

// callTimeout is longer than the longest "off": ending tailscaled and the
// cleanup.
const callTimeout = 90 * time.Second

// Call sends one request on c and closes it. An error of the service is in the
// response.
func Call(c net.Conn, r Request) (resp Response, err error) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(callTimeout))
	r.Version = Version
	b, err := json.Marshal(r)
	if err != nil {
		return resp, err
	}
	// The service may have refused the call and closed it before it read the
	// request. Its reason can then still be read.
	_, werr := c.Write(append(b, '\n'))
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil && werr != nil {
		return resp, werr
	}
	if err == nil {
		err = json.Unmarshal(line, &resp)
	}
	if err == nil && resp.Version != Version {
		err = fmt.Errorf("the TUN service speaks version %d, this program speaks %d: update both", resp.Version, Version)
	}
	if err != nil {
		err = fmt.Errorf("no answer from the TUN service: %w", err)
	}
	return resp, err
}

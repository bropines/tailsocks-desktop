package update

import (
	"bufio"
	"context"
	"errors"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// SystemProxy is what the operating system says about its proxy. The hosts
// are "host:port", as the system writes them.
type SystemProxy struct {
	Enabled bool
	// Auto: the system also, or only, takes its proxy from a script (PAC).
	Auto              bool
	HTTPS, SOCKS, All string
	Bypass            []string
}

const readTimeout = 5 * time.Second

// readSystem asks the system with one short command. It changes nothing.
func readSystem(ctx context.Context) (SystemProxy, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	var name string
	var args []string
	var parse func(string) SystemProxy
	switch runtime.GOOS {
	case "darwin":
		name, args, parse = "scutil", []string{"--proxy"}, parseScutil
	case "windows":
		name, parse = "reg", parseReg
		args = []string{"query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`}
	case "linux":
		name, args, parse = "gsettings", []string{"list-recursively", "org.gnome.system.proxy"}, parseGSettings
	default:
		return SystemProxy{}, errors.New("this system has no proxy settings that are read")
	}
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return SystemProxy{}, errors.New(name + " gave no answer")
	}
	return parse(string(out)), nil
}

func hostPort(host, port string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if port = strings.TrimSpace(port); port != "" && port != "0" {
		host += ":" + port
	}
	return host
}

// parseScutil reads "scutil --proxy".
func parseScutil(out string) SystemProxy {
	values := map[string]string{}
	var bypass []string
	inList := false
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		key, value, ok := strings.Cut(line, " : ")
		switch {
		case inList && line == "}":
			inList = false
		case inList && ok:
			bypass = append(bypass, value)
		case ok && key == "ExceptionsList":
			inList = true
		case ok:
			values[key] = value
		}
	}
	sys := SystemProxy{Bypass: bypass, Auto: values["ProxyAutoConfigEnable"] == "1"}
	if values["HTTPSEnable"] == "1" {
		sys.HTTPS = hostPort(values["HTTPSProxy"], values["HTTPSPort"])
	}
	if values["SOCKSEnable"] == "1" {
		sys.SOCKS = hostPort(values["SOCKSProxy"], values["SOCKSPort"])
	}
	sys.Enabled = sys.HTTPS != "" || sys.SOCKS != ""
	return sys
}

var regLine = regexp.MustCompile(`^\s+(\S+)\s+(REG_\w+)\s*(.*?)\s*$`)

// parseReg reads "reg query" of the Internet Settings of the user.
func parseReg(out string) SystemProxy {
	values := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if m := regLine.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			values[m[1]] = m[3]
		}
	}
	sys := SystemProxy{Auto: values["AutoConfigURL"] != ""}
	if values["ProxyEnable"] != "0x1" {
		return sys
	}
	sys.Bypass = strings.Split(values["ProxyOverride"], ";")
	server := values["ProxyServer"]
	if !strings.Contains(server, "=") {
		sys.All = server
	}
	for _, part := range strings.Split(server, ";") {
		scheme, addr, ok := strings.Cut(part, "=")
		switch {
		case !ok:
		case strings.EqualFold(scheme, "https"):
			sys.HTTPS = addr
		case strings.EqualFold(scheme, "socks"):
			sys.SOCKS = addr
		}
	}
	sys.Enabled = sys.HTTPS != "" || sys.SOCKS != "" || sys.All != ""
	return sys
}

// parseGSettings reads "gsettings list-recursively org.gnome.system.proxy".
func parseGSettings(out string) SystemProxy {
	values := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.SplitN(strings.TrimSpace(line), " ", 3)
		if len(fields) == 3 {
			values[fields[0]+" "+fields[1]] = fields[2]
		}
	}
	text := func(key string) string { return strings.Trim(values[key], "'") }
	mode := text("org.gnome.system.proxy mode")
	sys := SystemProxy{Auto: mode == "auto"}
	if mode != "manual" {
		return sys
	}
	sys.HTTPS = hostPort(text("org.gnome.system.proxy.https host"), values["org.gnome.system.proxy.https port"])
	sys.SOCKS = hostPort(text("org.gnome.system.proxy.socks host"), values["org.gnome.system.proxy.socks port"])
	for _, h := range strings.Split(strings.Trim(values["org.gnome.system.proxy ignore-hosts"], "[]"), ",") {
		sys.Bypass = append(sys.Bypass, strings.Trim(strings.TrimSpace(h), "'"))
	}
	sys.Enabled = sys.HTTPS != "" || sys.SOCKS != ""
	return sys
}

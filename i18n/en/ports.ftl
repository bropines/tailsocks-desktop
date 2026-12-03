# Messages start with "ports-". Ports are text, so that no language writes
# them like an amount.
ports-title = Ports of the proxies
ports-hint = Each account has its own SOCKS5 and HTTP ports on 127.0.0.1. They never change by themselves. Enter numbers from 1024 to 65535 that nothing else uses, or let TailSocks choose free ones. It chooses them once, and then they stay.
ports-now = SOCKS5 { $socks }, HTTP { $http }
ports-unknown = The ports are not known
ports-save = Save…
ports-free = Choose free ones…
ports-wrong = A port must be a number from 1024 to 65535.
ports-same = SOCKS5 and HTTP cannot have the same port { $port }.
ports-used = Port { $port } belongs to the account “{ $name }”, even while that account is stopped.
ports-changing = Changing the ports. Then the account restarts if it runs. This takes a few seconds.
ports-question = Change the ports of “{ $name }”?
ports-change = { $proxy }: { $old }, then port { $port }
ports-change-free = { $proxy }: { $old }, then another free port, which TailSocks chooses
ports-restart = The account restarts once, and all connections through its proxies end. If it cannot start, it stays stopped and says why. The new ports stay saved, and you can change them again.
ports-stopped = The account is stopped and does not start.
ports-programs = Programs that you set up with an old port do not follow. Enter the new one in them. That also includes copied addresses and commands, SSH settings with a port, and variables such as HTTP_PROXY. Another program may get the old port, and would then receive their connections.
ports-system = If the system proxy is on for this account, it keeps the old HTTP port. TailSocks warns you until you put the old settings back on the “Apps” page. After that you can turn it on again with the new port.
ports-browser = Close the browser windows that TailSocks has opened for this account, then open them again.
ports-control = If accounts reach their control server through this one, change the port there and in the saved proxies too.
ports-confirm = Change

# The HTTP proxy of an account can be turned off. SOCKS5 is always on.
http-title = HTTP proxy
http-use = HTTP proxy
http-use-hint = SOCKS5 is always on and is the main way: the browser, the system, programs and checks use it first. The HTTP proxy is only for programs that cannot use SOCKS5, for example a browser when the proxies have a password. If you turn it off, tailscaled starts without it. Its port stays reserved for this account and comes back unchanged when you turn it on again.
http-line-on = On, port { $port }
http-line-off = Off, port { $port } is kept
http-line-off-new = Off
apps-http-off = Off
apps-http-off-hint = The HTTP proxy of this account is off. SOCKS5 is always on. Turn the HTTP proxy on in Settings, Local proxies, if a program needs it.
apps-env-all = ALL_PROXY uses SOCKS5 and asks the names through the proxy. Some programs ignore it.
apps-env-no-http = The HTTP proxy is off, so there are no HTTP_PROXY and HTTPS_PROXY. A program that only knows those needs the HTTP proxy: turn it on in Settings, Local proxies.
apps-needs-http-button = Turn on the HTTP proxy
apps-browser-needs-http = The proxies have a password. This browser cannot log in to SOCKS5, so it needs the HTTP proxy, and that is off.
apps-system-needs-http = The proxies have a password. The system has no SOCKS5 login, so its proxy needs the HTTP proxy of the account, and it is off.
home-proxy-socks = SOCKS5:{ " " }{ $name }
backup-risk-http = The HTTP proxy would be on. Another port of this computer then speaks a second proxy protocol, and a program that finds it can use it.
apps-system-socks-note = The system gets the SOCKS5 proxy. Some programs ignore the system’s SOCKS setting and connect directly; use the browser profile or the terminal settings for them.
more-open-http-off = The HTTP proxy of this account is off, so there is nothing to open. Turn it on above.

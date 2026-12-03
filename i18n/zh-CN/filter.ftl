# Messages start with "filter-". They help with DNS filters of other makers,
# only in proxy mode.
filter-title = AdGuard 等 DNS 过滤器
filter-tailscale = 代理使用 Tailscale DNS
filter-doh = 代理使用你的 DNS-over-HTTPS 服务器
filter-unknown = 目前不知道代理使用哪个 DNS

filter-names = 该账号的代理通过 Tailscale DNS 或你填写的 DNS-over-HTTPS 服务器（设置 → DNS）解析程序交给它们的名称，从不使用这台电脑的 DNS。因此在这台电脑上设置的过滤器收不到这些名称。要过滤它们，请在那里填入过滤器的 DNS-over-HTTPS 地址。
filter-programs = 有些程序会自己解析名称，然后才使用代理。这台电脑上的过滤器通常不认识 tailnet 的名称。因此请让代理来解析：对于 SOCKS5，这通常称为 socks5h 或“通过代理进行 DNS”，对于 HTTP 代理则是默认行为。不经代理时，在此模式下无法访问 tailnet 的地址，因此只提供地址没有用。
filter-server = 在代理模式下，TailSocks 在这台电脑上没有可以填入过滤器的 DNS 服务器，也不会更改系统的 DNS。
filter-loop = 如果过滤器把自己的连接经由 TailSocks 的代理发出，请在该过滤器中排除 tailscaled。否则 tailscaled 的连接可能再次进入它自己的代理。
filter-tailnet = 如果过滤器是 tailnet 的 DNS 服务器（如 Pi-hole），只要没有填写 DNS-over-HTTPS 服务器，代理也会像查询 100.100.100.100 的程序一样使用它。请关闭上面的“tailnet 的 DNS 无应答时使用”，以免备用 DNS 绕过过滤器作答。

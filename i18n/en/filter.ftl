# Messages start with "filter-". They help with DNS filters of other makers,
# only in proxy mode.
filter-title = DNS filters such as AdGuard
filter-tailscale = The proxies use Tailscale DNS
filter-doh = The proxies use your DNS-over-HTTPS server
filter-unknown = Which DNS the proxies use is not known now

filter-names = The account's proxies look up the names that programs give them, with Tailscale DNS or your DNS-over-HTTPS server (Settings → DNS), never with this computer's DNS. So a filter that is set on this computer does not get these names. To filter them, enter the filter's DNS-over-HTTPS address there.
filter-programs = Some programs look up names themselves and only then use the proxy. A filter on this computer usually does not know the names of the tailnet. So let the proxy look them up: with SOCKS5 that is often called socks5h or “DNS through the proxy”, and with the HTTP proxy it is usual. Without the proxy, the addresses of the tailnet cannot be reached in this mode, so an address alone does not help.
filter-server = In proxy mode, TailSocks has no DNS server on this computer that you could enter in a filter, and it does not change the system's DNS.
filter-loop = If a filter sends its own connections through a proxy of TailSocks, exclude tailscaled from that filter. Otherwise tailscaled's connections can end up in its own proxy again.
filter-tailnet = If the filter is a DNS server of the tailnet, such as Pi-hole, the proxies use it too, as programs that ask 100.100.100.100 do, unless you entered a DNS-over-HTTPS server. Turn off “Use it when the tailnet's DNS is silent” above, so that the backup DNS does not answer without the filter.

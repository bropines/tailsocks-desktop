# Messages start with "filter-". They help with DNS filters of other makers,
# only in proxy mode.
filter-title = AdGuard 等 DNS 過濾器
filter-tailscale = 代理使用 Tailscale DNS
filter-doh = 代理使用你的 DNS-over-HTTPS 伺服器
filter-unknown = 目前不知道代理使用哪個 DNS

filter-names = 帳號的代理會以 Tailscale DNS 或你填寫的 DNS-over-HTTPS 伺服器（設定 → DNS）查詢程式交給它們的名稱，絕不使用這台電腦的 DNS。因此設在這台電腦上的過濾器收不到這些名稱。若要過濾，請在那裡填入過濾器的 DNS-over-HTTPS 位址。
filter-programs = 有些程式會自行查詢名稱，之後才使用代理。這台電腦上的過濾器通常不知道 tailnet 的名稱。因此請讓代理來查詢：使用 SOCKS5 時，這通常稱為 socks5h 或「經由代理的 DNS」，HTTP 代理則本來就是這樣。沒有代理時，在此模式下無法連到 tailnet 的位址，所以只給位址是沒有用的。
filter-server = 在代理模式下，TailSocks 在這台電腦上沒有可供你填入過濾器的 DNS 伺服器，也不會變更系統的 DNS。
filter-loop = 若過濾器把它自己的連線送經 TailSocks 的代理，請將 tailscaled 排除在該過濾器之外。否則 tailscaled 的連線可能會再次進入它自己的代理。
filter-tailnet = 若過濾器是 tailnet 的 DNS 伺服器（例如 Pi-hole），只要沒有填寫 DNS-over-HTTPS 伺服器，代理也會像詢問 100.100.100.100 的程式一樣使用它。請關閉上方的「在 tailnet 的 DNS 沒有回應時使用」，以免備用 DNS 繞過過濾器回答。

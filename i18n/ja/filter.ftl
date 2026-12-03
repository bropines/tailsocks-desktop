# Messages start with "filter-". They help with DNS filters of other makers,
# only in proxy mode.
filter-title = AdGuard などの DNS フィルター
filter-tailscale = プロキシは Tailscale DNS を使います
filter-doh = プロキシはあなたの DNS-over-HTTPS サーバーを使います
filter-unknown = プロキシがどの DNS を使うかは現在不明です

filter-names = アカウントのプロキシは、プログラムから渡された名前を Tailscale DNS または指定した DNS-over-HTTPS サーバー（設定 → DNS）で引きます。このコンピューターの DNS は使いません。そのため、このコンピューターで設定したフィルターにはこれらの名前は届きません。フィルターしたい場合は、そこにフィルターの DNS-over-HTTPS アドレスを入力してください。
filter-programs = 一部のプログラムは、自分で名前を引いてからプロキシを使います。このコンピューター上のフィルターは、通常 tailnet の名前を知りません。そのため、プロキシに名前を引かせてください。SOCKS5 では socks5h や “プロキシ経由の DNS” と呼ばれることが多く、HTTP プロキシでは通常そうなります。プロキシなしでは、このモードで tailnet のアドレスには到達できないため、アドレスだけでは役に立ちません。
filter-server = プロキシモードでは、TailSocks にはフィルターに入力できる DNS サーバーがこのコンピューター上になく、システムの DNS も変更しません。
filter-loop = フィルターが自身の接続を TailSocks のプロキシ経由にする場合は、そのフィルターから tailscaled を除外してください。そうしないと、tailscaled の接続が再び自分自身のプロキシに入ってしまう可能性があります。
filter-tailnet = フィルターが Pi-hole のような tailnet の DNS サーバーの場合、DNS-over-HTTPS サーバーを指定していなければ、100.100.100.100 に問い合わせるプログラムと同じくプロキシもそれを使います。フィルターなしでバックアップ DNS が応答しないよう、上の「tailnet の DNS が応答しないときに使う」をオフにしてください。

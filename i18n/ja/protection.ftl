# Messages start with "protection-".

# The proxies' password
protection-password = プロキシのパスワード
protection-password-set = SOCKS5 と HTTP に設定済み
protection-password-none = 未設定：ここにいる全ユーザーがプロキシを使えます
protection-password-none-old = 未設定：tailnet もプロキシに到達できる可能性があります
protection-password-off = パスワードがないと、このコンピューターの他のユーザーが、このアカウントの 2 つのプロキシを使えます。tailnet 内のデバイスが使えるのは、「ローカルプロキシ」で開放したものだけです。
protection-password-off-old = パスワードがないと、このコンピューターの他のユーザーが、このアカウントの 2 つのプロキシを使えます。受信接続がブロックされていない限り、このコンピューターへの接続が許可されている tailnet 内のデバイスも使えます。
protection-password-on = ユーザー名とパスワードは、SOCKS5 と HTTP の両方のプロキシ共通です。
protection-password-limits = プロキシのパスワードを送信できないプログラムもあります。たとえば、Chromium ベースのブラウザーは SOCKS5 にパスワードを送信できず、Windows のシステムプロキシはまったく送信できません。
protection-password-udp = SOCKS5 経由の UDP は、パスワードによる保護が弱くなります：SOCKS5 が確認するのは、プログラムの IP アドレスとポートだけです。プログラムがポートを指定していない場合、最初のリクエストの前に、このコンピューター上の別のプログラムがその代わりになる可能性があります。まれに、別のアカウントの tailnet 内のデバイスがそうなることもあります。
protection-password-udp-title = SOCKS5 経由の UDP
protection-password-udp-short = tailnet からは保護されていません
protection-password-udp-off = SOCKS5 は tailnet に開放されていて、その UDP の保護はオフです。このアカウントの tailnet 内の別のデバイスが、パスワードなしでプロキシ経由でデータを送信したり、プログラムの応答を取得したりできる可能性があります。保護は「ローカルプロキシ」にあります。
protection-password-visible = あなた自身のユーザーのプログラムは、パスワードを読み取れます：実行中の tailscaled の環境と、アカウントのフォルダー内のそのファイルからです。
protection-restarts = 変更のたびに、このアカウントが実行中であれば 1 回再起動し、その接続が終了します。
protection-password-generate = 作成
protection-password-regenerate = 新しく作成
protection-password-own = 独自のパスワード
protection-password-enter = 入力…
protection-password-see = 現在のパスワード
protection-password-show = 表示
protection-password-hide = 非表示
protection-password-without = パスワードなしでプロキシを使う
protection-password-remove = 削除
protection-user = ユーザー名
protection-secret = パスワード
protection-unclear = 応答からパスワードを読み取れませんでした。

# On the accounts page
protection-urls = プロキシにはユーザー名とパスワードが必要です。これらのボタンはアドレス全体をコピーし、そこにパスワードが含まれます：
protection-url-socks = パスワード付きの SOCKS5 URL をコピー
protection-url-http = パスワード付きの HTTP URL をコピー
protection-url-copied = パスワード付きでコピーしました

# On the devices page
protection-ssh = コピーできる SSH コマンドはありません：これらのプロキシにはパスワードが必要です。nc は送信できず、tailsocks プログラムもありません。

# The kill switch
protection-kill-switch = キルスイッチ
protection-kill-hint = エグジットノードが選択されているのにそれを経由するルートがない間、このアカウントのプロキシ経由の接続と名前の検索は拒否されます。そうしないと、直接送信されてしまいます。
protection-kill-limits = これらのプロキシを使わないプログラムは保護されません。このアカウントの tailscaled が停止した後も、何も保護されません：その場合プロキシは閉じられ、プログラムが直接接続する設定になっていれば直接接続する可能性があります。
protection-around = エグジットノードの迂回を許可
protection-around-on = エグジットノードを迂回してもよい
protection-needs = 先にキルスイッチをオンにしてください
protection-kill-dns = エグジットノードが見つけられない場合の公開名
protection-kill-dns-hint = 公開名は直接調べられますが、エグジットノード経由のあらゆる方法が失敗した後に限ります。その場合、ローカルネットワーク、その DNS サーバー、公開 DNS サーバーに、名前とこのコンピューターのアドレスが見える可能性があります。接続はブロックされたままです。
protection-kill-cgnat = 100.64.0.0/10 内の他のネットワーク
protection-kill-cgnat-hint = Tailscale と同じアドレスを持つネットワーク（プロバイダーのものなど）向けです。この範囲で、tailnet 内のどのデバイスも持っていないアドレスには、エグジットノードを迂回して直接接続します。
protection-kill-search = このコンピューターの検索ドメインを使った名前
protection-kill-search-hint = 見つからなかった名前は、後ろに検索ドメインを付けて再試行されます（例：nas.office の後に nas.office.company.example）。その長い名前は、別のネットワークのものでも、エグジットノードを迂回して直接問い合わせられる可能性があります。これをオフにする場合は、そのような名前を完全に書いてください。ドットのない名前は従来どおり機能します。

# Its state in a few words, and as a whole
protection-short-off = キルスイッチはオフです
protection-short-ready = オン、エグジットノード選択済み
protection-short-no-exit = エグジットノードなし、何も保護されていません
protection-short-blocking = ブロック中：ルートがありません
protection-short-direct-dns = 名前がエグジットノードを迂回して問い合わされました
protection-short-not-running = 何も保護されていません：tailscaled が動作していません
protection-short-unknown = 機能しているか不明です
protection-kill-not-running = このアカウントの tailscaled が動作していないため、キルスイッチは現在何も保護していません。
protection-kill-unknown = キルスイッチが現在機能しているか不明です。
protection-kill-no-exit = キルスイッチはオンですが、エグジットノードが選択されていないため、接続が直接送信される可能性があります。
protection-kill-ready = キルスイッチは、選択したエグジットノードに対してオンです。tailscaled は、現在何かをブロックしているとは報告していません。
protection-kill-blocking = キルスイッチが接続をブロックしています：選択したエグジットノードを経由するルートがありません。別のエグジットノードを選択するか、オフにしてください。
protection-kill-direct-dns = DNS がエグジットノード経由で機能していません。過去 1 分間に、設定で許可されているとおり、名前が直接調べられました。

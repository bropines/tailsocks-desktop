# Messages start with "tun-". Every one of them gets $os: linux, macos or
# windows. On macOS the block is only partial, so only Linux may say "kill
# switch". Nothing here may promise what the limits deny: TUN is not tested.

tun-title = TUN
tun-preview = TUN は試験的な機能です。仮想マシンでしかテストされていないため、頼らないでください。コンピューター全体のネットワーク（全ユーザー分）を変更します。

# The state in a few words. "Not known" never means "off".
tun-now-absent = TUN サービスは動作していません
tun-now-no-layer = 不明：TailSocks に接続できません
tun-now-unknown = 不明
tun-now-blocking = インターネットなし：ブロックが有効で、TUN は動作していません
tun-now-lost = エグジットノードが失われましたが、ブロックは維持されています
tun-now-stopped = オフ
tun-now-starting = 起動中
tun-now-waiting = 停止中、再起動します
tun-now-failed = 動作していません
tun-now-conflict = 現在は起動できません
tun-now-running = 実行中、接続状態は不明
tun-now-connected = 接続済み
tun-now-disconnected = 切断
tun-now-connecting = 接続中
tun-now-login = ログインが必要です
tun-now-approval = ネットワークの管理者がこのデバイスを承認する必要があります

# One line each. The whole text opens below it.
tun-line-preview = 試験的：仮想マシンでのみテスト済み
tun-line-blocking = ブロックが有効なため、インターネットに接続できません
tun-line-direct = TUN の動作中もブロックはありません
tun-line-other-program = 別のプログラムがブロックを解除しました
tun-line-unknown = ブロックが有効かどうか不明です
tun-line-browser = ブロックが有効：ここではブラウザーでログインページを開けません
tun-browser-text = 別のデバイスで、QR コードまたはリンクのコピーを使ってリンクを開くか、認証キーでログインしてください。追加されるのはこのコンピューターで、別のデバイスではありません。
tun-line-owner-other = TUN は別のユーザーのものです
tun-line-owner-none = TUN にはまだ所有者がいません
tun-line-owner-unknown = TUN の所有者が不明です
tun-line-service = TUN の状態が不明です
tun-line-node = 読み取れないものがあります
tun-lost = エグジットノードが失われました。もう一度選択してください
tun-lost-text = tailscaled は、選択されていたエグジットノードを認識できなくなりました。TUN がオンの間は、エグジットノードを選択するまでブロックが維持されます。エグジットノードなしで続けるには、TUN をオフにしてからもう一度オンにしてください。TUN がオフのときは、プログラムは直接接続できます。
tun-lost-choose = エグジットノードを選択

# Its own account
tun-account-title = アカウント
tun-node-later = 不明。TUN の実行中で、あなたが所有者の場合に表示されます。
tun-value-unknown = 不明
tun-wait = 現在は実行できません
tun-only-owner = 状態が判明している間は、所有者のみが変更できます
tun-choose-server = サーバーを選択してください。独自のサーバーには完全なアドレスが必要です。
tun-login-key = キーでログイン
tun-user = ユーザー
tun-tailnet = ネットワーク
tun-device = このデバイス
tun-key = キーの有効期限
tun-key-never = 無期限
tun-key-expired = 期限切れ
tun-key-days = { $days ->
        [0] 今日
        [one] { $days } 日後
       *[other] { $days } 日後
    }
tun-connection = 接続
tun-login-row = ログイン
tun-disconnect = 切断
tun-logout = ログアウト
tun-new-link = TUN の新しいリンクを取得しますか？
tun-new-link-server = 新しいリンクはこのサーバー用です：{ $server }
tun-unconfirmed = ここではログアウトしました。コントロールサーバーが確認しておらず、このデバイスがまだ一覧に残っている可能性があります

# Its exit node
tun-exit-title = エグジットノード
tun-exit-now = 現在
tun-exit-choose = 選択
tun-exit-without = エグジットノードなし
tun-exit-remove = 削除
tun-exit-lan = エグジットノード使用中のローカルネットワーク
tun-exit-login = 先にログインして接続してください。tailscaled はログイン前の選択を保存しません。
tun-exit-none = なし
tun-exit-automatic = 自動選択、どれかは不明
tun-exit-online = { $name }、オンライン
tun-exit-offline = { $name }、オフライン
tun-exit-gone = { $name } はこのネットワークのエグジットノードではなくなりました
tun-exit-unsure = { $name }、オンラインかどうか不明
tun-exit-unknown = 不明
tun-exit-search = 名前で検索
tun-exit-nothing = このネットワークにはエグジットノードがありません。
tun-exit-not-found = この名前のエグジットノードはありません。
tun-exit-suggested = おすすめ

# What is known now
tun-asking = TUN サービスに問い合わせ中…
tun-no-layer = TailSocks のバックグラウンドプログラムが応答しないため、TUN の状態が不明です。TUN やそのブロックがオフという意味ではありません。
tun-absent = TUN サービスがインストールされていないか、動作していません。以前にブロックを設定していた場合、それが残っている可能性があります。以下の管理者用コマンドで解除できます。
tun-unknown = TUN サービスの動作が不明です。TUN やそのブロックがオフという意味ではありません。
tun-says = サービスまたはバックグラウンドプログラムからの報告：
tun-state-stopped = TUN は停止しています
tun-state-starting = TUN は起動中です
tun-state-running = TUN のプロセスは実行中です。そのネットワークが機能しているかどうかはここでは不明です
tun-state-waiting = TUN は終了しました。サービスが再起動します
tun-state-failed = TUN は動作していません：サービスが断念したか、何が動いているか分かりません
tun-state-conflict = 現在 TUN を起動できません：別の Tailscale クライアントが動作している可能性があります。原因がなくなったら、もう一度 TUN をオンにしてください
tun-state-other = このバージョンが認識しない状態：{ $state }
tun-wanted-on = 所有者が TUN をオンにしました。
tun-wanted-off = 所有者が TUN をオフにしました。
tun-owner-you = あなたが TUN の所有者です（{ $owner }）。
tun-owner-other = TUN の所有者は別のユーザーです（{ $owner }）。操作できるのは所有者のみです。
tun-owner-none = TUN には所有者がいません。管理者が以下のコマンドで所有者を設定する必要があります。
tun-owner-unknown = TUN の所有者は { $owner } です。それがあなたかどうかは不明です。
tun-ssh-on = 管理者が TUN での Tailscale SSH を許可しました。
tun-ssh-off = TUN での Tailscale SSH はオフです。

# The block now
tun-block-blocking = ブロックが有効で TUN が動作していないため、インターネットに接続できません。TUN が動作するか、直接アクセスを許可すると復旧します。ブラウザーもログインページを開けません。
tun-block-on = ブロックが有効です。制限事項は以下に一覧があります。TUN がログインを求めても、ブラウザーでそのページを開けません。
tun-block-lan = ブロックはローカルネットワークを通しますが、その DNS は通しません。
tun-block-off = 現在ブロックはありません。直接アクセスが機能するという意味ではありません。
tun-block-no-exit = 現在ブロックはありません。サービスがブロックを設定するのは、エグジットノードが選択されている場合、またはそれが不明な場合のみです。直接アクセスが機能するという意味ではありません。
tun-block-direct = 直接アクセスが選択されているため、TUN の動作中もブロックはありません。直接アクセスが機能するという意味ではありません。
tun-block-unknown = ブロックが有効かどうか不明です（{ $block }）。保護されているとも、オフであるとも考えないでください。
tun-block-other-program = 別のプログラムがブロックを削除したか、自身のルールを優先させており、サービスはそれを元に戻せません。トラフィックがエグジットノードを迂回して直接送信される可能性があります。ブロックが保護しているとも、オフであるとも考えないでください。

# Turning it on and off
tun-on = TUN をオンにする
tun-on-again = 再試行
tun-off = TUN をオフにしてブロックを解除する
tun-allow = 直接アクセスを許可
tun-off-hint = TUN をオフにすると、ブロックも解除されます。ブロックの設定は次回のために残ります。このボタンは状態が不明な間も使えます。それでも解決しない場合は、所有者が tailsocks-service off を、管理者が以下のコマンドを実行できます。
tun-changing = サービスの応答を待っています。TUN をオフにするには 1 分以上かかることがあります。
tun-error-tun_absent = 何も変更されていません：TUN サービスがインストールされていないか、動作していません。ブロックが残っている可能性があります
tun-error-tun_no_connection = 何も変更されていません：TUN サービスに接続できませんでした。ブロックが残っている可能性があります
tun-error-tun_unclear = TUN サービスがこれを実行したかどうか不明です。その状態を確認してください
tun-error-tun_not_allowed = TUN サービスはこれを許可していません
tun-error-tun_busy = TUN サービスへのリクエストが多すぎます。数秒後にもう一度お試しください
tun-error-tun_failed = TUN サービスがエラーを報告しました
tun-error-tun_bad_request = TUN サービスがリクエストを受け付けませんでした
tun-error-tun_protocol_mismatch = TUN サービスのバージョンが異なります。サービスと TailSocks を更新してください
tun-error-tun_not_owner = これを実行できるのは TUN の所有者のみです
tun-error-tun_not_running = 何も変更されていません：TUN は動作していません

# The settings
tun-protection-title = 保護
tun-protection = { $os ->
        [linux] キルスイッチ（未テスト）
        [macos] 部分的な保護（未テスト）
       *[other] ブロック（未テスト）
    }
tun-protection-hint = { $os ->
        [linux] エグジットノードが選択されている場合、またはそれが不明な場合、サービスはブロックを設定します。トンネルと制限事項に挙げられたもの以外は通さない設計です。既定ではオフ。
        [macos] エグジットノードが選択されている場合、またはそれが不明な場合、サービスは pf ルールを追加します。保護は部分的です：コンピューターの起動時には存在せず、別のプログラムが解除できます。以下の制限事項をお読みください。既定ではオフ。
       *[other] エグジットノードが選択されている場合、またはそれが不明な場合、サービスはブロックを設定します。トンネルと制限事項に挙げられたもの以外は通さない設計です。既定ではオフ。
    }
tun-failure = TUN が動作しない場合
tun-failure-block = ブロック。TUN が動作するか直接アクセスを許可するまでインターネットに接続できません
tun-failure-direct = 直接アクセスを許可。TUN の動作中もブロックのルールはありません
tun-failure-other = このバージョンが認識しない選択：{ $value }
tun-routes = ルートがない間、tailscaled の直接接続を許可する
tun-routes-hint = オフの方が安全です。DNS over HTTPS など、トンネルを通るべき tailscaled 自身の接続が対象です。システムにそのルートが設定されるまで、それらは拒否されます。この設定をオンにすると、エグジットノードを迂回して直接送信されます。
tun-lookup = 最後の手段として、現在のネットワークの DNS にコントロールサーバーを問い合わせる
tun-lookup-hint = オフの方がプライバシーを守れます。名前で指定した独自のコントロールサーバー向けです。ブロックが有効で他にサーバーを見つける手段がない場合、現在のネットワークの DNS（ルーターなど）にその名前だけを、10 分に最大 1 回問い合わせます。その DNS サーバーと、そこで平文の DNS を見られる人にその名前が知られます。記憶済みのキーを持つサーバーのみが使われます。
tun-lan = { $os ->
        [windows] ブロックは常にローカルネットワークを遮断します。エグジットノード使用中のローカルネットワークアクセスの設定は、これを変更しません。
       *[other] ブロックがローカルネットワークを通すかどうかは、エグジットノード使用時のローカルネットワークアクセスに関する tailscaled の設定によります。その DNS は常に遮断されます。
    }
tun-restarts = 変更すると TUN が再起動し、TUN 経由の接続が切断されることがあります。
tun-not-owner = TUN をオンにしたり設定を変更できるのは所有者のみで、状態が判明している間に限られます。

# Who can connect to this computer
tun-reachable = このコンピューター上のプログラムは、ルールに従って、Tailscale ネットワーク内のデバイスから到達可能になることがあります。プロキシモードのポート保護はここでは機能しません。

# The questions
tun-consequences = このコンピューターの全ユーザーのプログラムが直接接続できるようになります。サイトにはあなたの実際のアドレスが見え、プロバイダーにはサイト名と接続先が見えます。サービスが後始末できない場合、直接アクセスがそれでも機能しないことがあります。
tun-ask-on = コンピューター全体で TUN をオンにしますか？
tun-ask-on-text = TUN は試験的な機能で、仮想マシンでしかテストされていないため、頼らないでください。TUN は全ユーザーのネットワークを変更します。再起動後も、サービスが起動すれば再びオンになります。ブロックには以下の制限事項があります。
tun-ask-disconnect = TUN を切断しますか？
tun-ask-disconnect-text = TUN はオンのままですが、そのネットワークは終了します。ブロックが有効な場合、インターネットに接続できません。ブロックがない場合は次のようになります：
tun-ask-no-exit = エグジットノードなしで続けますか？
tun-ask-no-exit-text = TUN はネットワークへの接続を維持しますが、インターネットはそこを経由しません。ブロックも解除されます。tailscaled がエグジットノードを失っていた場合、TUN をオフにするまでブロックは維持されます。
tun-ask-no-exit-confirm = エグジットノードなし
tun-ask-lan = ローカルネットワークを開放しますか？
tun-ask-lan-text = { $os ->
        [windows] ブロックがないとき、プログラムはエグジットノード使用中でもローカルネットワークに接続できます。そのデバイスやルーターに、このコンピューターの接続が見えるようになります。ブロックは常にローカルネットワークを遮断します。
       *[other] ブロックが有効な間も、プログラムはエグジットノード使用中にローカルネットワークに接続できます。そのデバイスやルーターに、このコンピューターの接続が見えるようになります。ブロックが有効な間、その DNS は遮断されたままです。
    }
tun-ask-lan-confirm = 開放
tun-ask-logout = TUN からログアウトしますか？
tun-ask-logout-text = このコンピューター上の TUN のログイン情報が、設定とエグジットノードの選択とともに削除されます。その選択がなくなるため、コントロールサーバーが応答しなくてもブロックは解除されます。tailscaled がエグジットノードを失っていた場合、TUN をオフにするまでブロックは維持されます。
tun-ask-off = TUN をオフにして直接アクセスを許可しますか？
tun-ask-off-text = TUN はオフになり、再起動後もオフのままです。ブロックは解除されます。その設定は次回のために残ります。
tun-ask-off-confirm = オフにして許可
tun-ask-unprotect = ブロックをオフにしますか？
tun-ask-unprotect-text = TUN が現在動作していない場合、直接アクセスがすぐに許可されます。動作している場合は、失敗するたびに直接アクセスが許可されます。
tun-ask-unprotect-confirm = オフにする
tun-ask-direct = TUN が動作しない場合に直接アクセスを許可しますか？
tun-ask-direct-text = TUN が動作していても、ブロックのルールはすぐに解除されます。TUN の障害後、プログラムは直接接続します。
tun-ask-direct-confirm = 直接アクセスを許可
tun-ask-routes = ルートがない間、tailscaled の直接接続を許可しますか？
tun-ask-routes-text = ルートがない間、tailscaled が問い合わせるサーバーにはあなたの実際のアドレスが見え、DNS over HTTPS の場合はプログラムが調べた名前も見えます。TUN は再起動され、TUN 経由の接続が切断されます。
tun-ask-lookup = 現在のネットワークの DNS にコントロールサーバーを問い合わせますか？
tun-ask-lookup-text = 現在のネットワークの DNS サーバーと、そこで平文の DNS を見られる人に、コントロールサーバーの名前とあなたの実際のアドレスが知られます。これが起こるのは、ブロックが有効な間に他にサーバーを見つける手段がない場合のみです。誤った応答では別のサーバーをあなたのものに見せかけることはできません。ただし、記憶された時点でそのキーがすでに誤っていた場合を除きます。
tun-ask-lookup-confirm = 問い合わせを許可
tun-cancel = キャンセル

# The limits of the block. The codes are in go/internal/tunservice/limits.go.
tun-limits = ブロックの制限事項
tun-limits-unknown = サービスが応答するまで、制限事項は不明です。
tun-limits-none = サービスは制限事項を挙げていません。制限がないという意味ではありません。
tun-other-limit = このバージョンが認識しない制限：{ $code }
tun-limit-not_at_boot = コンピューターの起動時、サービスがブロックを設定するまでトラフィックは直接送信されます。
tun-limit-boot_needs_unit = コンピューターの起動時は、別のユニットがブロックを設定します。それがオフか失敗した場合、サービスが起動するまでトラフィックは直接送信されます。
tun-limit-boot_not_known = コンピューター起動直後の数秒間、ブロックが機能するかどうか不明です。
tun-limit-other_programs_can_end_it = 管理者権限を持つ別のプログラムがブロックを解除できます。
tun-limit-noticed_late = ブロックが削除または変更されたことにサービスが気づくのは数秒後です。その間、トラフィックが直接送信される可能性があります。
tun-limit-gap_after_removal = ブロックが削除されると、復旧するまでトラフィックは直接送信されます。停止したサービスはブロックを戻しません。
tun-limit-root_with_our_group = ブロックは tailscaled だけでなく、TailSocks のグループを持つ root の任意のプログラムも通します。
tun-limit-root_with_our_mark = ブロックは、tailscaled と同じ方法で接続にマークを付ける root の任意のプログラムを通します。
tun-limit-tailscaled_without_route = ブロックは tailscaled のすべての接続を通します。トンネルを通るべき接続が、システムにそのルートがない間は迂回することがあります。
tun-limit-neighbour_discovery_anywhere = 任意のプログラムが、任意のアドレスに IPv6 近隣探索パケットを送信できます。
tun-limit-raw_frames = ブロックは、管理者のプログラムがネットワークカードに直接書き込むものを検知しません。
tun-limit-bridged_frames = ブロックは、ブリッジがルーティングなしで転送するもの（ブリッジ接続された仮想マシンのトラフィックなど）を検知しません。
tun-limit-virtual_machines_not_known = ブロックが仮想マシンやコンテナーを対象にしているかどうか不明です。
tun-limit-earlier_connections = ブロックの前に他のプログラムのルールで許可された接続は継続します。
tun-limit-lan_closed = エグジットノード使用中のローカルネットワークアクセスが許可されていても、ブロックはローカルネットワークを遮断します。
tun-limit-dns_ports_closed = トンネルの外では、tailscaled に対してもポート 53 と 853 が閉じられます。それらを使うサーバーやデバイスにはそこから到達できません。
tun-limit-control_by_name = トンネルが機能していない間、コントロールサーバーを名前で見つけられないことがあります。その場合、TUN は自動的に復旧しないことがあります。
tun-limit-lookup_exception = 現在のネットワークの DNS への問い合わせがオンの場合、問い合わせの実行中、ブロックはその DNS サーバーのポート 53 を開きます。当方になりすませる特権プログラムに対しても同様です。

# Beside the accounts
tun-more = その他
tun-details = 詳細
tun-accounts = TUN とプロキシアカウント
tun-accounts-login = TUN には独自の別個のログインがあります。以下のアカウントはどれも TUN に含まれず、キーのコピーも行われません。
tun-accounts-ports = プロキシアカウントは TUN と同時に動作します。そのアドレスとポートは変わらず、TUN 自体はプロキシポートを開きません。
tun-accounts-traffic = プロキシアカウントの接続は TUN とそのエグジットノードを経由し、ブロックが有効で TUN が動作していない間は停止する設計です。これはテストされていません。
tun-account = { $name }：SOCKS5 { $socks }、HTTP { $http }
tun-accounts-none = プロキシアカウントはありません。

# The commands
tun-admin = 管理者用コマンド
tun-admin-hint = { $os ->
        [windows] TailSocks はこれらを実行せず、追加の権限やパスワードも要求しません。管理者としてコマンドプロンプト（PowerShell ではなく cmd）を開き、順に入力してください。
       *[other] TailSocks はこれらを実行せず、パスワードも要求しません。ターミナルで順に入力してください。sudo がパスワードを求めます。
    }
tun-copy = コピー
tun-command-install = サービスをインストール
tun-command-install-hint = 管理者として一度だけ、TailSocks パッケージの「tun」フォルダー内で実行してください。Windows では、先に wintun.dll（amd64、wintun.net から）をそのフォルダーに置いてください。TailSocks がこれらのコマンドを自分で実行することはありません。
tun-command-take = このユーザーを TUN の所有者にする
tun-command-take-hint = TUN に別の所有者がいる場合、または設定を読み取れない場合、TUN はオフになりブロックも解除されます。新しい所有者は前の所有者のノードを引き継がず、設定は既定に戻ります。
tun-command-ssh_on = Tailscale SSH を許可
tun-command-ssh_on-hint = Tailscale SSH を使うと、TUN がログインしている tailnet を管理する人は、このコンピューターに任意のユーザー（root を含む）としてログインできます。その tailnet を選ぶのは TUN の所有者です。TUN が再起動することがあります。
tun-command-ssh_off = Tailscale SSH をオフにする
tun-command-ssh_off-hint = TUN が再起動することがあります。
tun-command-reset = サービスを停止し、TUN をオフにしてブロックを解除
tun-command-reset-hint = サービスが応答しない場合や所有者が不在の場合用です。その場合、トラフィックは直接送信されます。2 つ目のコマンドでサービスがまだ動作していると表示された場合は、待ってからもう一度実行してください。
tun-command-last_way = サービスのプログラムがない場合にブロックを解除
tun-command-last_way-hint = これは TailSocks のルールを削除するだけです。その後、トラフィックは直接送信されます。サービスが動作している場合は先に停止してください。そうしないと、再びブロックが設定されます。
tun-mac-leaks-title = macOS：既知の漏れがある部分的な保護
tun-mac-leaks = 漏れ：起動直後の数秒、pf を変更する他のプログラム、ルール削除後の数秒。
tun-mac-leaks-more = pf のルールは次の場合にトラフィックを止めません：コンピューターの起動直後の数秒間。別のプログラムが pf のメインルールを置き換えた、独自のルールを私たちのルールより前に置いた、またはネットワークインターフェースをスキップさせた場合（状態は「不明」になります）。ルールが削除された後、サービスが戻すまでの数秒間。tailscaled 自身は常に外に出られます。
tun-reveal = コマンドを表示
tun-confirming = システムの確認を待っています…

# TUN via hev
tun-hev-title = hev 経由の TUN
tun-hev-about = hev-socks5-tunnel がコンピューター全体の通信を 1 つのアカウントの SOCKS5 プロキシへ送ります。そのアカウントの tailscaled は管理者権限のない通常のプロキシのままで、TUN サービスが実行するのは hev だけです。名前はアカウントが解決します（MagicDNS も）。オンの間は、hev やプロキシが止まっても、tailscaled 自身以外はトンネルの外へ出しません。TUN のモードは一度に 1 つだけです。実機ではまだ試していません。{ $os ->
        [macos] macOS の既知の漏れ: 自分でネットワークインターフェースに結び付くあなたのプログラムと、ローカルネットワークへのあなたの接続は、トンネルの外を通ることがあります。
       *[other] {""}
    }
tun-hev-off = オフ
tun-hev-guard-unknown = hev 経由の TUN の保護がまだ残っているかわかりません。確実にするにはオフにしてください。
tun-hev-stopping = hev 経由の TUN をオフにしています
tun-hev-running = すべての通信が { $name }（ポート { $port }）を通ります
tun-hev-starting = hev 経由の TUN を起動しています
tun-hev-blocked = hev 経由の TUN が動いていません。再び動くかオフにするまで通信は遮断されます
tun-hev-turn-on = このアカウントでオンにする
tun-hev-turn-off = hev 経由の TUN をオフにする
tun-hev-lan = プログラムがローカルネットワークへ直接つながることを許可する
tun-hev-native-on = 先に TUN をオフにしてください。オンにできるモードは 1 つだけです。

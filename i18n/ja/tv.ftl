# Messages start with "tv-". They are about sending a login key to a TV.
tv-title = TV でサインイン
tv-line = 画面のコードを使ってログインキーを送信
tv-line-runs = キーを送信中、または TV が判断を待っています
tv-info = Android TV の TailSocks はサインイン用の QR コードを表示します。このコンピューターは、スマートフォンと同じように、暗号化したログインキーをそこへ送ります。TV 側で誰かが確認するまで、TV では何も変わりません。何かを送る前に、何が行われるかを正確に確認できます。

# The code
tv-code = コード
tv-code-info = QR コードにはこのテキストが含まれています。入力や貼り付けも可能です。有効期間は 10 分です。必ずご自身の TV の画面にあるコードだけを使ってください。コードを作った人がキーを受け取ります。
tv-check = コードを確認
tv-check-do = 確認
tv-code-other = TV のサインインコードではありません
tv-code-newer = このコードは新しいバージョンの TailSocks のものです。このコンピューターの TailSocks をアップデートしてください
tv-code-damaged = コードが破損しているか、ローカルネットワークにつながっていません。もう一度読み取ってください

# Where it leads
tv-found = TV
tv-id = セッション名
tv-id-info = TV はコードの横に同じ名前を表示します。異なる場合は、ご自身の TV のコードではないため、何も送らないでください。
tv-lan = ローカルネットワーク内
tv-way = 送信方法
tv-way-info = まず、このコンピューターはローカルネットワークを試します。TV がそこで応答しない場合は、リレーを使います。“ネットワークのみ” ではリレーを一切使いません。
tv-way-both = ネットワーク、リレー
tv-way-lan = ネットワークのみ
tv-relay = リレー
tv-relay-info = コードにはリレーの番号しか含まれていません。リレーの一覧は tailcat.dev にあります。リレーを調べると、このサイトにあなたの IP アドレスが知られます。サイトとリレーにはシステムのプロキシ経由で接続する場合がありますが、アカウントのプロキシ経由や、質問への回答を無視して接続することはありません。どのリレーもキーを読み取れません。TUN がオンの間は、リレーを使えません。
tv-relay-number = 番号 { $number }。名前を調べるには tailcat.dev に問い合わせます
tv-relay-lookup = 調べる
tv-looking-up = tailcat.dev にリレーを問い合わせています…

# The key
tv-key-group = キー
tv-key = ログインキー
tv-key-info = ネットワークの認証キー、または Headscale の事前認証キーを使ってください。1 日有効のワンタイムキーが最も安全です。“アカウント”、“管理コンソール”、“キー” で作成できます。キーは表示も保存もされません。送信後、入力欄は空になり、再試行するにはキーをもう一度入力する必要があります。TailSocks はキーを無効化できません。
tv-key-empty = ワンタイムキーが最も安全です
tv-key-known = ログインキーを入力済み
tv-key-other = 不明な種類のキーです。そのまま送信されます
tv-key-api = これは API トークンです。TV には認証キーが必要です
tv-key-bad = キーには半角英数字と記号のみが含まれ、スペースは含まれません
tv-key-long = キーとしては長すぎます
tv-server = コントロールサーバー
tv-server-line = 空欄なら TV 自身のサーバーのままです
tv-server-info = Headscale など、自分のサーバーのキーの場合のみ。TV は、誰かが確認する前にアドレスを表示します。このコンピューターはそこに接続しません。
tv-server-bad = アドレスは次のような形式です: https://example.com

# Sending
tv-send = キーを送信
tv-send-line = 先に確認があります
tv-send-incomplete = キーを入力し、サーバーを確認してください
tv-send-relay-first = 先にリレーを調べるか、“ネットワークのみ” を選んでください
tv-send-do = 送信…
tv-ask = TV { $id } にキーを送信しますか？
tv-ask-yes = キーを送信
tv-plan-receiver = キーは、このコードを作った相手に届きます。TailSocks は、それが誰の画面にあったものか確認できません。TV に同じセッション名 { $id } が表示されている場合のみ送信してください。
tv-plan-lan = ローカルネットワーク内: プロキシを使わず { $addresses } に直接送信します。
tv-plan-relay = リレー経由で、どのネットワークからでも: { $relays }。
tv-plan-relay-after = そこで応答がない場合は、リレー経由: { $relays }。
tv-plan-sees = リレーとコードを作った相手に、このコンピューターの IP アドレスが知られます。リレーはキーを読み取れません。TV とこのコンピューターが直接接続し合う場合もあります。
tv-plan-insecure = TLS ではこのリレーが誰かを確認しません。キーは引き続き暗号化されます。
tv-plan-proxy = リレーにはシステムのプロキシ経由で接続する場合があります: { $proxy }。直接接続では使いません。
tv-plan-no-proxy = このコンピューターの環境には、リレー用のプロキシが設定されていません。Windows では、システムの自動プロキシ設定が使われる場合があります。
tv-plan-outside = この接続は、出口ノードが保護されていても、すべてのアカウントのプロキシとキルスイッチを経由しません。
tv-plan-protected = キルスイッチがオン、またはオンの可能性があります: { $names }。この接続は保護されません。
tv-plan-key-tailscale = 認証キー: 作成時に選んだ権限で、ネットワークにデバイスを追加します。再利用可能な場合、キーを手に入れた人は期限が切れるまでさらにデバイスを追加できます。TailSocks はその設定を把握していません。
tv-plan-key-client = OAuth クライアントのシークレット: デバイスの追加よりはるかに多くのことができ、期限がないことも多くあります。手に入れた人はそのすべての権限を使えます。ワンタイムの認証キーのほうがはるかに安全です。
tv-plan-key-headscale = Headscale のキー: ネットワークにデバイスを追加します。再利用可能な場合、キーを手に入れた人は期限が切れるまでさらにデバイスを追加できます。TailSocks はその設定を把握していません。
tv-plan-key-other = 不明な種類のキー: TailSocks は、それが何を許可するか判断できません。手に入れた人は、許可されるすべてのことができます。
tv-plan-server = TV にはコントロールサーバーも渡されます: { $server }。
tv-plan-no-server = TV は自身のコントロールサーバーのままです。
tv-plan-name = TV では、このコンピューターは { $name } と呼ばれます。
tv-plan-once = キーは一度だけ送信されます。TV 側で 3 分以内に誰かが確認する必要があります。TV が受け取った後は、ここで取り消せません。
tv-sending = キーを送信中…
tv-sending-lan = ローカルネットワークでキーを送信中…
tv-sending-relay = リレー経由でキーを送信中。30 秒ほどかかることがあります…
tv-stop = 停止
tv-offline = バックグラウンドプログラムとの接続が失われました。その後どうなったかは現在不明です。TV を確認してください

# The digits
tv-compare = 数字を TV の数字と比べ、TV 側で確認してください
tv-compare-never = TV が別の数字を表示している場合、他の誰かのキーを受け取っています。TV 側で拒否してください。
tv-awaiting = TV での判断を待っています…
tv-over-lan = { $address } に送信しました
tv-over-relay = リレー経由で送信しました
tv-stop-waiting = 待機を停止

# How it ended
tv-accepted = TV で承認されました
tv-refused = TV がキーを受け付けませんでした
tv-not-sent = キーは送信されませんでした
tv-unknown = キーが受け入れられたかは不明です
tv-unknown-do = TV がキーを持っている可能性があります。画面にキーについての確認が出たら、TV 側で拒否してください。
tv-unknown-revoke = 不明な場合は、ネットワークの管理コンソールでキーを無効化してください。
tv-changed = はいと答えた後にキルスイッチが変更されたため、TailSocks は送信を停止しました。
tv-again = 別のキーを送信
tv-end-confirmed = TV はキーを受け取り、サインイン中です。うまくいったかどうかは TV で確認できます。
tv-end-rejected = TV で誰かがキーを拒否しました。
tv-end-expired = TV で時間内に誰も確認しなかったため、TV はキーを削除しました。
tv-end-cancelled = 誰かが判断する前に TV がサインインを終了し、キーを削除しました。
tv-end-lost = TV はキーを受け取りましたが、判断の前に接続が終了しました。
tv-end-taken = TV はすでに別のデバイスからのキーを持っています。あなたのものでなければ、TV で拒否してください。
tv-end-unsupported = TV はこのキーを使えません。両方のデバイスの TailSocks をアップデートしてください。
tv-end-closed = このコードはもう使えません。使用済み、期限切れ、または閉じられました。TV で新しいコードを表示してください。
tv-end-unreachable = TV が応答しませんでした。コードがまだ画面にあること、両方のデバイスが接続されていることを確認してください。
tv-end-wrong-network = このコンピューターは、TV のどのネットワークにもありません。
tv-end-relay-unavailable = ローカルネットワークで TV に到達できず、リレーも使えませんでした。
tv-end-no-answer = 暗号化されたキーは送信されたか、送信が始まっていましたが、有効な応答がありませんでした。
tv-end-invalid-payload = このコードに対してキーを暗号化できません。TV で新しいコードを表示してください。
tv-end-stopped = 何かが送信される前に、あなたまたは TailSocks が停止しました。

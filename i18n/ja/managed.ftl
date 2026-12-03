# Managing this computer from a phone. "Tailnet" is the account's network.

managed-title = このコンピューターの管理
managed-line = ペアリング済みのデバイスから
managed-on = ペアリング済みデバイスにこのコンピューターの管理を許可
managed-on-hint = このアカウントの tailnet のデバイスのうち、コードでペアリングしたものが、ここでこのアカウントを管理できます。アカウントごとに、オンにするまではオフです。
managed-older = バックグラウンドプログラムが古すぎて対応していません
managed-from = { $count ->
    [one] { $count } 台のデバイスから管理できます
   *[other] { $count } 台のデバイスから管理できます
}

# States
managed-state-unknown = 不明
managed-state-off = オフ
managed-state-off-unsaved = オフですが、再起動後に戻る可能性があります
managed-state-unsaved = オフですが、ペアリングが保存されていません
managed-state-no-incoming = オンですが、受信接続がブロックされています
managed-state-open = tailnet に開放中: ポート 28115
managed-state-waiting = オン、アカウントの実行を待っています
managed-state-starting = オンにしています
managed-state-failed = オンですが、動作していません
managed-turning-on = 確認してオンにしています…
managed-needs-account = 先にアカウントを接続してください
managed-problem = 管理: 問題点
managed-unsaved = ペアリングが保存されていません
managed-unsaved-hint = 再試行されます。それまでの間、削除したデバイスが TailSocks の再起動後に再び入れる可能性があります。
managed-unreachable = どのデバイスも到達できません
managed-off = オフにする
managed-off-hint = オンにしている最中でも機能します。以前に記録できなかった場合は、再試行されます。
managed-off-button = オフにする

# The question before it is on
managed-on-question = ペアリング済みデバイスに “{ $name }” の管理を許可しますか？
managed-on-who = このアカウントの tailnet のルールが許可するすべてのデバイスが、このコンピューターのポート 28115 に到達できるようになります。ペアリングコードの表示中は、コードを試すこともできます。
managed-on-again = { $count ->
    [one] { $count } 台のデバイスが以前のペアリングのままです。すぐにこのコンピューターを再び管理できます。
   *[other] { $count } 台のデバイスが以前のペアリングのままです。すぐにこのコンピューターを再び管理できます。
}
managed-on-port = オンの間、tailnet はこのコンピューター上の他のプログラムにポート 28115 で到達できません。
managed-on-tun = これはプロキシモード専用です。TUN モードでは何もせず、何も開放しません。
managed-on-yes = オンにする
managed-unknown-rights = ペアリング済みデバイスにできることはまだ不明です。お待ちください。
managed-rights-owner = 自分のデバイスはオーナーになります。オーナーができること: { $all }。
managed-rights-guest = 他の人のデバイスとタグ付きのデバイスはゲストになります。ゲストができること: { $all }。
managed-can-status = このアカウントの状態、出口ノード、警告、このコンピューターの名前、システム、バージョンの確認
managed-can-unpair = 自分自身のペアリングの終了
managed-can-identify = ここに自分の名前を表示
managed-can-exit-nodes = このアカウントが使える出口ノードの確認
managed-can-exit-node-set = このアカウントの出口ノードの選択（通信がそのデバイス経由になります）
managed-can-exit-node-clear = キルスイッチが確実にオフの場合に限り、出口ノードをオフにする。その場合、このアカウントの通信は直接出ていきます
managed-can-settings = このアカウントの DNS、サブネット、ローカルネットワークの設定と、このコンピューターが tailnet に提供しているものの確認
managed-can-settings-accept-dns = tailnet の DNS のオン・オフ
managed-can-settings-accept-routes = 他のデバイスのサブネットのオン・オフ
managed-can-settings-exit-node-lan-access-off = 出口ノード使用時のローカルネットワークへのアクセスをオフにする
managed-can-settings-advertise-exit-node-off = このコンピューターを出口ノードとして提供するのをやめる
managed-can-settings-advertise-routes-off = サブネットの提供をやめる
managed-can-settings-full-control-off = フルコントロールをオフにする
managed-can-settings-advertise-exit-node = このコンピューターを出口ノードとして提供し、他のデバイスがそのインターネット接続を使えるようにする
managed-can-settings-advertise-routes = 任意のサブネットを提供し、他のデバイスがこのコンピューターのネットワーク内のデバイスに到達できるようにする
managed-can-action-reconnect-relays = リレーに再接続
managed-can-confirm = 自分の変更の確認
managed-changes-undone = デバイスを切断する可能性のある変更や、何かを開放する変更は、同じデバイスが確認しない限り 60 秒後に元に戻されます。ここで自分で変更したものは元に戻されません。キルスイッチがある場合、デバイスは別の出口ノードを選べますが、キルスイッチをオフにしたり、tailnet の DNS を変更したり、サブネットをオンにしたりはできません。バックグラウンドプログラムが動いていない間は、何も元に戻されません。
managed-rights-paired = これはすでにペアリング済みのデバイスにも適用されます。

# What they may do
managed-access = ペアリング済みデバイスにできること
managed-more = このバージョンにはさらにできることがあります
managed-more-line = ペアリング済みデバイスはまだ実行できません
managed-more-hint = アップデートだけでペアリング済みデバイスの権限が増えることはありません。新しい内容を確認して許可できます。
managed-more-button = 確認…
managed-agree-question = “{ $name }” のペアリング済みデバイスにさらに許可しますか？
managed-agree-yes = 許可する
managed-guests = ゲストは出口ノードを選べる
managed-guests-hint = ゲストとは、他の人のデバイスとタグ付きのデバイスです。オフにすると、ゲストの未確認の変更は元に戻されます。
managed-guests-question = ゲストに “{ $name }” の出口ノードの選択を許可しますか？
managed-guests-opens = ゲストは、このアカウントが使えるどの出口ノードにも、ゲスト自身のデバイスにも、このアカウントの通信を経由させられるようになります。そのデバイスは通信の行き先を見られ、暗号化されていないものを読み取り・変更できます。キルスイッチがオンでも有効です。
managed-guests-yes = ゲストに許可する
managed-full = オーナーにフルコントロール
managed-full-hint = オーナーは、このコンピューターとそのネットワークを出口ノードとして提供することもできます。オンにできるのはここだけです。ペアリング済みのオーナーはオフにできます。その場合、それを必要とした未確認の変更は元に戻されます。
managed-full-question = “{ $name }” のフルコントロールをオーナーに与えますか？
managed-full-opens = オーナーのデバイスは、他のデバイスにこのコンピューターのインターネット接続をそのアドレスで使わせたり、ローカルネットワーク内のデバイスに到達させたりできるようになります。tailnet が承認すると有効になり、それは自動で行われることもあります。盗まれたスマートフォンでも同じことができます。ゲストには追加の権限はありません。
managed-full-yes = フルコントロールを与える

# An open change
managed-change = デバイスからの変更
managed-change-open = まだ確認されていません
managed-change-hint = 同じデバイスが時間内に確認しない限り、元に戻されます。代わりに今決めることもできます。同じ設定を自分で変更した場合は、その変更が維持されます。古い値のほうが安全でない可能性がある場合は、自動では元に戻されず、あなたが判断します。
managed-change-left = あと { $seconds } 秒で元に戻ります
managed-change-undoing = 元に戻しています
managed-change-waits = アカウントが実行・接続されるまで待機します
managed-change-again = 再試行されます
managed-change-failed = 元に戻せませんでした
managed-change-failed-hint = そのため、当面はそのままです。そのまま維持するか、自分で設定を変更できます。
managed-change-undo = 今すぐ元に戻す
managed-change-keep = 維持する
managed-change-lost = 変更の記録が正しくありません
managed-change-lost-hint = デバイスの変更が元に戻されないか、すでに終わっているのに元に戻される可能性があります。出口ノードとその他の設定を確認してください。確認するまで、デバイスは何も変更できません。
managed-change-checked = 確認しました
managed-key-exit-node = 出口ノード
managed-key-accept-dns = tailnet の DNS
managed-key-accept-routes = 他のデバイスのサブネット
managed-key-exit-node-lan-access = 出口ノード使用時のローカルネットワーク
managed-key-advertise-exit-node = 出口ノードとして提供
managed-key-advertise-routes = 提供するサブネット
managed-key-full-control = フルコントロール
managed-action-reconnect-relays = リレーに再接続
managed-value-none = なし
managed-none-exit = 出口ノードなし
managed-value-on = オン
managed-value-off = オフ
managed-value-auto = 自動で選択

# Pairing
managed-pair = デバイスをペアリング
managed-pair-hint = もう一方のデバイスの TailSocks 用のコードを表示します。そちらでこのコンピューターを開き、コードを入力またはスキャンします。
managed-pair-button = コードを表示…
managed-pair-not-open = 先に開放する必要があります
managed-code-question = “{ $name }” のペアリングコードを表示しますか？
managed-code-who = 10 分間、tailnet のルールが許可するすべてのデバイスがコードを入力して試せます。誤ったコードが合計 5 回になると終了します。正しいコードを入力した最初のデバイスがペアリングされます。
managed-code-class = そのため、他の人には見せないでください。オーナーは削除するまでペアリングされたままで、ゲストは 24 時間です。コードはこのページを離れると無効になります。
managed-code-yes = コードを表示
managed-code-enter = もう一方のデバイスの TailSocks で入力またはスキャンしてください
managed-code-left = 残り { $time }
managed-code-wrong = { $name } が誤ったコードを入力しました。残り: { $count }
managed-code-hide = コードを終了
managed-code-no-qr = このコンピューターの名前が長すぎて QR コードにできません。数字を入力してください。
managed-last-code = 直近のコード
managed-ended-paired = ペアリング完了: { $name }（{ $class }）
managed-ended-locked = 誤ったコードが多すぎて終了しました。最後は { $name } から
managed-ended-expired = 時間切れです
managed-ended-other = 終了しましたが、理由は不明です

# Devices
managed-devices = ペアリング済みデバイス
managed-paired = ペアリング
managed-none = ペアリングされたデバイスはありません
managed-until-removed = 削除するまで
managed-left = { $count }{ $unit ->
    [minutes] 分間
    [hours] 時間
   *[days] 日間
}
managed-paired-at = ペアリング: { $ago }
managed-used-at = 最後のリクエスト: { $ago }
managed-remove = 削除

# What has happened
managed-seen = 確認しました
managed-journal = ジャーナル
managed-journal-all = すべて表示
managed-event-paired = ペアリングしました
managed-event-pair-failed = 誤ったコード
managed-event-pair-locked = 誤ったコードが多すぎてコードが終了しました
managed-event-unpaired = ペアリングを終了しました
managed-event-revoked = ここで削除されました
managed-event-revoked-all = すべてのペアリングがここで削除されました
managed-event-expired = 時間切れになりました
managed-event-reset = ペアリングが削除されました
managed-event-identify = ここに表示するよう求めています
managed-event-denied = 拒否しました
managed-event-exit-node = 選択しました
managed-event-setting = 変更しました
managed-event-action = 実行しました
managed-event-unsure = 成功していない可能性があります
managed-event-confirmed = 自分の変更を確認しました
managed-event-kept = その変更はここで維持されました
managed-event-taken = ここで変更されたため、その変更は元に戻されません
managed-event-gone = その変更はログインとともになくなりました
managed-event-reverted = その変更は元に戻されました
managed-event-not-reverted = その変更を元に戻せませんでした
managed-why-not-confirmed = 確認されませんでした
managed-why-restarted = バックグラウンドプログラムが再起動されました
managed-why-turned-off = オフにされたか、ログインが変わりました
managed-why-pairing-ended = ペアリングが終了しました
managed-why-right-ended = もうこれを実行できません
managed-why-undone-here = ここで元に戻されました
managed-why-other-value = デバイスが求めた値とは別の値が設定されました
managed-why-op-not-agreed = まだ許可されていません
managed-why-op-guest-exit-off = ゲストは出口ノードを選べません
managed-why-op-old-version = そのデバイスの TailSocks は変更を確認できません
managed-why-op-needs-full = フルコントロールがオフです
managed-why-setting-unknown = デバイスが変更できる設定ではありません
managed-why-setting-only-at-device = これはここでのみ可能です
managed-why-action-unknown = コンピューターはデバイスのためにこれを実行しません
managed-why-kill-switch = キルスイッチがオンか、状態が不明です
managed-why-wrong-token = キーが違います
managed-why-user-changed = 別の人のものになりました
managed-why-class-lost = もうオーナーのデバイスではありません
managed-why-op-never = これは絶対にできません
managed-why-op-not-allowed = これを実行する権限がありません
managed-why-unreadable = ファイルが破損していました
managed-why-not-writable = ファイルに書き込めません
managed-why-missing = ファイルがないため、管理はオフです
managed-why-another-node = このコンピューターが別のデバイスとしてサインインしました
managed-why-logged-out = アカウントがサインアウトされました

# End all
managed-end = リモート管理をすべて終了
managed-end-hint = 全アカウント対象: オフにし、すべての接続を終了し、コードとペアリングを削除します。保存できない場合でも機能しますが、その場合はエラーで知らされます。
managed-end-button = すべて終了…
managed-end-question = リモート管理をすべて終了しますか？
managed-end-all = 全アカウントで同時にオフになります。全アカウントのコードとペアリングが削除されます。
managed-end-again = このコンピューターを再び管理するには、オンにして、各デバイスを新たにペアリングする必要があります。
managed-end-yes = すべて終了

# In "What is reachable"
managed-fact = このコンピューターの管理
managed-fact-hint = オンの間、tailnet のルールが許可するデバイスはポート 28115 に到達できます。実行できるのはペアリング済みデバイスだけで、そのページに書かれていることに限られます。
managed-port = 管理がオンの間、ポート 28115 を閉じる
managed-port-hint = オフにすると、このポートには通常の tailnet のアクセス規則が適用されます。管理が止まると、このコンピューターの別のユーザーがペアリング済みデバイスのトークンを受け取れる可能性があります。

# ゲストへの一時的な所有者権限 (F115)
managed-can-elevate-request = 一時的な所有者の権限を求める。決めるのはあなたで、本人であることはシステムが確認します
managed-elevate = 所有者権限のリクエスト
managed-elevate-for = { $count }{ $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}間の所有者権限を求めています
managed-elevate-until-pairing = ペアリングが終わるまでの所有者権限を求めています（最長24時間）
managed-elevate-hint = 権限が続く間、このデバイスは所有者にできることができますが、所有者に許可した範囲を超えることはありません。システムが確認を求めます（Touch ID、Windows Hello、またはこのコンピューターのパスワード）。権限は、時間切れ、あなたが終了したとき、ペアリングが終わったとき、TailSocks を再起動したときに自動で終わります。
managed-elevate-allow = 許可…
managed-elevate-refuse = 拒否
managed-elevated = 一時的な所有者権限
managed-elevated-left = 残り { $count }{ $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}
managed-elevated-end = 今すぐ終了
managed-event-elevate-asked = 所有者権限を求めています
managed-event-elevated = 所有者権限を得ました
managed-event-elevate-refused = 所有者権限の要求を拒否しました
managed-event-elevate-ended = 所有者権限が終了しました
managed-why-time = 時間切れ
managed-why-user = あなたが決めました
managed-why-pairing = ペアリングが終了しました
managed-why-off = 管理がオフになりました
managed-why-cancelled = 確認がキャンセルされました
managed-why-failed = システムが本人確認をしませんでした
managed-reason-protected = キルスイッチがオンまたは不明のため、元に戻すと exit node を迂回する可能性があります。
managed-reason-exit_changed = exit node が変わった可能性があります。変更を保持するか、設定を自分で選んでください。
managed-reason-around_changed = 以前の exit node 使用時からローカルネットワーク、サブネット、DNS が変わった可能性があります。変更を保持するか、exit node を自分で選んでください。
managed-reason-protection_changed = キルスイッチの設定が変わり、以前の値の保護が弱くなる可能性があります。変更を保持するか、自分で設定してください。
managed-reason-incoming = 以前は受信が遮断されていた提供先が、今は到達可能になる可能性があります。変更を保持するか、提供内容を自分で選んでください。
managed-reason-connector = 以前と同じ app connector か不明です。提供中のアドレスを確認して変更を保持してください。
managed-reason-still_offered = デバイスが追加したアドレスがまだ提供されています。確認して変更を保持してください。
managed-reason-not_asked = 設定は以前の値でも要求された値でもなく、設定者も不明です。確認して変更を保持してください。
managed-reason-other_id = 同じデバイスでログインしているか不明です。変更を保持するか、設定を自分で選んでください。
managed-reason-not_known = デバイスの識別情報はまだ不明です。アカウントの接続後に変更を元に戻します。
managed-reason-other_profile = 別のプロファイルを使用中です。元のプロファイルに戻ると変更を元に戻します。
managed-reason-gone = ログインがなくなったため、元に戻すものはありません。
managed-reason-unchecked = 元に戻す処理の書き込み中でしたが、変更内容と対象ログインを確認できません。設定を確認してください。
managed-reason-whose = 以前の値が設定されていますが、誰が設定したか不明です。何も変更していません。
managed-reason-whose_ip = 以前の exit node は IP で選択されており、現在の ID と同じか不明です。確認してください。
managed-reason-keep_unknown = 元に戻す処理の書き込み後、現在の値を確認できません。それでも終了するには、もう一度「保持」を選んでください。
managed-reason-keep_value = 現在の値はデバイスが要求した値ではありません。下の値を確認し、保持するにはもう一度「保持」を選んでください。

# Messages start with "routes-".
routes-title = ルーティングの確認
routes-line = 通信とDNSが実際に向かう先
routes-hint = システム自身が報告するルート、DNS、プロキシの情報を、読み取り専用のコマンドで確認します。何も変更せず、何も送信せず、特別な権限も不要です。読み取れなかった項目は「不明」と表示し、問題なしとは表示しません。
routes-copy = テキストとしてコピー
routes-copy-hint = レポート用に、この内容をすべてテキストでコピーします。公開アドレスや名前などの個人情報は伏せられます。共有する前に内容を確認してください。
routes-copy-button = コピー

routes-verdicts = 概要
routes-verdict-hint = 下の事実から判断しています。
routes-v-all-tun = すべての通信がTailscaleのインターフェース({ $subject })を通ります
routes-v-part-tun = 通信の一部だけがTailscaleのインターフェース({ $subject })を通ります
routes-v-tailnet-only = Tailscaleを通るのはテイルネットのアドレスだけです({ $subject })
routes-v-proxy-only = プロキシを使うアプリだけがTailscaleを通ります
routes-v-other-vpn = 別のVPNがデフォルトルートを持っています({ $subject })
routes-v-no-route = このコンピュータにはインターネットへのルートがありません
routes-v-routes-unknown = 通信の向かう先は不明です
routes-v-dns-leak = すべての通信がTailscaleを通る間も、DNSが { $subject } に漏れる可能性があります
routes-v-dns-tailnet = すべてのDNSサーバーにTailscale経由で到達します
routes-v-dns-system = DNSはネットワークのサーバーに向かいます({ $subject })
routes-v-dns-unknown = DNSの向かう先は不明です
routes-v-new = 不明: { $code }

routes-ways = ルート
routes-ways-hint = 各アドレスに対するインターフェースとゲートウェイは、システムが自身のテーブルとルールで選びます。これらのアドレスには何も送信しません。「Tailscale」はインターフェースにTailscaleのアドレスがあることを示します。「別のVPNのようです」は、2点間をつなぐ、またはVPNらしい名前のインターフェースです。Ethernetを装うVPNは検出できません。
routes-default = デフォルトルート、{ $family }
routes-public = インターネット、{ $family }
routes-range = テイルネットのアドレス { $range }
routes-peer = テイルネットのデバイス { $address }
routes-magicdns = MagicDNS 100.100.100.100
routes-resolver = DNSサーバー { $address }
routes-none = ルートなし
routes-via = 経由: { $gateway }
routes-mark-tailscale = Tailscale
routes-mark-vpn = 別のVPNのようです
routes-mark-scoped = インターフェースを指定するアプリのみ

routes-dns = DNS
routes-dns-hint = システムが名前を問い合わせるサーバーを、システムの順に表示します。同時に問い合わせることもあり、アプリが独自のDNSを使うこともあります。
routes-dns-all = すべての名前用のサーバー
routes-resolver-n = サーバー { $n }
routes-magic = MagicDNS
routes-magic-hint = 100.100.100.100がシステムのサーバーに含まれているかどうかです。
routes-magic-default = すべての名前に使用
routes-magic-split = 一部の名前のみに使用
routes-magic-no = 使用しない
routes-search = 検索ドメイン
routes-rules = ドメイン別のDNS
routes-rules-hint = スプリットDNSまたはNRPTルール: このドメインの名前はこれらのサーバーに送られます。

routes-proxy = プロキシ
routes-proxy-hint = システムまたはこのプログラムの環境が指定するプロキシです。アプリが使うかどうかは別です。パスワードは伏せられます。
routes-proxy-none = プロキシは設定されていません
routes-rule = ルートテーブルのルール
routes-rule-hint = wg-quickなどが追加する、ルートテーブルを選ぶLinuxのルールです。標準の3つは除いています。

routes-read = 情報の取得元
routes-read-title = システムのコマンド
routes-read-ok = { $count } 件すべて読み取れました
routes-read-bad = 読み取れなかった取得元: { $count } 件
routes-read-hint = 読み取れなかった分、上の情報は不完全です。

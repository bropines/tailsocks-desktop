# Messages start with "live-".
live-title = ライブ状態
live-line = アカウントが今していること
live-hint = このページを開いている間、数秒ごとに更新されます
live-about = 「セットアップ」は、アカウントのプロキシがそのポートで待ち受けているかどうかを示し、ログにはそのエラーがあります。レポートにも同じ数値がありますが、リレー名はありません。

live-runs = 希望と実際
live-on = 希望どおり動作中
live-starting = 希望どおり起動中
live-not-on = 動作させたいのに、動作していません
live-off = 希望どおりオフ
live-not-off = オフにしましたが、確実ではありません

live-state = tailscaled の状態
live-no-process = 動作していません
live-no-warnings = なし

live-relay = 独自のリレー
live-relay-hint = 直接の経路ができるまで、他のデバイスはこのリレーを通じてこのデバイスに到達します。tailscaled がそれに接続できない場合は、警告が出ます。
live-no-relay = 選択なし
live-not-connected = 未接続

live-ways = デバイスへの経路
live-direct = 直接：{ $count }
live-relayed = リレー経由：{ $count }
live-peer-relay = 別のデバイス経由：{ $count }
live-way-unknown = 経路不明：{ $count }
live-quiet = 最近何も送信されていません

live-traffic = トラフィック
live-traffic-hint = このアカウントの tailscaled と、現在把握しているデバイスとの間のものです。数値は、再起動後などに小さくなることがあります。
live-bytes = 受信 { $rx }、送信 { $tx }

<p align="center">
  <img src="icon/curated-wordmark.png" alt="Curated" width="520" />
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · 日本語
</p>

# Curated

Curated は、手元のメディアを整理して楽しむための個人用ライブラリです。動画フォルダーを登録すると、ポスターや出演者、タグから作品を探し、前回の続きから再生できます。お気に入りの場面を保存して、作品の詳細ページで見返すこともできます。作品の索引と視聴履歴は自分のパソコンの Server が管理し、ブラウザーと Desktop アプリの両方から同じライブラリを利用できます。

[選択した項目を Agent にコピー](docs/guide.md#agent-selections)して、外部の MCP クライアントで番号を指定できます。

出演者の詳細から[個人タグと関連写真集](docs/guide.md#actor-tags-and-photo-links)を管理できます。

## ダウンロードと初期設定

用途に合うパッケージを [GitHub Releases](https://github.com/yepHiu/Curated/releases) からダウンロードしてください。Server と Desktop は個別に更新されます。各リリースに含まれるパッケージはリリースノートで確認できます。

| 用途 | インストールするもの |
| --- | --- |
| Windows x64 にライブラリを作り、ブラウザーで利用する | メディアファイルにアクセスできるパソコンに **Curated Server**（`Server-Setup`）をインストール |
| Windows x64 でデスクトッププレーヤーを使う | **Curated Desktop**（`Desktop-Setup`）をインストールし、同じパソコンまたは LAN 内の Server に接続 |
| Apple Silicon Mac でデスクトッププレーヤーを使う | **Curated Desktop** の `macos-arm64.dmg` をダウンロードし、既存の Server に接続。ネイティブ再生には macOS 15 以降が必要 |

最初に Server をインストールしたパソコンで `http://127.0.0.1:8081`（既定のアドレス）を開きます。「設定 → ライブラリ」で動画フォルダーを追加してスキャンすると、「すべての作品」に一覧が表示されます。別の端末から利用する場合は、LAN 接続を有効にして Server を再起動し、そのパソコンの LAN アドレスに接続してください。[Desktop の接続設定](docs/guide.md#desktop-server-connections) · [旧一体型からの移行](docs/guide.md#migrating-an-old-all-in-one-installation)

## 主な機能

- [メッセージセンター](docs/guide.md#message-center)で実行中の処理、要対応の項目、最近の結果を確認できます。
- **作品を探す・整理する**：出演者、タグ、お気に入りから作品を探せます。複数のパートに分かれた作品は一枚のポスターにまとまります。パートを選ぶと、そのパートの続きから再生できます。
- **再生する・場面を残す**：ブラウザーやデスクトッププレーヤーで続きから再生できます。静止画や GIF を保存すると、作品の詳細ページで見返せます。[キャプチャの使い方](docs/guide.md#curated-capture-and-inspection) [キャプチャ傾向](docs/guide.md#capture-insights)でよく撮影する作品を確認し、希望に応じて毎日のおすすめに反映できます。
- **AI で作品情報や字幕を整える**：AI サービスを設定すると、タグの整理、タイトルやあらすじの翻訳、日本語音声からの字幕生成ができます。既存の字幕のタイミングを保ったまま再翻訳することもできます。[モデルの設定と切り替え](docs/guide.md#ai-task-models) · [字幕の使い方](docs/guide.md#ai-subtitle-recognition-and-translation) · [タスクセンター](docs/guide.md#task-center)
- **漫画や写真集を読む**：「設定 → ライブラリ」で漫画・写真の各ベータ機能を個別に有効にできます。フォルダーを追加すると、作品ごとにページをめくって閲覧できます。[漫画・写真ライブラリ](docs/guide.md#comic-and-photo-library-beta)

## ソースから起動する

Node.js 24、pnpm 11、Go 1.25.4 以降を用意します。リポジトリのルートで `.env.example` を `.env` にコピーし、`VITE_USE_WEB_API=true` のままにします。

一つ目のターミナルで Server を起動します。開発時の既定のアドレスは `127.0.0.1:8080` です。

```sh
cd backend
go run ./cmd/curated
```

二つ目のターミナルでリポジトリのルートを開き、Web 画面を起動します。

```sh
pnpm install
pnpm dev
```

ターミナルに表示されたアドレス（通常は `http://localhost:5173`）を開きます。サンプルデータで画面を試す場合は、Server の起動を省略できます。`.env` で `VITE_USE_WEB_API=false` に設定し、`pnpm dev` を起動または再起動してください。

## ドキュメントとライセンス

[利用ガイド](docs/guide.md) · [ライブラリの更新](docs/guide.md#library-refresh-and-daily-recommendations) · [HTTP API](API.md) · [Desktop の開発とホットリロード](docs/guide.md#desktop-test-runs-with-prebuilt-pages) · [ビルドとテスト](docs/ops/2026-04-08-agent-build-and-test.md)

Copyright © 2026 yepHiu and Curated contributors. Curated のライセンスは [GPL-3.0-only](LICENSE) です。サードパーティーのコンポーネントにはそれぞれのライセンスが適用されます。

開発に参加したモデルは Composer 2.5、DeepSeek V4、GPT 5.5、GPT 5.6 Terra sol、Grok 4.6、GPT-6 です。

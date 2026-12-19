# Datastore Console — PLAN

## 1. 方針

`SPEC.md` を基準として、Firestore の Datastore モードのエミュレータ専用の管理コンソールを実装する。本書は実装計画案であり、レビュー後にコミットしてから実装を開始する。仕様変更が必要な場合は、先に合意のうえ `SPEC.md` と必要に応じて本書を更新・コミットする。

## 2. ディレクトリ構成

```text
.
├── .github/workflows/release.yaml
├── AGENTS.md
├── README.md
├── Makefile
├── Dockerfile
├── compose.yaml
├── .env.example
├── .gitignore
├── .dockerignore
├── docs/
│   ├── SPEC.md
│   └── PLAN.md
├── openapi/
│   ├── openapi.yaml
│   └── oapi-codegen.yaml
├── backend/
│   ├── go.mod
│   ├── go.sum
│   ├── cmd/datastore-console/main.go
│   ├── config/
│   ├── datastore/
│   ├── api/
│   │   ├── openapi.gen.go
│   │   └── server.go
│   └── web/
│       └── dist/     # embed 用成果物（Git 管理外）
└── frontend/
    ├── package.json
    ├── package-lock.json
    ├── index.html
    ├── tsconfig.json
    ├── vite.config.ts
    ├── src/
    │   ├── api/
    │   │   ├── openapi.gen.ts
    │   │   └── client.ts
    │   ├── components/
    │   ├── App.tsx
    │   ├── main.tsx
    │   └── styles.css
    └── dist/         # ビルド成果物（Git 管理外）
``` 

Go のモジュールは `backend/` に置く。`internal/`、`pkg/`、独立した Service / Repository 層は設けない。`cmd/datastore-console` は起動と依存関係の組み立て、`config` は設定、`datastore` はデータ操作、`api` は HTTP ハンドラ、`web` は静的ファイル配信を担当する。テストは対象パッケージに配置する。

Go 標準の `net/http` と `embed` を使用する。フロントエンドは React + TypeScript + Vite とし、ルーターや大規模な状態管理ライブラリは導入しない。必要な依存関係は実装開始時に互換性を確認して固定し、ロックファイルをコミットする。

## 3. 起動・接続

- `DATASTORE_EMULATOR_HOST`、`DATASTORE_PROJECT_ID` を必須とする。空の場合はクライアントを作成せず起動を中止する。
- エミュレータ向けの認証なし接続を明示し、本番へのフォールバックを行わない。
- HTTP 待受設定として `HTTP_ADDR` を追加する案とする。直接起動時の既定値は `127.0.0.1:8080`、Docker 内では `0.0.0.0:8080` とする。Compose はコンソールとエミュレータのホスト側公開ポートを変更可能とし、公開先を 127.0.0.1 とする。Compose は `CONSOLE_PORT` を `COMPOSE_CONSOLE_PORT` としてコンソールに渡す。これは公開ポートの Host 検証に使用し、待受設定は変更しない。
- 接続状態は実際の Datastore API 呼び出しで確認する。接続失敗時は UI にエラーを表示し、再取得で復旧できるようにする。
- 正常終了時は HTTP サーバーと Datastore クライアントを閉じる。

### 3.1 Compose の公開ポート変更時の Host 検証

コンテナの待受ポート 8080 では `localhost` を許可しているが、公開ポートを変更すると `DEV_HTTP_ADDR` の IP との完全一致が必要になり、`localhost:8092` などが拒否される。

Phase 8 では Compose の公開先と Vite のプロキシ設定を区別し、Compose の公開ポートで設定済みの `127.0.0.1` に加えて `localhost` を許可する。直接起動と Vite の Host 検証、Origin 検証、ポートの公開範囲は維持する。README に両方の URL を記載する。

## 4. REST API

すべて `/api` 配下とし、JSON を使用する。Namespace のデフォルト値は空文字列で表現する。全件削除・一致削除の Namespace と Kind、複数 Key、変更内容は JSON body で渡す。それ以外の Namespace と Kind は URL のクエリパラメータで渡す。

| Method | Path | 用途 |
| --- | --- | --- |
| GET | `/api/status` | 接続状態とバージョン |
| GET | `/api/namespaces` | Namespace 一覧 |
| GET | `/api/kinds` | Kind 一覧 |
| GET | `/api/entities` | Entity 一覧 |
| GET | `/api/entity` | Entity 詳細 |
| PATCH | `/api/entity` | 既存 Property の値変更 |
| DELETE | `/api/entity` | 単一削除 |
| POST | `/api/entities/delete` | 選択削除 |
| POST | `/api/entities/delete-all` | 全件削除 |
| POST | `/api/entities/delete-matching` | 一致削除 |

- `namespace`、`kind`、`key`（単一操作）、`limit`、`cursor`、`sort`、`direction`、`filters` を対象 API に応じて受け取る。ページサイズは 25・50・100・200 のみ許可する。
- 一覧応答は `{entities, nextCursor, hasNext}`。Entity は `{key, keyPath, properties}`、Property は `{name, type, value, indexed, editable}` とする。`keyPath` は祖先を含む Kind・ID または名前の配列とする。
- PATCH は `{changes: [{name, value}]}` を受け取り、Key はクエリで指定する。選択削除は `{keys: [...]}` を受け取る。全件削除は `{namespace, kind}` を受け取り、両項目を必須とする。空文字列の Namespace はデフォルト Namespace とし、省略または null は 400 とする。削除成功時は 204（本文なし）を返す。
- エラーは `{error: {code, message}}` とし、入力不正・対象なし・エミュレータ障害などを区別する。HTTP ステータスも適切に設定する。
- API は同一オリジンで使用し、CORS を有効化しない。Host を待受設定に応じたローカルの公開先に制限し、Origin がある場合は同一オリジンであることを検証する。JSON 本文を受ける操作は Content-Type が application/json（パラメータ可）の場合のみ受理する。これらの検証に失敗した場合は 400 を返す。
- Key は可逆な不透明文字列（Go の Key.Encode/Decode を候補とする）で保持し、ID を JavaScript の number に変換しない。復号後に Namespace、Kind、完全な Key であることを検証する。祖先 Key を欠落させない。
- API の入力サイズ、リクエストタイムアウト、エラー変換はバックエンドで管理する。具体値は実機検証により決める。

### 4.1 OpenAPI とコード生成

- `openapi/openapi.yaml` を API 契約の正とし、OpenAPI 3.1 を維持する。
- `oapi-codegen` で Go の型と標準 HTTP サーバーのハンドラインターフェースを `backend/api/openapi.gen.go` に生成する。設定は `openapi/oapi-codegen.yaml` に置く。
- `openapi-typescript` で TypeScript の型を `frontend/src/api/openapi.gen.ts` に生成する。
- HTTP ハンドラと TypeScript API クライアントは手動実装する。生成コードは Git 管理し、直接編集しない。
- `make generate` で両方を再生成する。生成ツールのバージョンを固定し、OpenAPI 3.1 の対応状況、nullable、oneOf、任意 JSON 値の生成結果を Phase 0 で検証する。
- API の変更は先に OpenAPI 定義を更新し、仕様変更を伴う場合は SPEC・PLAN も更新してコミットした後に実装する。

## 5. Datastore 操作

### 5.1 Namespace・Kind

メタデータクエリ（`__namespace__`、`__kind__`）を利用する。デフォルト Namespace はデータがなくても選択できるようにする。内部メタデータ Kind は通常の削除対象にしない。Firestore エミュレータで取得結果を検証する。

### 5.2 一覧・ページネーション

- `datastore.PropertyList` を使用し、スキーマを固定しない。
- 初期ソートは Key 昇順。Property ソートは Datastore に委ね、失敗時はエラーを返す。
- 指定件数分を取得した直後の Cursor を保持し、追加の1件を確認して `hasNext` を判定する。追加確認分を次ページの Cursor に含めない。
- フロントエンドは各ページ開始時の Cursor を履歴として保持し、Previous / Next を実現する。
- 列はページ内の Property 名の和集合とし、Key の後は名前順とする。存在しない値と Null は区別する。
- ソート条件などの変更で Cursor 履歴・選択状態を初期化する。手動再取得および編集・削除後も先頭ページに戻る案とする。
- 最新の一覧取得成功時に縦スクロールをリセットする。失敗時は直前の成功ページと Cursor 履歴を保持し、200件表示を含め Chromium で検証する。
- 同時に外部更新があった場合の一覧のスナップショット整合性は保証しない。

- GET /api/entities の filters に JSON 配列を指定する。検索条件変更時も Cursor と選択を初期化する。一致削除は同じ条件とソートで Key-only クエリを構築し、全件削除と同じ分割処理を使う。

### 5.3 詳細・編集

| Datastore 型 | 初期実装の編集方法 |
| --- | --- |
| String | テキスト入力 |
| Integer | 10進文字列として入力し int64 の範囲を検証 |
| Double | 数値文字列として入力し有限値を検証 |
| Boolean | true / false 選択 |
| Timestamp | RFC3339 形式の入力、精度を維持 |
| Null / Blob / Key / GeoPoint 等 | 表示のみ |

Integer、Double、Timestamp などは API 上の文字列表現を使い、JavaScript の精度喪失を避ける。Blob は Base64、Key は祖先を含む表現、配列・埋め込み Entity は通常の JSON 配列・オブジェクトとして編集する。画面で数値の原文を保持し、元の型と照合して既存 API の型付き配列に戻す。既存の単純型の検証を再帰的に適用し、保存時は取得した構造と属性を再利用する。非有限 Double は表示のみとする。

保存時はバックエンドで既存 Entity を取得し、その Property 名・型・インデックス設定を基準に変更対象と値を検証する。変更対象外の値を保持し、Datastore の更新専用 Mutation（`Client.Mutate` と `datastore.NewUpdate`）で保存する。取得時または更新時に Entity が存在しなければ対象なしのエラーを返す。編集開始時からの変更検出や楽観的・悲観的排他制御は行わない。読み取りと更新を排他目的のトランザクションで囲まず、両操作の間に行われる外部更新との整合性は保証しない。

### 5.4 削除

- 単一削除・選択削除は Key を検証して実行する。選択削除は重複 Key を除く。
- 全件削除は Namespace・Kind を指定した Key-only クエリを使用し、画面のソート条件・Cursor に依存させない。
- 最大500件を取得して削除し、先頭から再取得する処理を繰り返す。空になれば完了とする。削除しながら Cursor を進める方式は採用しない。
- バッチは非トランザクションで実行する。長い Key によるリクエストサイズ超過も検証し、必要なら分割単位を縮小する。
- エラー発生時は処理を中断し、エラー内容を返す。アプリケーションによる自動リトライやロールバックは行わない。
- 削除中の外部からの追加・更新は排他しない。全件削除の実行中は外部書き込みを止めて利用することを README に記載する。無限実行を避けるためリクエストのキャンセル・タイムアウトを尊重する。

## 6. フロントエンド

英語のみの単一画面とし、ヘッダー、Namespace 選択、Kind 一覧、Entity テーブル、ページ操作、詳細モーダル、削除確認モーダルに分割する。

- API 呼び出しと UI 状態を分離する。古い取得結果が新しい Namespace・Kind の表示を上書きしないようにする。
- チェックボックス操作と行クリックを分離し、ページ内の全選択に対応する。複数ページ選択は行わない。
- 編集可能な型のみ入力欄を表示し、未変更の Property は送信しない。保存失敗時は入力内容を維持する。
- 全件削除の確認には Namespace と Kind を明示し、ユーザーの確認後に実行する。Kind 名の再入力や確認用トークンは設けない。選択削除の確認では対象件数を表示する。
- 更新・削除中は重複操作と対象切り替えを無効化する。削除の成否にかかわらず Kind と Entity 一覧を再取得する。失敗時のメッセージを保持し、部分削除後は残っている Entity を表示する。
- 空になった Kind が一覧から消えた場合は Kind の選択を解除し、右ペインを空状態にする。
- データなし、読み込み中、接続失敗、API エラーを区別する。
- HTML として Property 値を解釈せず、テキストとして描画する。

## 7. 実装順序

| Phase | 実装内容 | 完了条件 |
| --- | --- | --- |
| 0 | SPEC・PLAN・OpenAPI のレビュー、コミット、依存関係の確定とコード生成検証 | 計画合意、バージョン固定、両言語の生成確認、レビュー実行環境の検証 |
| 1 | Go 起動設定、接続、REST 基盤、テスト用エミュレータ | 必須設定検証、実機接続確認 |
| 2 | Namespace・Kind・Entity 一覧、Key・型表現、Cursor | 実機で一覧・ソート・前後ページ取得を確認 |
| 3 | React の基本画面、一覧操作 | ブラウザで Namespace・Kind・一覧操作が可能 |
| 4 | Entity 詳細・値編集 | 型・インデックス・未変更値を維持して保存可能 |
| 5 | 単一・選択・全件削除 | 対象範囲、分割削除、途中失敗を検証 |
| 6 | embed、Docker、README、全体テスト | Node.js 不要の単一バイナリ・Docker で動作確認 |
| 7 | ローカル開発用 Compose の設定と永続化 | 既定値での起動・登録、正常終了後の復元、プロジェクト分離、変更した公開ポートからの接続とコンソール操作、非永続化モードでの再起動時のデータ消失・既存保存データの保持・永続化モードへの復帰を実機で確認 |
| 8 | Compose の公開ポート変更時の Host 検証を修正 | 8080 と 8092 のそれぞれで、127.0.0.1 と localhost の両方から画面を開き、Refresh で API の成功を確認 |
| 9 | Entity 一覧の1行表示、左ペイン開閉、詳細・編集の拡大と操作ボタン固定、未変更時の Save をフロントエンドのみで実装 | Chromium で多数の Property、長い Key・名前・複数行の値、スクロール、左ペイン開閉時のアイコン・幅・ヘッダーの不変性・状態保持、編集・無変更保存・削除・ページ移動・ソートを確認し、開閉両状態の一覧と詳細を撮影 |
| 10 | 一覧取得中のスピナー、既存一覧の保持と操作制限、画面高に追従する一覧とページ操作の常時表示を実装 | 状態遷移をテストし、Chromium で遅延時の初期表示・切り替え・ページ操作・ソート・再取得、失敗時の復帰、複数サイズでのスクロールと余白を確認・撮影 |
| 11 | ビルド時のバージョン埋め込み、status API とヘッダー表示、README 更新 | タグ一致・不一致、開発、明示指定、単一バイナリ、Docker・Compose を検証し、Chromium でヘッダーを確認・撮影 |
| 11 追補 | Docker・Compose の直接ビルドでもタグを自動判定 | VERSION 未指定で注釈付きタグ・タグなし・Git 情報なしを確認し、明示指定の優先と実行時の API 応答を検証 |
| 12 | 詳細の × と Array・Embedded Entity の JSON 編集、両側の検証 | エミュレータと Chromium でネスト・精度・属性保持・不正入力・保存失敗・キャンセル・単純型を確認し撮影 |
| 13 | Array・Embedded Entity の表示と API 表現を分離し、値だけを編集 | エミュレータと Chromium で混在配列、ネスト、int64 両端、型・属性保持、不正入力、保存失敗、無変更保存と単純型を確認し撮影 |
| 14 | GitHub Actions と GHCR によるコンソール配布、Compose と README の更新 | ワークフロー、両 CPU のビルド・版表示、公開用とローカル用の設定、隔離環境での起動・永続化を検証。実公開と他ホストの動作確認は公開担当者が行う |
| 15 | Entity 一覧の左右キーで既存の Previous / Next を実行する。画面構成と API は変更しない | Chromium で前後移動、先頭・最終ページ、ダイアログ・入力・読み込み中の抑止、長押し、修飾キー、横スクロール、他のキーの標準動作、既存ボタンを確認 |
| 16 | ヘッダーに GitHub リンクを追加し、Phase 15 の左右キーによるページ移動を削除する | Chromium でアイコンの位置・サイズ・色、ツールチップ、新規タブ、左右キーの標準動作と Previous / Next を確認し、ヘッダーを撮影 |
| 17 | ヘッダーの GitHub アイコンとバージョンを左ペイン下部に移動し、同じ固定領域の右端に開閉ボタンを置く。展開時の左ペインの上・左右と右ペインの四辺の余白を 16px に統一する | Chromium で上下の余白、開閉前後の高さとボタンの上下位置、配置・配色、Kind 一覧スクロール時の固定、開閉、リンク、Entity 一覧の表示領域とスクロール時のページ操作の固定、既存操作を確認し、開閉両状態の画面全体を撮影 |
| 18 | 一覧下部に表示件数選択を移し、取得範囲の右に前後の Chevron を隣接させる。既存の Cursor 処理を維持する | Chromium で先頭・途中・末尾・0件、全表示件数、前後移動、Namespace・Kind・ソート変更、ボタン各状態、左ペイン開閉とスクロールを確認し、全体とページ操作部を撮影 |
| 19 | Entity 一覧の条件検索と Delete Matching | 型・比較・AND・ページ操作・削除範囲と拒否を専用エミュレータと Chromium で検証し、2サイズで撮影 |

各 Phase はテストを追加し、完了条件を満たしてからコミットする。実機未確認の項目は未確認と明記する。

### 7.1 ブランチ・レビュー運用

各 Phase はマージ済みの `main` から専用ブランチを作成する。ブランチ名の例は以下のとおり。

- `phase/0-initial-setup`
- `phase/1-backend-foundation`
- `phase/2-entity-query`
- `phase/3-frontend`
- `phase/4-entity-edit`
- `phase/5-entity-delete`
- `phase/6-build-and-release`
- `phase/7-compose-persistence`
- `phase/8-console-localhost`
- `phase/9-entity-ui`

Codex が実装・テスト・コミットを行い、Claude Code が `make review` で読み取り専用レビューを行う。Codex は妥当な指摘を修正し、再テスト・追加コミット・再レビューを行う。レビューは初回を含め最大3回とし、失敗した呼び出しも数える。未解決事項はユーザーに報告する。マージ・プッシュはユーザーのみが行い、次の Phase はユーザーの指示を待つ。Git 操作の詳細は AGENTS.md に従う。

Phase 0 では Claude CLI の実行環境と権限制限を確認し、レビュー用 Makefile ターゲットを整備する。レビュー対象はコミット済みの `main...HEAD` の差分および仕様文書とし、Claude のツールは無効化し、標準入力のみでレビューする。個人向けのローカル開発ツールとして必要な範囲を基準とする。差分は Codex 側で取得して標準入力で渡す。外部ツールやフック等による副作用を防げる設定を確認し、確認できない場合は自動レビューを実行せず相談する。初回の文書のみのレビューでは差分が空でも仕様文書を確認する。

Phase 2 レビューから Phase 5 への確認事項として、単一・選択・全件削除の対象から内部メタデータ Kind を除外し、削除対象に指定した場合の拒否をテストする。

Phase 3 レビューから Phase 6 への持ち越しとして、README の開発手順に Node.js の最低バージョンと、`make dev` が設定する `DEV_HTTP_ADDR` の用途・ループバック IP 制限を記載する。

Phase 4 レビューから Phase 6 への持ち越しとして、String の複数行入力欄で値を編集すると、CRLF や CR が LF に正規化されることを README の編集手順に記載する。

Phase 5 レビューから Phase 6 への持ち越しとして、全件削除に60秒のタイムアウトがあることと、タイムアウト後は再取得結果で残りを確認し、必要に応じて再実行できることを README に記載する。

## 8. テスト方針

- Go 単体テスト: 設定検証、Key 復号・対象検証、型変換、int64 境界値、入力検証、Cursor、削除の途中失敗。
- Phase 8 の HTTP テストでは、Compose の公開ポートを 8080 と 8092 に設定し、それぞれ `127.0.0.1` と `localhost` で Origin なし・同一オリジンの要求が成功することを確認する。両ホスト間で Host と Origin を取り違えた要求、外部ホスト、待受先にも公開先にも該当しないポートは 400 を期待する。既存の Vite プロキシの拒否テストも維持する。
- HTTP テスト: `httptest` を利用し、正常応答とエラー、対象外 Key、保存時点の型に適合しない編集の拒否、Host・Origin・Content-Type の検証、全件削除時の Namespace 省略と空文字列の区別を確認する。
- エミュレータ統合テスト: 専用のテストプロジェクト・Namespace を利用し、デフォルト Namespace、祖先 Key、名前 Key、数値 ID、異なる Property 構成、非インデックス値、配列・埋め込み Entity の保持を確認する。
- 一覧テスト: 0件、25/50/100/200件ちょうど、複数ページ、最終ページ、Property ソート、欠損 Property、非インデックス Property を確認する。
- 削除テスト: 1件、選択削除、500件超の全件削除、別 Namespace・Kind の保持、部分失敗、空 Kind の選択解除を確認する。失敗はテスト用の操作層で注入する。
- フロントエンド: 型チェック、ビルド、主要な状態遷移のテスト。ブラウザで編集・削除確認・エラー・ページ操作を確認する。
- 配布テスト: Docker のビルド、エミュレータとの Compose 接続、Go バイナリ直接起動。従来のエミュレータは任意の互換性確認とし、リリース条件にしない。

## 9. ビルド・配布

Phase 14 では `.github/workflows/release.yaml` で GITHUB_TOKEN と Buildx を使い、Go のクロスコンパイルで linux/amd64 と linux/arm64 をまとめて公開する。公開を直列化し、正式タグを数値順に比較して latest の巻き戻りを防ぐ。Compose の直接ビルドを廃止し、開発時は make docker と CONSOLE_IMAGE を使用する。

開発ホストには Go と Node.js がインストール済みであり、通常の開発・生成・テストはホスト上で行う。Vite の開発サーバーと Go API を起動し、Vite の `/api` プロキシで Go に接続する。プロキシはブラウザ向けの Host と Origin を保持し、開発時の API は設定したローカルの Vite 公開先を許可する。開発時は静的ファイルの embed を必須としない API 専用ビルド構成を用意し、配布用ビルドでは embed を有効にする（具体的なビルドタグ等は実装時に決定する）。

| コマンド | 内容 |
| --- | --- |
| `make generate` | OpenAPI から Go・TypeScript コード生成 |
| `make build` | フロントエンドのビルド、成果物のコピー、Go バイナリ生成 |
| `make dev` | Go API と Vite 開発サーバー起動 |
| `make test` | Go とフロントエンドのテスト・型チェック |
| `make docker` | Docker イメージのビルド |
| `make clean` | ビルド成果物の削除（Git 管理する生成コードは保持） |
| `make review` | Claude Code による読み取り専用レビュー（1回分） |

配布ビルドでは `frontend/dist/` の成果物を `backend/web/dist/` にコピーし、Go の `embed` で組み込む。Go のビルドは `backend/` を基準に行う。Docker はマルチステージビルドとし、Node.js による `npm ci` / フロントエンドビルド、成果物のコピー、Go ビルド、実行用イメージ作成を行う。実行用イメージおよびバイナリ直接起動には Go・Node.js を要求しない。

README には起動方法、環境変数、Docker Compose の接続例、直接起動、編集対応型、全件削除の注意、テスト実行手順を記載する。

Compose では `.env.example` を設定例として用意し、`.env` とエミュレータの保存データを Git 管理対象外とする。Firestore エミュレータのイメージはタグで指定する。ホストの保存先をバインドマウントし、プロジェクト ID ごとにエクスポート先を分離する。保存済みエクスポートがある場合に `--import-data` を追加し、`--export-on-exit` で正常終了時に保存する。終了シグナルを受けたらエミュレータの正常終了 API を呼び、書き出しを待つための終了猶予を設定する。既存エミュレータの保存データは自動移行しない。README にプロジェクト・ポートの切り替え、ホストからの接続、保存先、永続化モードの切り替え、強制終了時などの制限を記載する。

起動時に `DATASTORE_PERSISTENCE` を検証する。`true` のときに限り保存先を参照し、インポート・エクスポート用の引数を設定する。`false` のときは保存データにアクセスせず、インポート・エクスポート用の引数を渡さない。

## 10. レビュー時の確認事項

本書で具体化した API、編集対応型、初期ソート、再取得時の先頭ページへの移動、空 Kind の選択解除、HTTP 待受設定、同時編集時の扱いを確認する。ライブラリの具体的なバージョン、メタデータクエリの実機挙動、削除バッチのサイズ、タイムアウト値は未検証であり、実装初期に確認する。SPEC の範囲を超える変更が必要になった場合は実装前に相談する。

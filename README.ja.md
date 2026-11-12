<a name="readme-top"></a>

<p align="center">
  <a href="https://raftscope.onrender.com">
  <img src="./docs/img/RaftScope.png" alt="Raft Scope" width="200" />
  </a>
</p>


<div align="center">

**Raft が合意に達し、リーダーを失い、復旧するまでを観察しよう。**

[English](./README.md) · [简体中文](./README.zh-CN.md) · **日本語** · [公式サイト](https://raftscope.onrender.com) · [フィードバック](https://github.com/yydrowz3/0.4856/issues) · [API リファレンス](./demo/docs/api.md) · [デプロイ](./demo/docs/deployment.md)

</div>

<p align="center">
  <a href="https://raftscope.onrender.com">
  <img src="./docs/img/raftscope-banner.png" alt="raft scope" />
  </a>
</p>

<p align="center">

RaftScope は、この MIT 6.5840 分散システム演習リポジトリの実装をもとに構築した、Raft とキーバリュー操作の対話型コンソールです。リアルタイムのトポロジー、条件付き書き込み、複製ログ、イベントタイムラインを通じて、共有の 5 ノードクラスタを探索できます。管理者が実験を実行し、匿名の閲覧者は同じクラスタをリアルタイムで観察できます。

</p>


<p align="center">
  <a href="https://raftscope.onrender.com">
  <img alt="ライブデモのバッジ" src="https://img.shields.io/badge/Live Demo-Render-000000?logo=render" />
  </a>
</p>


<p align="center">
<img alt="Golang" src="https://img.shields.io/badge/-Go-00ADD8?style=flat-square&logo=go&logoColor=white" />
<img alt="React" src="https://img.shields.io/badge/-React-45b8d8?style=flat-square&logo=react&logoColor=white" />
<img alt="Gin" src="https://img.shields.io/badge/-Gin-008ECF?style=flat-square&logo=gin&logoColor=white" />
<img alt="TypeScript" src="https://img.shields.io/badge/-TypeScript-3178c6?style=flat-square&logo=typescript&logoColor=white" />
<img alt="TailwindCSS" src="https://img.shields.io/badge/-Tailwind CSS-06b6d4?style=flat-square&logo=tailwindcss&logoColor=white" />
<img alt="Node.js" src="https://img.shields.io/badge/-Node.js-5fa04e?style=flat-square&logo=node.js&logoColor=white" />
</p>

<p align="center">
<img alt="Vite" src="https://img.shields.io/badge/-Vite-646CFF?style=flat-square&logo=Vite&logoColor=white" />
<img alt="Oxc" src="https://img.shields.io/badge/-Oxc-00F7F1?style=flat-square&logo=oxc&logoColor=white" />
</p>


## ✨ 主な機能

- **リアルタイムのトポロジー：** ノードの役割、任期、接続状態、コミット済み・適用済みインデックスを確認し、ノードの停止やネットワーク接続の変更を行えます。
- **バージョン付き KV：** バージョンを検証してキーを作成・更新し、各操作が過半数によるコミットを経て状態マシンに適用されるまでを追跡できます。
- **ログとイベント：** 各レプリカのログ、スナップショットの境界、Server-Sent Events（SSE）で配信されるタイムラインを確認できます。
- **ガイド付き実験：** 実際のクラスタ実装で、選挙と複製、リーダーのフェイルオーバー、ネットワーク分断、スナップショットによる追従を試せます。
- **共有クラスタの観察：** 管理者セッションで操作し、別の閲覧用ウィンドウで結果を追跡できます。
- **表示設定：** 英語・簡体字中国語・日本語の切り替えに加え、ライト・ダーク・システム設定に従うテーマを選べます。

![アーキテクチャ](./docs/img/architecture.png)

## 👀 クイックスタート

Linux または WSL を使用し、Bash、GNU Make、Python 3.9+、Go **1.27.3**、Node.js **20.19.2**、pnpm **12.16.1** を用意してください。これらはデモのドキュメントで指定されているツールチェーンのバージョンです。演習用モジュールには独自の Go 設定があります。

リポジトリのルートで実行します。

```bash
cp -n demo/backend/.env.example demo/backend/.env
# demo/backend/.env を編集し、ADMIN_PASSWORD を設定します。
make -C demo dev
```

[http://localhost:5173](http://localhost:5173) を開き、設定したパスワードでログインしてください。このコマンドはロックファイルに従ってフロントエンドの依存関係をインストールし、バックエンドをビルドして、ポート `8080` で Go API を、ポート `5173` で Vite を起動します。Ctrl-C を押すと両方のサービスが停止します。管理者パスワードを設定しない場合もクラスタの閲覧は可能ですが、管理者操作は利用できません。

ブラウザテストのセットアップ、環境変数、パッケージ化して実行する方法、すべてのビルド・テストコマンドについては、[デモガイド](./demo/README.md)を参照してください。

## 🛠️ 仕組み

1 つの Go プロセスで、**独立した 5 つの Raft/RSM/KV ノード**を動作させます。各ノードは、それぞれの合意状態、状態マシン、インメモリストレージを保持します。キャンセル可能なインメモリ RPC ネットワークが接続状態やネットワーク分断を模擬し、3 ノードで過半数を構成します。

```text
管理者リクエスト → HTTP API → リーダー探索 → RSM / Raft
                                                ↓
                                       過半数によるコミット
                                                ↓
                                       KV 操作を順番に適用

ノードの状態とイベント → SSE → 接続中のすべてのコンソール
```

整合性を保証する Get と条件付き Put は、どちらも Raft ログを経由します。表示されるレプリカの状態には遅れが生じることがあり、ネットワーク分断中のノードの役割は各ノードのローカルな認識を反映します。ノード再起動のシミュレーションではノードのストレージを保持しますが、クラスタのリセットやプロセスの再起動ではクラスタのデータが消去されます。アプリケーション内のすべてのデータは閲覧者に公開されるため、デモ用のデータを使用してください。

デモのバックエンドは独立した Go モジュールです。Raft と RSM/KV のアルゴリズムは演習の実装をもとにしており、演習用の RPC やテスト基盤はインポートしていません。リクエストの流れ、スナップショット、ライフサイクルの詳細については、[アーキテクチャガイド](./demo/docs/architecture.md)を参照してください。

## 📁 リポジトリ構成

| パス | 内容 |
| --- | --- |
| [`demo/`](./demo/) | RaftScope のバックエンド、フロントエンド、スクリプト、詳細ドキュメント |
| [`src/`](./src/) | MIT 6.5840 の演習実装、補助ライブラリ、テスト |
| [`docs/`](./docs/) | 演習の手引き、Raft のノート、コミット規約、README 用の画像 |
| [`lectures/`](./lectures/) | 講義ノートと FAQ |

## ⌨️ 講義・演習について

演習のソースコードには、MapReduce（[`mr`](./src/mr/)）、バージョン付きキーバリューサーバーとロック（[`kvsrv1`](./src/kvsrv1/)）、Raft（[`raft1`](./src/raft1/)）、複製状態マシンと KV（[`kvraft1`](./src/kvraft1/)）、シャーディングされた KV（[`shardkv1`](./src/shardkv1/)）が含まれています。演習の手引きは [`docs/Lab1`](./docs/Lab1/) から [`docs/Lab5`](./docs/Lab5/) に配置されています。

演習用モジュールは Go `1.22` を宣言しています。Makefile のターゲットは `src/` を作業ディレクトリとして実行してください。例えば、リポジトリのルートから次のように実行できます。

```bash
make -C src raft1
make -C src kvraft1
```

これらのターゲットは対応する演習用デーモンをビルドし、競合検出器を有効にしてテストを実行します。競合検出テストには C コンパイラが必要です。演習のテストとデモのテストは、それぞれ別の Makefile と Go モジュールを使用します。

## 📚 ドキュメント

- [デモガイド](./demo/README.md)：セットアップ、実験、設定、検証コマンド。
- [アーキテクチャ](./demo/docs/architecture.md)：合意形成、スナップショット、可観測性、復旧。
- [HTTP・SSE API](./demo/docs/api.md)：権限、バージョン、制限、エラーの意味。
- [デプロイと運用](./demo/docs/deployment.md) / [分離デプロイ](./demo/docs/split-deployment.md)：同一オリジン・分離デプロイ、Render の手動設定と運用要件。
- [受け入れ検証の記録](./demo/docs/acceptance.md)：過去の検証結果と、記録に明記された制約。


実装の詳細ドキュメントの一部は、現在中国語のみで提供されています。

通常のバグは [GitHub Issues](https://github.com/yydrowz3/0.4856/issues) で報告してください。

脆弱性が疑われる場合は、[SECURITY.md](SECURITY.md) の手順に従い、非公開で報告してください。


## 🤝 コントリビューション

あらゆる形の貢献を歓迎します。コードの貢献に興味がある方は、GitHub の [Issues](https://github.com/yydrowz3/0.4856/issues) をご覧ください。

> \[!TIP]
>
> 私たちは、技術を軸に知識やアイデアを交換し、互いに刺激を受けながら協力して新たな価値を生み出せるフォーラムを目指しています。
>
> 改善へのご協力をお願いします。製品デザインへのフィードバックや、ユーザー体験についてのご意見を、ぜひ直接お寄せください。
>
> **主なメンテナー：** [@yydrowz3](https://github.com/yydrowz3)


## ❤️ スポンサー

どんな小さなご支援も大切です。一度きりの寄付も、私たちを支える星空の中で輝きます。流れ星のように、私たちの歩みに鮮やかな光を届けてくださり、ありがとうございます。私たちを信じてくださる皆さまの温かいご支援が、ひとつひとつの輝きとなって目標への道を照らしてくれます。

## 📄 ライセンス

本プロジェクトは `MIT License` のもとで公開されています。詳細は `LICENSE.md` を参照してください。

Copyright © 2026 [RaftScope](https://github.com/yydrowz3/0.4856).


<div align="right">

[![](https://img.shields.io/badge/-BACK_TO_TOP-151515?style=flat-square)](#readme-top)

</div>

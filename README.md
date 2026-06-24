# SRT Translator

基于 Wails、Go、React 和 TypeScript 的桌面字幕翻译工具。

## 功能

- 读取并解析 UTF-8 SRT 字幕
- 自定义 OpenAI 兼容 API 端点、API Key 和模型
- 自动生成字幕翻译提示词
- 每批 20 条翻译，校验模型返回的字幕编号
- 翻译前后对照并支持手工修改
- 导出纯译文或双语 SRT
- 无需先导出 SRT，直接将译文作为硬字幕压入 MP4
- API Key 仅保存在当前应用运行内存中
- 本地滚动日志，记录请求批次、错误及解析失败时的完整模型回复

端点既可以填写 API 根地址，例如 `https://api.openai.com/v1`，也可以填写完整的
`/chat/completions` 地址。

## 日志

点击应用右上角的“打开日志”可以查看日志文件。macOS 默认路径为：

```text
~/Library/Application Support/SRTTranslator/logs/app.log
```

日志不会记录 API Key。为便于复现解析问题，日志会完整记录解析失败时的模型回复，
其中可能包含对应批次的字幕内容。日志达到 5 MB 后会滚动为 `app.log.1`。

## 视频压制

“压入 MP4”功能需要系统已安装 FFmpeg。压制过程中视频会使用 H.264 重新编码，
音轨保持不变；临时字幕会在任务结束后自动删除。

## 开发

```bash
go run github.com/wailsapp/wails/v2/cmd/wails@v2.12.0 dev
```

## 测试

```bash
go test ./...
cd frontend && npm run build
```

## 构建

```bash
go run github.com/wailsapp/wails/v2/cmd/wails@v2.12.0 build
```

macOS 构建结果位于 `build/bin/SRTTranslator.app`。

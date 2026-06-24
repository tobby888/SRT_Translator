import {useEffect, useMemo, useState} from 'react';
import './App.css';
import {
    BurnSubtitlesIntoVideo,
    OpenLogFile,
    OpenSubtitle,
    PromptPreview,
    SaveSubtitle,
    TranslateSubtitles,
} from '../wailsjs/go/main/App';
import {main} from '../wailsjs/go/models';
import {EventsOff, EventsOn} from '../wailsjs/runtime/runtime';

type Config = {
    endpoint: string;
    apiKey: string;
    model: string;
    sourceLanguage: string;
    targetLanguage: string;
};

const defaults: Config = {
    endpoint: 'https://api.openai.com/v1',
    apiKey: '',
    model: 'gpt-4o-mini',
    sourceLanguage: '自动识别',
    targetLanguage: '简体中文',
};

function initialConfig(): Config {
    try {
        return {...defaults, ...JSON.parse(localStorage.getItem('translator-config') || '{}'), apiKey: ''};
    } catch {
        return defaults;
    }
}

const messageOf = (error: unknown) => error instanceof Error ? error.message : String(error);
const isWailsRuntime = () => Boolean((window as any).go?.main?.App && (window as any).runtime);

function App() {
    const [config, setConfig] = useState<Config>(initialConfig);
    const [document, setDocument] = useState<main.SubtitleDocument | null>(null);
    const [entries, setEntries] = useState<main.SubtitleEntry[]>([]);
    const [prompt, setPrompt] = useState('');
    const [busy, setBusy] = useState(false);
    const [burning, setBurning] = useState(false);
    const [progress, setProgress] = useState({done: 0, total: 0});
    const [bilingual, setBilingual] = useState(true);
    const [notice, setNotice] = useState<{kind: 'success' | 'error'; text: string} | null>(null);
    const translatedCount = useMemo(() => entries.filter((entry) => entry.translation?.trim()).length, [entries]);

    useEffect(() => {
        const {apiKey: _, ...safeConfig} = config;
        localStorage.setItem('translator-config', JSON.stringify(safeConfig));
        const timer = window.setTimeout(() => {
            if (isWailsRuntime()) {
                PromptPreview(config).then(setPrompt).catch(() => setPrompt(''));
            } else {
                setPrompt(`你是一名专业字幕译者。请将字幕从${config.sourceLanguage || '自动识别'}翻译为${config.targetLanguage || '简体中文'}。\n\n程序会要求模型使用带编号的边界格式返回译文。`);
            }
        }, 120);
        return () => window.clearTimeout(timer);
    }, [config]);

    useEffect(() => {
        if (!isWailsRuntime()) return;
        EventsOn('translation:progress', (value: {done: number; total: number}) => setProgress(value));
        return () => EventsOff('translation:progress');
    }, []);

    const updateConfig = (field: keyof Config, value: string) =>
        setConfig((current) => ({...current, [field]: value}));

    async function openFile() {
        setNotice(null);
        try {
            const selected = await OpenSubtitle();
            if (!selected.path) return;
            setDocument(selected);
            setEntries(selected.entries || []);
            setProgress({done: 0, total: selected.entries?.length || 0});
        } catch (error) {
            setNotice({kind: 'error', text: messageOf(error)});
        }
    }

    async function translate() {
        if (!document || busy) return;
        setBusy(true);
        setNotice(null);
        setProgress({done: 0, total: entries.length});
        try {
            const translated = await TranslateSubtitles(main.TranslationRequest.createFrom({config, entries}));
            setEntries(translated);
            setNotice({kind: 'success', text: `已完成 ${translated.length} 条字幕翻译。`});
        } catch (error) {
            setNotice({kind: 'error', text: messageOf(error)});
        } finally {
            setBusy(false);
        }
    }

    async function save() {
        if (!document || translatedCount === 0) return;
        setNotice(null);
        try {
            const path = await SaveSubtitle(main.SaveRequest.createFrom({
                sourcePath: document.path,
                entries,
                bilingual,
            }));
            if (path) setNotice({kind: 'success', text: `字幕已保存到 ${path}`});
        } catch (error) {
            setNotice({kind: 'error', text: messageOf(error)});
        }
    }

    async function burnIntoVideo() {
        if (translatedCount === 0 || busy || burning) return;
        setBurning(true);
        setNotice(null);
        try {
            const path = await BurnSubtitlesIntoVideo(main.BurnVideoRequest.createFrom({
                entries,
                bilingual,
            }));
            if (path) setNotice({kind: 'success', text: `字幕已压入视频：${path}`});
        } catch (error) {
            setNotice({kind: 'error', text: messageOf(error)});
        } finally {
            setBurning(false);
        }
    }

    async function openLog() {
        try {
            const path = await OpenLogFile();
            setNotice({kind: 'success', text: `已打开日志：${path}`});
        } catch (error) {
            setNotice({kind: 'error', text: messageOf(error)});
        }
    }

    function editTranslation(index: number, value: string) {
        setEntries((current) => current.map((entry, i) =>
            i === index ? main.SubtitleEntry.createFrom({...entry, translation: value}) : entry,
        ));
    }

    const percent = progress.total ? Math.round(progress.done / progress.total * 100) : 0;

    return (
        <div className="app-shell">
            <header className="topbar">
                <div className="brand-mark">文</div>
                <div>
                    <h1>SRT Translator</h1>
                    <p>让大模型只翻译文字，把时间轴稳稳留在原地。</p>
                </div>
                <div className="topbar-actions">
                    <button className="log-button" onClick={openLog} title="日志包含解析失败时的模型原始回复">
                        <LogIcon/> 打开日志
                    </button>
                    <div className="privacy-pill"><LockIcon/> Key 仅在本次运行中使用</div>
                </div>
            </header>

            <main className="workspace">
                <aside className="config-panel">
                    <SectionHeading step="1" title="连接模型" note="兼容 OpenAI Chat Completions 接口"/>
                    <Field label="API 端点" value={config.endpoint}
                           onChange={(value) => updateConfig('endpoint', value)}
                           placeholder="https://api.openai.com/v1"
                           hint="可填写 API 根地址或完整的 /chat/completions 地址"/>
                    <Field label="API Key" value={config.apiKey}
                           onChange={(value) => updateConfig('apiKey', value)}
                           placeholder="sk-..." type="password"/>
                    <Field label="模型" value={config.model}
                           onChange={(value) => updateConfig('model', value)}
                           placeholder="gpt-4o-mini"/>
                    <div className="language-row">
                        <Field label="源语言" value={config.sourceLanguage}
                               onChange={(value) => updateConfig('sourceLanguage', value)}/>
                        <span className="arrow">→</span>
                        <Field label="目标语言" value={config.targetLanguage}
                               onChange={(value) => updateConfig('targetLanguage', value)}/>
                    </div>
                    <details className="prompt-box">
                        <summary>查看程序生成的提示词</summary>
                        <pre>{prompt}</pre>
                    </details>
                </aside>

                <section className="content-panel">
                    <div className="content-header">
                        <SectionHeading step="2" title="导入与翻译" note="每批 20 条，自动保持编号和时间轴"/>
                        <button className="secondary-button" onClick={openFile} disabled={busy}>
                            <FolderIcon/> 选择 SRT
                        </button>
                    </div>

                    {!document ? (
                        <button className="empty-state" onClick={openFile}>
                            <div className="empty-icon"><SubtitleIcon/></div>
                            <strong>选择一个 SRT 字幕文件</strong>
                            <span>文件只在本机读取；仅字幕文本会发送给你配置的模型接口</span>
                        </button>
                    ) : (
                        <>
                            <div className="file-bar">
                                <div><FileIcon/><span><strong>{document.name}</strong>
                                    <small>{entries.length} 条字幕 · 已翻译 {translatedCount} 条</small></span></div>
                                <button className="text-button" onClick={openFile} disabled={busy}>更换文件</button>
                            </div>
                            {(busy || progress.done > 0) && (
                                <div className="progress-area">
                                    <div><span>{busy ? '正在翻译…' : '翻译进度'}</span>
                                        <strong>{progress.done} / {progress.total}</strong></div>
                                    <div className="progress-track"><span style={{width: `${percent}%`}}/></div>
                                </div>
                            )}
                            <div className="subtitle-list">
                                {entries.map((entry, index) => (
                                    <article className="subtitle-row" key={`${entry.index}-${index}`}>
                                        <div className="subtitle-meta">
                                            <strong>#{entry.index}</strong>
                                            <span>{entry.start} → {entry.end}</span>
                                        </div>
                                        <div className="subtitle-columns">
                                            <p>{entry.text}</p>
                                            <textarea value={entry.translation || ''}
                                                      onChange={(event) => editTranslation(index, event.target.value)}
                                                      placeholder="译文将在这里显示，也可以手动修改"
                                                      rows={Math.max(2, entry.text.split('\n').length)}/>
                                        </div>
                                    </article>
                                ))}
                            </div>
                        </>
                    )}

                    <div className="action-bar">
                        <button className="primary-button" onClick={translate}
                                disabled={!document || busy || burning || !config.endpoint || !config.model || !config.targetLanguage}>
                            {busy ? <Spinner/> : <SparkIcon/>}
                            {busy ? `翻译中 ${percent}%` : translatedCount ? '重新翻译' : '开始翻译'}
                        </button>
                        <label className="checkbox">
                            <input type="checkbox" checked={bilingual}
                                   onChange={(event) => setBilingual(event.target.checked)}/>
                            使用双语字幕
                        </label>
                        <button className="secondary-button save-button" onClick={save}
                                disabled={translatedCount === 0 || busy || burning}>
                            <DownloadIcon/> 导出 SRT
                        </button>
                        <button className="secondary-button video-button" onClick={burnIntoVideo}
                                disabled={translatedCount === 0 || busy || burning}>
                            {burning ? <DarkSpinner/> : <VideoIcon/>}
                            {burning ? '正在压制…' : '压入 MP4'}
                        </button>
                    </div>
                    {notice && <div className={`notice ${notice.kind}`}>{notice.text}</div>}
                </section>
            </main>
        </div>
    );
}

function SectionHeading({step, title, note}: {step: string; title: string; note: string}) {
    return <div className="section-heading"><span className="step-number">{step}</span>
        <div><h2>{title}</h2><p>{note}</p></div></div>;
}

function Field({label, value, onChange, placeholder, hint, type = 'text'}: {
    label: string; value: string; onChange: (value: string) => void;
    placeholder?: string; hint?: string; type?: string;
}) {
    return <label><span>{label}</span>
        <input type={type} value={value} placeholder={placeholder} autoComplete="off"
               onChange={(event) => onChange(event.target.value)}/>
        {hint && <small>{hint}</small>}</label>;
}

function LockIcon() { return <svg viewBox="0 0 24 24"><path d="M7 10V8a5 5 0 0 1 10 0v2M6 10h12v10H6z"/></svg>; }
function FolderIcon() { return <svg viewBox="0 0 24 24"><path d="M3 6h7l2 2h9v10H3z"/></svg>; }
function SubtitleIcon() { return <svg viewBox="0 0 24 24"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="M6 14h5m2 0h5M7 10h3m2 0h5"/></svg>; }
function FileIcon() { return <svg viewBox="0 0 24 24"><path d="M6 3h8l4 4v14H6z"/><path d="M14 3v5h5"/></svg>; }
function SparkIcon() { return <svg viewBox="0 0 24 24"><path d="m12 3 1.4 4.6L18 9l-4.6 1.4L12 15l-1.4-4.6L6 9l4.6-1.4zM19 15l.7 2.3L22 18l-2.3.7L19 21l-.7-2.3L16 18l2.3-.7z"/></svg>; }
function DownloadIcon() { return <svg viewBox="0 0 24 24"><path d="M12 3v12m-4-4 4 4 4-4M5 20h14"/></svg>; }
function VideoIcon() { return <svg viewBox="0 0 24 24"><rect x="3" y="5" width="14" height="14" rx="2"/><path d="m17 10 4-2v8l-4-2z"/></svg>; }
function LogIcon() { return <svg viewBox="0 0 24 24"><path d="M6 3h12v18H6zM9 8h6m-6 4h6m-6 4h4"/></svg>; }
function Spinner() { return <span className="spinner"/>; }
function DarkSpinner() { return <span className="spinner dark"/>; }

export default App;

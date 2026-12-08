import {
  createContext,
  memo,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type KeyboardEvent as ReactKeyboardEvent,
  type MouseEvent as ReactMouseEvent,
  type ReactNode
} from 'react';
import { request } from '../lib/api';

type IconName =
  | 'overview'
  | 'models'
  | 'organizations'
  | 'users'
  | 'audit'
  | 'search'
  | 'command'
  | 'sun'
  | 'moon'
  | 'chevronDown'
  | 'chevronRight'
  | 'panel'
  | 'bell'
  | 'plus'
  | 'filter'
  | 'download'
  | 'more'
  | 'close'
  | 'arrowUp'
  | 'arrowDown'
  | 'check'
  | 'warning'
  | 'refresh'
  | 'external'
  | 'lock'
  | 'activity'
  | 'spark'
  | 'clock'
  | 'server';

const iconPaths: Record<IconName, ReactNode> = {
  overview: <><rect x="3" y="3" width="7" height="7" rx="1" /><rect x="14" y="3" width="7" height="7" rx="1" /><rect x="3" y="14" width="7" height="7" rx="1" /><rect x="14" y="14" width="7" height="7" rx="1" /></>,
  models: <><path d="M12 3 3 7.5 12 12l9-4.5L12 3Z" /><path d="m3 12 9 4.5 9-4.5" /><path d="m3 16.5 9 4.5 9-4.5" /></>,
  organizations: <><rect x="3" y="3" width="7" height="6" rx="1" /><rect x="14" y="15" width="7" height="6" rx="1" /><rect x="3" y="15" width="7" height="6" rx="1" /><path d="M6.5 9v3.5h11V15M6.5 15v-2.5" /></>,
  users: <><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" /><circle cx="9" cy="7" r="4" /><path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75" /></>,
  audit: <><path d="M6 3h9l4 4v14H6z" /><path d="M14 3v5h5M9 12h6M9 16h6" /></>,
  search: <><circle cx="11" cy="11" r="7" /><path d="m20 20-4-4" /></>,
  command: <path d="M9 6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6Z" />,
  sun: <><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.93 4.93l1.42 1.42M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.42-1.42M17.66 6.34l1.41-1.41" /></>,
  moon: <path d="M20.5 14.1A8.5 8.5 0 0 1 9.9 3.5 8.5 8.5 0 1 0 20.5 14.1Z" />,
  chevronDown: <path d="m7 10 5 5 5-5" />,
  chevronRight: <path d="m9 6 6 6-6 6" />,
  panel: <><rect x="3" y="4" width="18" height="16" rx="1.5" /><path d="M9 4v16" /></>,
  bell: <><path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9" /><path d="M10 21h4" /></>,
  plus: <path d="M12 5v14M5 12h14" />,
  filter: <path d="M4 5h16l-6.5 7.2V19l-3 1v-7.8L4 5Z" />,
  download: <><path d="M12 3v12" /><path d="m7 10 5 5 5-5" /><path d="M5 21h14" /></>,
  more: <><circle cx="5" cy="12" r="1" /><circle cx="12" cy="12" r="1" /><circle cx="19" cy="12" r="1" /></>,
  close: <path d="m6 6 12 12M18 6 6 18" />,
  arrowUp: <path d="m7 14 5-5 5 5" />,
  arrowDown: <path d="m7 10 5 5 5-5" />,
  check: <path d="m5 12 4 4L19 6" />,
  warning: <><path d="M10.3 4.2 2.7 18a2 2 0 0 0 1.8 3h15a2 2 0 0 0 1.8-3L13.7 4.2a2 2 0 0 0-3.4 0Z" /><path d="M12 9v4M12 17h.01" /></>,
  refresh: <><path d="M20 11a8 8 0 1 0-2.3 5.7" /><path d="M20 4v7h-7" /></>,
  external: <><path d="M14 4h6v6M20 4l-9 9" /><path d="M18 13v6H5V6h6" /></>,
  lock: <><rect x="5" y="10" width="14" height="11" rx="1.5" /><path d="M8 10V7a4 4 0 0 1 8 0v3" /></>,
  activity: <path d="M3 12h4l2-6 4 12 2-6h6" />,
  spark: <><path d="m12 3 1.7 5.3L19 10l-5.3 1.7L12 17l-1.7-5.3L5 10l5.3-1.7L12 3Z" /><path d="m19 16 .7 2.3L22 19l-2.3.7L19 22l-.7-2.3L16 19l2.3-.7L19 16Z" /></>,
  clock: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>,
  server: <><rect x="3" y="4" width="18" height="6" rx="1" /><rect x="3" y="14" width="18" height="6" rx="1" /><path d="M7 7h.01M7 17h.01" /></>
};

export function Icon({ name, size = 16, className = '' }: { name: IconName; size?: number; className?: string }) {
  return (
    <svg
      className={`ops-icon ${className}`}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {iconPaths[name]}
    </svg>
  );
}

export function useOpsRequest<T>(path: string | null, token: string) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(Boolean(path));
  const generation = useRef(0);

  const reload = useCallback(async () => {
    if (!path) return;
    const current = ++generation.current;
    setLoading(true);
    setError('');
    try {
      const result = await request<T>(path, {}, token);
      if (current === generation.current) setData(result);
    } catch (cause) {
      if (current === generation.current) {
        setError(cause instanceof Error ? cause.message : '加载失败');
      }
    } finally {
      if (current === generation.current) setLoading(false);
    }
  }, [path, token]);

  useEffect(() => {
    reload();
    return () => {
      generation.current += 1;
    };
  }, [reload]);

  return { data, error, loading, reload, setData };
}

type ToastTone = 'success' | 'danger' | 'neutral';
interface ToastItem {
  id: number;
  title: string;
  message?: string;
  tone: ToastTone;
}

const ToastContext = createContext<(item: Omit<ToastItem, 'id'>) => void>(() => undefined);

export function OpsToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const nextID = useRef(1);
  const notify = useCallback((item: Omit<ToastItem, 'id'>) => {
    const id = nextID.current++;
    setItems(current => [...current, { ...item, id }]);
    window.setTimeout(() => setItems(current => current.filter(toast => toast.id !== id)), 3600);
  }, []);
  return (
    <ToastContext.Provider value={notify}>
      {children}
      <div className="ops-toast-stack" role="status" aria-live="polite">
        {items.map(item => (
          <div className={`ops-toast ops-toast-${item.tone}`} key={item.id}>
            <span className="ops-toast-symbol"><Icon name={item.tone === 'success' ? 'check' : item.tone === 'danger' ? 'warning' : 'spark'} size={15} /></span>
            <div><strong>{item.title}</strong>{item.message && <span>{item.message}</span>}</div>
            <button type="button" onClick={() => setItems(current => current.filter(toast => toast.id !== item.id))} aria-label="关闭通知"><Icon name="close" size={14} /></button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast() {
  return useContext(ToastContext);
}

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  tone?: 'primary' | 'secondary' | 'ghost' | 'danger';
  compact?: boolean;
}

export function Button({ tone = 'secondary', compact, className = '', children, ...props }: ButtonProps) {
  return (
    <button
      {...props}
      className={`ops-button ops-button-${tone}${compact ? ' ops-button-compact' : ''} ${className}`}
    >
      {children}
    </button>
  );
}

export function IconButton({ label, children, className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return <button {...props} className={`ops-icon-button ${className}`} aria-label={label} title={label}>{children}</button>;
}

export function StatusTag({ status, label }: { status: string; label?: string }) {
  const normalized = status.toLowerCase().replace(/ /g, '_');
  const tone = ['active', 'success', 'released', 'approved', 'synced'].includes(normalized)
    ? 'success'
    : ['error', 'failed', 'suspended', 'high', 'danger', 'reversed'].includes(normalized)
      ? 'danger'
      : ['warning', 'medium', 'draft', 'pending', 'partial_success', 'processing'].includes(normalized)
        ? 'warning'
        : 'neutral';
  return <span className={`ops-status ops-status-${tone}`}><i />{label ?? status}</span>;
}

export function Switch({ checked, disabled, label, onChange }: { checked: boolean; disabled?: boolean; label: string; onChange: (checked: boolean) => void }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      className={`ops-switch${checked ? ' ops-switch-on' : ''}`}
      disabled={disabled}
      onClick={() => onChange(!checked)}
    >
      <span />
    </button>
  );
}

export function ProgressBar({ value, tone = 'primary', label }: { value: number; tone?: 'primary' | 'success' | 'warning' | 'danger'; label?: string }) {
  return (
    <div className={`ops-progress ops-progress-${tone}`} role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(value)} aria-label={label}>
      <span style={{ width: `${Math.max(0, Math.min(100, value))}%` }} />
    </div>
  );
}

export function Panel({ title, description, actions, children, className = '' }: {
  title?: string;
  description?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={`ops-panel ${className}`}>
      {(title || actions) && (
        <header className="ops-panel-head">
          <div>{title && <h2>{title}</h2>}{description && <p>{description}</p>}</div>
          {actions && <div className="ops-panel-actions">{actions}</div>}
        </header>
      )}
      {children}
    </section>
  );
}

export function LoadingRows({ columns = 6, rows = 6 }: { columns?: number; rows?: number }) {
  return (
    <div className="ops-table-skeleton" aria-label="正在加载">
      {Array.from({ length: rows }).map((_, row) => (
        <div className="ops-skeleton-row" key={row}>
          {Array.from({ length: columns }).map((__, column) => <span key={column} style={{ width: `${45 + ((row + column) % 4) * 12}%` }} />)}
        </div>
      ))}
    </div>
  );
}

export function EmptyState({ title = '暂无数据', description = '调整筛选条件后重试。' }: { title?: string; description?: string }) {
  return (
    <div className="ops-empty">
      <span><Icon name="filter" size={18} /></span>
      <strong>{title}</strong>
      <p>{description}</p>
    </div>
  );
}

export function ErrorState({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="ops-empty ops-error">
      <span><Icon name="warning" size={18} /></span>
      <strong>数据加载失败</strong>
      <p>{message}</p>
      <Button compact onClick={onRetry}><Icon name="refresh" size={14} />重试</Button>
    </div>
  );
}

export function MetricCard({ label, value, detail, change, icon = 'activity', series = [] }: {
  label: string;
  value: string;
  detail: string;
  change: number;
  icon?: IconName;
  series?: number[];
}) {
  const positive = change >= 0;
  return (
    <article className="ops-metric">
      <header><span>{label}</span><Icon name={icon} size={15} /></header>
      <div className="ops-metric-value-row">
        <strong className="tabular">{value}</strong>
        <span className={`ops-delta ${positive ? 'positive' : 'negative'}`}>
          <Icon name={positive ? 'arrowUp' : 'arrowDown'} size={12} />
          {Math.abs(change * 100).toFixed(1)}%
        </span>
      </div>
      <footer>
        <span>{detail}</span>
        <Sparkline values={series} />
      </footer>
    </article>
  );
}

export const Sparkline = memo(function Sparkline({ values }: { values: number[] }) {
  const path = useMemo(() => {
    const source = values.length > 1 ? values : [0, 0];
    const max = Math.max(...source, 1);
    const min = Math.min(...source, 0);
    const span = max - min || 1;
    return source.map((value, index) => {
      const x = (index / (source.length - 1)) * 74;
      const y = 24 - ((value - min) / span) * 20;
      return `${index === 0 ? 'M' : 'L'}${x.toFixed(1)} ${y.toFixed(1)}`;
    }).join(' ');
  }, [values]);
  return <svg className="ops-sparkline" viewBox="0 0 74 28" aria-hidden="true"><path d={path} /></svg>;
});

export function TrendChart({ data, range }: { data: { bucket: string; requests: number; errors: number }[]; range: string }) {
  const [active, setActive] = useState<number | null>(null);
  const container = useRef<HTMLDivElement>(null);
  const chart = { width: 780, height: 260, left: 48, right: 16, top: 18, bottom: 34 };
  const innerWidth = chart.width - chart.left - chart.right;
  const innerHeight = chart.height - chart.top - chart.bottom;
  const max = Math.max(...data.map(item => item.requests), 10);
  const scaleY = (value: number) => chart.top + innerHeight - (value / max) * innerHeight;
  const scaleX = (index: number) => chart.left + (data.length <= 1 ? innerWidth / 2 : (index / (data.length - 1)) * innerWidth);
  const requestPath = data.map((item, index) => `${index === 0 ? 'M' : 'L'}${scaleX(index).toFixed(1)} ${scaleY(item.requests).toFixed(1)}`).join(' ');
  const errorPath = data.map((item, index) => `${index === 0 ? 'M' : 'L'}${scaleX(index).toFixed(1)} ${scaleY(item.errors).toFixed(1)}`).join(' ');
  const tickCount = 4;
  const xTickIndexes = [...new Set([0, Math.floor((data.length - 1) / 4), Math.floor((data.length - 1) / 2), Math.floor((data.length - 1) * 3 / 4), data.length - 1])].filter(index => index >= 0);
  const onMove = (event: ReactMouseEvent<SVGRectElement>) => {
    if (!data.length || !container.current) return;
    const bounds = event.currentTarget.getBoundingClientRect();
    const x = Math.max(0, Math.min(bounds.width, event.clientX - bounds.left));
    const ratio = x / bounds.width;
    setActive(Math.max(0, Math.min(data.length - 1, Math.round(ratio * (data.length - 1)))));
  };
  if (!data.length) return <EmptyState title="当前范围暂无调用数据" description="切换时间范围或等待新的模型请求。" />;
  return (
    <div className="ops-chart" ref={container}>
      <svg viewBox={`0 0 ${chart.width} ${chart.height}`} role="img" aria-label={`${range} 请求量与错误趋势`}>
        {Array.from({ length: tickCount + 1 }).map((_, index) => {
          const value = Math.round((max / tickCount) * (tickCount - index));
          const y = chart.top + (innerHeight / tickCount) * index;
          return <g key={index}><line className="chart-grid" x1={chart.left} x2={chart.width - chart.right} y1={y} y2={y} /><text className="chart-axis tabular" x={chart.left - 10} y={y + 4} textAnchor="end">{compact(value)}</text></g>;
        })}
        {xTickIndexes.map(index => <text className="chart-axis" key={index} x={scaleX(index)} y={chart.height - 10} textAnchor={index === 0 ? 'start' : index === data.length - 1 ? 'end' : 'middle'}>{shortTime(data[index].bucket, range)}</text>)}
        <path className="chart-line chart-line-warning" d={errorPath} vectorEffect="non-scaling-stroke" />
        <path className="chart-line chart-line-primary" d={requestPath} vectorEffect="non-scaling-stroke" />
        {data.map((item, index) => <circle className="chart-point" key={item.bucket} cx={scaleX(index)} cy={scaleY(item.requests)} r={active === index ? 4 : 2.3} />)}
        {active !== null && <line className="chart-guide" x1={scaleX(active)} x2={scaleX(active)} y1={chart.top} y2={chart.top + innerHeight} />}
        <rect x={chart.left} y={chart.top} width={innerWidth} height={innerHeight} fill="transparent" onMouseMove={onMove} onMouseLeave={() => setActive(null)} />
      </svg>
      {active !== null && (
        <div className="ops-chart-tooltip" style={{ left: `${(scaleX(active) / chart.width) * 100}%`, top: 30 }}>
          <strong>{formatDateTime(data[active].bucket)}</strong>
          <span><i className="legend-primary" />请求 <b className="tabular">{formatNumber(data[active].requests)}</b></span>
          <span><i className="legend-warning" />错误 <b className="tabular">{formatNumber(data[active].errors)}</b></span>
        </div>
      )}
    </div>
  );
}

export function ChartLegend({ items }: { items: { label: string; tone: string }[] }) {
  return <div className="ops-legend">{items.map(item => <span key={item.label}><i className={item.tone} />{item.label}</span>)}</div>;
}

export function Segmented<T extends string>({ value, onChange, options }: { value: T; onChange: (value: T) => void; options: { value: T; label: string }[] }) {
  return (
    <div className="ops-segmented" role="group">
      {options.map(option => <button type="button" key={option.value} className={value === option.value ? 'active' : ''} aria-pressed={value === option.value} onClick={() => onChange(option.value)}>{option.label}</button>)}
    </div>
  );
}

export function Select({ value, onChange, children, label }: { value: string; onChange: (value: string) => void; children: ReactNode; label: string }) {
  return (
    <label className="ops-select">
      <span className="sr-only">{label}</span>
      <select value={value} onChange={event => onChange(event.target.value)} aria-label={label}>{children}</select>
      <Icon name="chevronDown" size={13} />
    </label>
  );
}

export function SearchInput({ value, onChange, placeholder = '搜索', className = '' }: { value: string; onChange: (value: string) => void; placeholder?: string; className?: string }) {
  return (
    <label className={`ops-search-input ${className}`}>
      <Icon name="search" size={14} />
      <input value={value} onChange={event => onChange(event.target.value)} placeholder={placeholder} />
      {value && <button type="button" aria-label="清空搜索" onClick={() => onChange('')}><Icon name="close" size={12} /></button>}
    </label>
  );
}

export function Checkbox({ checked, indeterminate, disabled, onChange, label }: { checked: boolean; indeterminate?: boolean; disabled?: boolean; onChange: (checked: boolean) => void; label: string }) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (ref.current) ref.current.indeterminate = Boolean(indeterminate);
  }, [indeterminate]);
  return (
    <label className="ops-checkbox">
      <input ref={ref} type="checkbox" checked={checked} disabled={disabled} onChange={event => onChange(event.target.checked)} aria-label={label} />
      <span><Icon name="check" size={11} /></span>
    </label>
  );
}

export function Modal({ open, title, description, children, footer, onClose, width = 480, className = '' }: {
  open: boolean;
  title: string;
  description?: string;
  children?: ReactNode;
  footer?: ReactNode;
  onClose: () => void;
  width?: number;
  className?: string;
}) {
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose(); };
    window.addEventListener('keydown', onKey);
    window.setTimeout(() => panel.current?.focus(), 0);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <div className="ops-overlay" onMouseDown={event => { if (event.target === event.currentTarget) onClose(); }}>
      <div className={`ops-modal ${className}`.trim()} role="dialog" aria-modal="true" aria-labelledby="ops-modal-title" tabIndex={-1} ref={panel} style={{ width }}>
        <header><div><h2 id="ops-modal-title">{title}</h2>{description && <p>{description}</p>}</div><IconButton label="关闭" onClick={onClose}><Icon name="close" size={15} /></IconButton></header>
        {children && <div className="ops-modal-body">{children}</div>}
        {footer && <footer>{footer}</footer>}
      </div>
    </div>
  );
}

export function Drawer({ open, title, subtitle, children, onClose, className = '' }: { open: boolean; title: string; subtitle?: string; children: ReactNode; onClose: () => void; className?: string }) {
  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose(); };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <div className="ops-overlay ops-overlay-drawer" onMouseDown={event => { if (event.target === event.currentTarget) onClose(); }}>
      <aside className={`ops-drawer ${className}`} role="dialog" aria-modal="true" aria-label={title}>
        <header><div><h2>{title}</h2>{subtitle && <p>{subtitle}</p>}</div><IconButton label="关闭" onClick={onClose}><Icon name="close" size={15} /></IconButton></header>
        <div className="ops-drawer-body">{children}</div>
      </aside>
    </div>
  );
}

export function ConfirmDialog({ open, title, description, confirmLabel = '确认', tone = 'danger', busy, onConfirm, onClose, children }: {
  open: boolean;
  title: string;
  description: string;
  confirmLabel?: string;
  tone?: 'danger' | 'primary';
  busy?: boolean;
  onConfirm: () => void;
  onClose: () => void;
  children?: ReactNode;
}) {
  return (
    <Modal
      open={open}
      title={title}
      description={description}
      onClose={onClose}
      width={440}
      footer={<><Button onClick={onClose} disabled={busy}>取消</Button><Button tone={tone} onClick={onConfirm} disabled={busy}>{busy ? '处理中…' : confirmLabel}</Button></>}
    >
      {children}
    </Modal>
  );
}

export function PageHeader({ title, description, meta, actions }: { title: string; description: string; meta?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="ops-page-head">
      <div><div className="ops-page-title-line"><h1>{title}</h1>{meta}</div><p>{description}</p></div>
      {actions && <div className="ops-page-actions">{actions}</div>}
    </header>
  );
}

export function TableShell({ children, footer }: { children: ReactNode; footer?: ReactNode }) {
  return <div className="ops-table-shell"><div className="ops-table-scroll">{children}</div>{footer && <footer className="ops-table-footer">{footer}</footer>}</div>;
}

export function exportCSV(filename: string, headers: string[], rows: (string | number)[][]) {
  const escape = (value: string | number) => `"${String(value).replace(/"/g, '""')}"`;
  const content = [headers.map(escape).join(','), ...rows.map(row => row.map(escape).join(','))].join('\n');
  const blob = new Blob([`\uFEFF${content}`], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  anchor.click();
  URL.revokeObjectURL(url);
}

export function compact(value: number) {
  if (Math.abs(value) >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(1)}B`;
  if (Math.abs(value) >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}M`;
  if (Math.abs(value) >= 1_000) return `${(value / 1_000).toFixed(1)}K`;
  return String(Math.round(value));
}

export function formatNumber(value: number, maximumFractionDigits = 0) {
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits }).format(value);
}

export function formatCredits(value: number) {
  return compact(value);
}

export function formatDateTime(value?: string | null, withSeconds = false) {
  if (!value) return '—';
  return new Intl.DateTimeFormat('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    ...(withSeconds ? { second: '2-digit' } : {}),
    hour12: false
  }).format(new Date(value));
}

export function formatRelative(value?: string | null) {
  if (!value) return '从未';
  const delta = Date.now() - new Date(value).getTime();
  const minutes = Math.max(0, Math.floor(delta / 60_000));
  if (minutes < 1) return '刚刚';
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days} 天前`;
  return formatDateTime(value);
}

function shortTime(value: string, range: string) {
  const date = new Date(value);
  if (range === '24h') return new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false }).format(date);
  return new Intl.DateTimeFormat('zh-CN', { month: '2-digit', day: '2-digit' }).format(date);
}

export const roleLabels: Record<string, string> = {
  ops_super_admin: '超级管理员',
  ops_admin: '管理员',
  ops_finance_admin: '财务运营',
  user: '外部用户',
};

export const actionLabels: Record<string, string> = {
  update_status: '更新状态',
  update_role: '调整角色',
  bulk_active: '批量启用',
  bulk_suspended: '批量停用',
  create: '创建',
  approve: '审批',
  publish: '发布',
  release: '发布',
  rollback: '回滚',
  run: '执行',
  resolve: '确认',
  reverse: '冲正',
  apply: '应用风控',
  remove: '移除风控',
  role_review: '角色复核',
  login_allowlist: '登录白名单变更',
  quota_adjust: '额度调整'
};

export function roleLabel(role: string) {
  return roleLabels[role] ?? role;
}

export function actionLabel(action: string) {
  return actionLabels[action] ?? action.replace(/_/g, ' ');
}

export function percent(value: number, digits = 1) {
  return `${(value * 100).toFixed(digits)}%`;
}


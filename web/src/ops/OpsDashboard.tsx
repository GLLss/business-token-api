import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Icon, useToast } from './components';

type TrendRange = '24h' | '7d' | '30d' | 'custom';
type Task = { title: string; meta: string; priority: string; urgent?: boolean; complete?: boolean };

const trendTotals: Record<Exclude<TrendRange, 'custom'>, [string, string]> = {
  '24h': ['2.48M', '较昨日增长 12.8%'],
  '7d': ['16.82M', '较上周增长 9.6%'],
  '30d': ['68.42M', '较上月增长 18.4%']
};

const dateOptions: { value: TrendRange; label: string; strong: string; small: string }[] = [
  { value: '24h', label: '12月8日', strong: '今日', small: '12月8日' },
  { value: '7d', label: '12月2日 - 12月8日', strong: '近 7 天', small: '12月2日 - 12月8日' },
  { value: '30d', label: '11月9日 - 12月8日', strong: '近 30 天', small: '11月9日 - 12月8日' },
  { value: 'custom', label: '自定义范围', strong: '自定义范围', small: '选择开始与结束日期' }
];

const initialTasks: Task[] = [
  { title: '处理 7 个客户额度预警', meta: '运营 · 今天 16:00 前', priority: '临期', urgent: true },
  { title: '复核 Azure 渠道配置变更', meta: '基础设施 · 明天 10:00 前', priority: '待复核' },
  { title: '发布 Token Plan「Team」', meta: '产品 · 12月10日', priority: '计划中' }
];

const models = [
  { icon: 'diamond', name: 'Claude 4.5 Sonnet', share: 42.8, width: 43 },
  { icon: 'circle', name: 'GPT-5.2', share: 31.4, width: 31 },
  { icon: 'spark', name: 'Gemini 3 Pro', share: 16.9, width: 17 },
  { icon: 'waves', name: 'DeepSeek V3.2', share: 8.9, width: 9 }
] as const;

export default function OpsDashboardPage({ canManageModels }: { token: string; canManageModels: boolean }) {
  const notify = useToast();
  const [dateRange, setDateRange] = useState<TrendRange>('7d');
  const [trendRange, setTrendRange] = useState<TrendRange>('24h');
  const [dateOpen, setDateOpen] = useState(false);
  const [tasks, setTasks] = useState<Task[]>(initialTasks);
  const dateRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!dateOpen) return;
    const close = (event: MouseEvent) => {
      if (!dateRef.current?.contains(event.target as Node)) setDateOpen(false);
    };
    document.addEventListener('mousedown', close);
    return () => document.removeEventListener('mousedown', close);
  }, [dateOpen]);

  const trend = trendTotals[trendRange === 'custom' ? '7d' : trendRange];
  const dateLabel = dateOptions.find(option => option.value === dateRange)?.label ?? dateOptions[1].label;

  return (
    <section className="gw-page ops-page">
      <div className="gw-page-head">
        <div>
          <div className="gw-eyebrow"><span className="gw-live-dot" /> Live operations</div>
          <h1>运营概览</h1>
          <p>所有工作区运行平稳。这是过去 24 小时的关键运行指标与待办事项。</p>
        </div>
        <div className="gw-page-actions">
          <div className="gw-date-wrap" ref={dateRef}>
            <button className="gw-button" type="button" aria-haspopup="menu" aria-expanded={dateOpen} onClick={() => setDateOpen(value => !value)}>
              <Icon name="calendar" size={14} />
              <span>{dateLabel}</span>
              <Icon name="chevronDown" size={13} />
            </button>
            {dateOpen && (
              <div className="gw-date-menu" role="menu">
                {dateOptions.map(option => (
                  <button
                    className={`gw-date-option${dateRange === option.value ? ' is-active' : ''}`}
                    type="button"
                    role="menuitem"
                    key={option.value}
                    onClick={() => {
                      setDateRange(option.value);
                      setDateOpen(false);
                      if (option.value === 'custom') notify({ tone: 'neutral', title: '自定义范围', message: '已进入自定义范围选择流程。' });
                      else setTrendRange(option.value);
                    }}
                  >
                    <span><strong>{option.strong}</strong><small>{option.small}</small></span>
                    {dateRange === option.value && <Icon name="check" size={13} />}
                  </button>
                ))}
              </div>
            )}
          </div>
          <button className="gw-button gw-button-primary" type="button" onClick={() => notify({ tone: 'success', title: '运营报告已生成' })}>
            <Icon name="download" size={14} /> 导出报告
          </button>
        </div>
      </div>

      <div className="gw-metric-grid">
        <article className="gw-metric" style={{ ['--gw-metric-wash' as string]: 'var(--gw-mint)' }}>
          <div className="gw-metric-label"><Icon name="activity" size={14} /> 今日总调用</div>
          <div className="gw-metric-value">2,482,901</div>
          <div className="gw-metric-foot">
            <span className="gw-delta"><Icon name="arrowUpRight" size={10} /> 12.8%</span>
            <svg className="gw-spark" viewBox="0 0 58 23" role="img" aria-label="今日调用量呈上升趋势">
              <path d="M1 19 C8 17, 10 18, 15 14 S23 16, 28 10 S38 13, 42 7 S51 8, 57 3" fill="none" stroke="var(--gw-lime-deep)" strokeWidth="1.8" strokeLinecap="round" />
            </svg>
          </div>
        </article>
        <article className="gw-metric" style={{ ['--gw-metric-wash' as string]: 'var(--gw-mint)' }}>
          <div className="gw-metric-label"><Icon name="binary" size={14} /> 消耗 Tokens</div>
          <div className="gw-metric-value">184.6<small>M</small></div>
          <div className="gw-metric-foot">
            <span className="gw-delta"><Icon name="arrowUpRight" size={10} /> 8.2%</span>
            <svg className="gw-spark" viewBox="0 0 58 23" role="img" aria-label="Token 消耗量呈上升趋势">
              <path d="M1 18 C8 18, 10 13, 15 15 S22 9, 28 11 S36 6, 41 8 S49 5, 57 2" fill="none" stroke="var(--gw-blue)" strokeWidth="1.8" strokeLinecap="round" />
            </svg>
          </div>
        </article>
        <article className="gw-metric" style={{ ['--gw-metric-wash' as string]: 'var(--gw-mint)' }}>
          <div className="gw-metric-label"><Icon name="organizations" size={14} /> 活跃客户</div>
          <div className="gw-metric-value">1,286</div>
          <div className="gw-metric-foot">
            <span className="gw-delta"><Icon name="plus" size={10} /> 24 家</span>
            <svg className="gw-spark" viewBox="0 0 58 23" role="img" aria-label="活跃客户数保持平稳">
              <path d="M1 15 C8 13, 12 16, 17 13 S25 12, 30 14 S37 9, 42 11 S50 9, 57 7" fill="none" stroke="var(--gw-blue)" strokeWidth="1.8" strokeLinecap="round" opacity=".72" />
            </svg>
          </div>
        </article>
        <article className="gw-metric" style={{ ['--gw-metric-wash' as string]: 'var(--gw-mint)' }}>
          <div className="gw-metric-label"><Icon name="timer" size={14} /> 平均首 Token 时延</div>
          <div className="gw-metric-value">418<small>ms</small></div>
          <div className="gw-metric-foot">
            <span className="gw-delta is-down"><Icon name="arrowDownRight" size={10} /> 36ms</span>
            <svg className="gw-spark" viewBox="0 0 58 23" role="img" aria-label="首 Token 时延呈下降趋势">
              <path d="M1 4 C8 7, 12 5, 17 10 S24 8, 30 13 S38 12, 43 16 S51 16, 57 20" fill="none" stroke="var(--gw-coral)" strokeWidth="1.8" strokeLinecap="round" />
            </svg>
          </div>
        </article>
      </div>

      <div className="gw-dashboard-grid">
        <section className="gw-panel" aria-labelledby="gw-trend-title">
          <div className="gw-panel-head">
            <div>
              <div className="gw-panel-title" id="gw-trend-title">调用趋势</div>
              <div className="gw-panel-subtitle">请求量与异常率 · 最近 24 小时</div>
            </div>
            <div className="gw-segment" aria-label="趋势时间范围">
              {(['24h', '7d', '30d'] as const).map(value => (
                <button className={trendRange === value ? 'is-active' : ''} type="button" key={value} onClick={() => setTrendRange(value)}>
                  {value === '24h' ? '24 小时' : value === '7d' ? '7 天' : '30 天'}
                </button>
              ))}
            </div>
          </div>
          <div className="gw-chart-summary">
            <div>
              <div className="gw-chart-total">{trend[0]}</div>
              <div className="gw-chart-total-cap">{trend[1]}</div>
            </div>
            <div className="gw-legend"><span><i />请求量</span><span><i />异常率</span></div>
          </div>
          <svg className="gw-chart" viewBox="0 0 650 245" role="img" aria-labelledby="gw-trend-svg-title gw-trend-desc">
            <title id="gw-trend-svg-title">最近 24 小时调用趋势</title>
            <desc id="gw-trend-desc">请求量从凌晨低位逐步攀升，在上午九点后快速升高。异常率保持在百分之一以下。</desc>
            <g aria-hidden="true">
              {[28, 74, 120, 166, 212].map(y => <line className="gw-grid-line" x1="38" y1={y} x2="632" y2={y} key={y} />)}
              <text x="4" y="31">3.2M</text>
              <text x="4" y="77">2.4M</text>
              <text x="4" y="123">1.6M</text>
              <text x="4" y="169">0.8M</text>
              <text x="20" y="215">0</text>
              <text x="38" y="235">00:00</text>
              <text x="154" y="235">06:00</text>
              <text x="268" y="235">12:00</text>
              <text x="382" y="235">18:00</text>
              <text x="588" y="235">24:00</text>
            </g>
            <path className="gw-main-area" d="M38 189 C64 193, 78 185, 105 177 S150 173, 175 151 S214 132, 238 119 S278 103, 306 109 S348 82, 376 72 S419 87, 449 66 S499 49, 525 55 S575 31, 632 41 L632 212 L38 212 Z" />
            <path className="gw-main-line" d="M38 189 C64 193, 78 185, 105 177 S150 173, 175 151 S214 132, 238 119 S278 103, 306 109 S348 82, 376 72 S419 87, 449 66 S499 49, 525 55 S575 31, 632 41" />
            <path className="gw-second-line" d="M38 152 C90 146, 110 161, 160 157 S224 143, 272 150 S332 136, 382 143 S447 129, 497 139 S567 119, 632 127" />
            <circle className="gw-point" cx="525" cy="55" r="4" tabIndex={0} aria-label="20:00 · 请求量 2,106,482" />
          </svg>
        </section>

        <section className="gw-panel" aria-labelledby="gw-model-title">
          <div className="gw-panel-head">
            <div>
              <div className="gw-panel-title" id="gw-model-title">模型用量</div>
              <div className="gw-panel-subtitle">按 Token 消耗量排序</div>
            </div>
            {canManageModels && <Link className="gw-link-button" to="/ops/models">查看全部</Link>}
          </div>
          <div className="gw-model-list">
            {models.map(model => (
              <div className="gw-model-row" key={model.name}>
                <div className="gw-model-row-top">
                  <span className="gw-model-icon"><Icon name={model.icon} size={14} /></span>
                  <span className="gw-model-name">{model.name}</span>
                  <span className="gw-model-value">{model.share.toFixed(1)}%</span>
                </div>
                <div className="gw-track" role="progressbar" aria-label={`${model.name} 使用占比`} aria-valuenow={model.width} aria-valuemin={0} aria-valuemax={100}>
                  <i style={{ width: `${model.width}%` }} />
                </div>
              </div>
            ))}
          </div>
          <div className="gw-model-foot"><span>本月累计 <strong>4.62B</strong> Tokens</span><span>较上月 <strong>+18.4%</strong></span></div>
        </section>
      </div>

      <div className="gw-dashboard-grid">
        <section className="gw-panel gw-status-panel" aria-labelledby="gw-status-title">
          <div className="gw-panel-head">
            <div>
              <div className="gw-panel-title" id="gw-status-title">系统状态</div>
              <div className="gw-panel-subtitle">核心链路实时健康度</div>
            </div>
            <span className="gw-status-badge">运行正常</span>
          </div>
          <div className="gw-status-list">
            <div className="gw-status-row"><span className="gw-status-dot" /><span className="gw-status-name">API Gateway</span><span className="gw-status-meta">35ms · 99.99%</span></div>
            <div className="gw-status-row"><span className="gw-status-dot" /><span className="gw-status-name">推理节点 P0</span><span className="gw-status-meta">412ms · 99.97%</span></div>
            <div className="gw-status-row"><span className="gw-status-dot is-warning" /><span className="gw-status-name">计费队列</span><span className="gw-status-meta">延迟 1.8s</span></div>
            <div className="gw-status-row"><span className="gw-status-dot" /><span className="gw-status-name">日志归档</span><span className="gw-status-meta">正常 · 刚刚</span></div>
          </div>
        </section>

        <section className="gw-panel gw-task-panel" aria-labelledby="gw-task-title">
          <div className="gw-panel-head">
            <div>
              <div className="gw-panel-title" id="gw-task-title">待处理工作</div>
              <div className="gw-panel-subtitle">{tasks.every(task => task.complete) ? '全部工作已完成' : `${initialTasks.length} 项需要关注，其中 1 项临期`}</div>
            </div>
            <button className="gw-link-button" type="button" onClick={() => {
              setTasks(current => current.map(task => ({ ...task, complete: true })));
              notify({ tone: 'success', title: '待处理工作已全部完成' });
            }}>全部完成</button>
          </div>
          <div className="gw-task-list">
            {tasks.map((task, index) => (
              <div className={`gw-task${task.complete ? ' is-complete' : ''}`} key={task.title}>
                <button
                  className="gw-task-check"
                  type="button"
                  aria-label={task.complete ? `恢复${task.title}` : `完成${task.title}`}
                  onClick={() => setTasks(current => current.map((item, itemIndex) => itemIndex === index ? { ...item, complete: !item.complete } : item))}
                >
                  <Icon name="check" size={12} />
                </button>
                <div><div className="gw-task-title">{task.title}</div><div className="gw-task-meta">{task.meta}</div></div>
                <span className={`gw-priority${task.urgent ? ' is-urgent' : ''}`}>{task.priority}</span>
              </div>
            ))}
          </div>
        </section>
      </div>
    </section>
  );
}

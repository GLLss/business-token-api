import { useMemo, useState } from 'react';
import { Icon, useOpsRequest, useToast, formatDateTime } from '../../ops/components';
import { formatMicroCredits } from '../ConsoleWorkspace';
import type { ConsolePlanOverview, MyUsageReport, PlanWindow, TeamUsageReport } from '../types';

type ScopeTab = 'team' | 'my';
type UsageRange = 'day' | '7d' | '30d';

const rangeLabels: Record<UsageRange, string> = { day: '当日', '7d': '近7天', '30d': '近30天' };

function fmtCreditsMicro(value: number): string {
  const credits = value / 1_000_000;
  if (credits >= 10_000) return `${(credits / 10_000).toFixed(2)}万`;
  return credits >= 1 ? credits.toFixed(0) : credits.toFixed(2);
}

function fmtTokens(value: number): string {
  if (value >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(2)}B`;
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`;
  if (value >= 10_000) return `${(value / 10_000).toFixed(2)}万`;
  return value.toLocaleString();
}

function fmtDuration(ms: number): string {
  const totalMinutes = Math.floor(ms / 60000);
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  if (hours <= 0) return `${minutes}分钟`;
  if (minutes === 0) return `${hours}小时`;
  return `${hours}小时${minutes}分`;
}

function usageWindow(windows: PlanWindow[], periodType: 'five_hour' | 'weekly') {
  const rows = windows.filter(window => window.period_type === periodType);
  const total = rows.reduce((sum, window) => sum + window.total_micro, 0);
  const remaining = rows.reduce((sum, window) => sum + window.remaining_micro, 0);
  const resetAt = rows
    .map(window => window.reset_at)
    .filter((value): value is string => Boolean(value))
    .sort()[0] ?? null;
  return { total, remaining, resetAt };
}

function relativeTime(value: string | null): string {
  if (!value) return '未使用';
  const diff = Date.now() - new Date(value).getTime();
  const minutes = Math.floor(diff / 60000);
  if (minutes < 1) return '刚刚';
  if (minutes < 60) return `${minutes}分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}小时前`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `${days}天前`;
  return new Date(value).toLocaleDateString('zh-CN');
}

function deltaPercent(current: number, previous: number): number | null {
  if (previous <= 0) return current > 0 ? 100 : null;
  return Math.round((current - previous) / previous * 1000) / 10;
}

function Delta({ value }: { value: number | null }) {
  if (value === null) return <span className="gw-cell-sub">—</span>;
  const up = value >= 0;
  return (
    <span className={`gw-delta${up ? '' : ' is-down'}`}>
      <Icon name={up ? 'arrowUpRight' : 'arrowDownRight'} size={12} /> {up ? '+' : ''}{value}%
    </span>
  );
}

const modelColors = ['#2888d4', '#62baff', '#d97c67', '#56b99d', '#86662d', '#8ca6bd', '#a578b8'];
const otherModelName = '其他模型';

export default function PlanUsagePage({ token, planType, label }: {
  token: string;
  planType: 'coding_plan' | 'token_plan';
  label: string;
}) {
  const notify = useToast();
  const [tab, setTab] = useState<ScopeTab>('team');
  const [range, setRange] = useState<UsageRange>('7d');
  const [usageDimension, setUsageDimension] = useState<'credits' | 'tokens'>('credits');
  const [hiddenModels, setHiddenModels] = useState<Set<string>>(new Set());
  const [memberSearch, setMemberSearch] = useState('');
  const [rankRange, setRankRange] = useState<UsageRange>('7d');

  const plan = useOpsRequest<{ item: ConsolePlanOverview }>(`/api/console/plan?plan_type=${planType}`, token);
  const isOrgAdmin = plan.data?.item?.is_org_admin === true;

  const team = useOpsRequest<{ item: TeamUsageReport }>(
    isOrgAdmin ? `/api/console/team-usage?plan_type=${planType}&range=${range}` : null, token);
  const myUsage = useOpsRequest<{ item: MyUsageReport }>(`/api/console/my-usage?range=${range}`, token);

  const showTeam = tab === 'team' && isOrgAdmin;
  const activeUsage = showTeam ? team.data?.item : myUsage.data?.item;
  const activeActivity = showTeam ? team.data?.item?.activity : myUsage.data?.item?.activity;

  const models = useMemo(() => {
    const totals = new Map<string, number>();
    (activeUsage?.model_days ?? []).forEach(row => {
      totals.set(row.model, (totals.get(row.model) ?? 0) + (usageDimension === 'credits' ? row.credits : row.tokens));
    });
    const ranked = [...totals.entries()]
      .sort((left, right) => right[1] - left[1])
      .map(([model, total]) => ({ model, total }));
    const topModels = ranked.slice(0, 4);
    const otherTotal = ranked.slice(4).reduce((sum, item) => sum + item.total, 0);
    const nextModels = topModels.map(item => ({ model: item.model, total: item.total }));
    if (ranked.length > 4) nextModels.push({ model: otherModelName, total: otherTotal });
    return nextModels;
  }, [activeUsage, usageDimension]);

  const otherModelNames = useMemo(() => {
    const totals = new Map<string, number>();
    (activeUsage?.model_days ?? []).forEach(row => {
      totals.set(row.model, (totals.get(row.model) ?? 0) + (usageDimension === 'credits' ? row.credits : row.tokens));
    });
    return [...totals.entries()]
      .sort((left, right) => right[1] - left[1])
      .slice(4)
      .map(([model]) => model);
  }, [activeUsage, usageDimension]);

  const visibleModels = useMemo(() => models.filter(item => !hiddenModels.has(item.model)), [models, hiddenModels]);
  const chartModelNames = useMemo(() => visibleModels.map(item => item.model), [visibleModels]);
  const dayColumns = activeUsage?.days ?? [];

  const stacks = useMemo(() => {
    const byDayModel = new Map<string, number>();
    (activeUsage?.model_days ?? []).forEach(row => {
      const target = row.model;
      const value = usageDimension === 'credits' ? row.credits : row.tokens;
      const aggregateKey = `${row.day}|${target}`;
      byDayModel.set(aggregateKey, (byDayModel.get(aggregateKey) ?? 0) + value);
    });
    return dayColumns.map(day => ({
      day: day.day,
      parts: chartModelNames.map(model => ({
        model,
        value: chartModelNames.includes(otherModelName) && model === otherModelName
          ? otherModelNames.reduce((sum, name) => sum + (byDayModel.get(`${day.day}|${name}`) ?? 0), 0)
          : byDayModel.get(`${day.day}|${model}`) ?? 0,
      }))
    }));
  }, [activeUsage, dayColumns, chartModelNames, otherModelNames, usageDimension]);

  const stackMax = Math.max(...stacks.map(stack => stack.parts.reduce((sum, part) => sum + part.value, 0)), 1);
  const modelColorMap = new Map(chartModelNames.map((model, index) => [
    model,
    model === otherModelName ? '#8ca6bd' : modelColors[index % modelColors.length],
  ]));
  const modelColor = (model: string) => modelColorMap.get(model) ?? modelColors[0];

  const rankTeam = useOpsRequest<{ item: TeamUsageReport }>(
    isOrgAdmin ? `/api/console/team-usage?plan_type=${planType}&range=${rankRange}` : null, token);

  const rankMembers = useMemo(() => {
    const query = memberSearch.trim().toLowerCase();
    const members = [...(rankTeam.data?.item?.members ?? [])].sort((left, right) => right.credits - left.credits);
    if (!query) return members;
    return members.filter(member => member.name.toLowerCase().includes(query) || member.email.toLowerCase().includes(query));
  }, [rankTeam.data, memberSearch]);

  const rankTop = rankMembers[0]?.credits ?? 0;
  const activityPoints = activeActivity?.points ?? [];
  const planWindows = plan.data?.item?.windows ?? [];
  const fiveHourWindow = usageWindow(planWindows, 'five_hour');
  const weeklyWindow = usageWindow(planWindows, 'weekly');

  const downloadCsv = () => {
    const header = '排名,成员,邮箱,限流状态,积分总消耗,Tokens 总消耗,活跃时间,趋势%';
    const rows = rankMembers.map((member, index) =>
      [index + 1, member.name, member.email, member.rate_limited ? '限流中' : '正常',
       fmtCreditsMicro(member.credits * 1_000_000), member.tokens.toLocaleString(),
       member.last_active ?? '未使用', member.trend_percent].join(','));
    const blob = new Blob(['\uFEFF' + [header, ...rows].join('\n')], { type: 'text/csv;charset=utf-8' });
    const link = document.createElement('a');
    link.href = URL.createObjectURL(blob);
    link.download = `${label}-团队用量-${new Date().toISOString().slice(0, 10)}.csv`;
    link.click();
    URL.revokeObjectURL(link.href);
  };

  const heatmapCells = useMemo(() => {
    const points = activityPoints;
    const metric = showTeam ? 'users' : 'tokens';
    const activeValues = [...new Set(points
      .map(point => metric === 'users' ? point.users ?? 0 : point.tokens ?? 0)
      .filter(value => value > 0))]
      .sort((left, right) => left - right);
    const levelsForValues = new Map<number, number>();
    if (activeValues.length <= 4) {
      // Keep low / medium / high values visually distinct even when a team only
      // has a handful of active days.
      const availableLevels = [1, 2, 3, 4].slice(0, activeValues.length);
      activeValues.forEach((value, index) => {
        const level = availableLevels[Math.round(index / Math.max(activeValues.length - 1, 1) * (availableLevels.length - 1))];
        levelsForValues.set(value, level);
      });
    } else {
      const thresholdAt = (ratio: number) => {
        const position = (activeValues.length - 1) * ratio;
        const lower = Math.floor(position);
        const upper = Math.ceil(position);
        return activeValues[lower] + (activeValues[upper] - activeValues[lower]) * (position - lower);
      };
      const firstQuartile = thresholdAt(0.25);
      const median = thresholdAt(0.5);
      const thirdQuartile = thresholdAt(0.75);
      activeValues.forEach(value => {
        levelsForValues.set(value, value <= firstQuartile ? 1 : value <= median ? 2 : value <= thirdQuartile ? 3 : 4);
      });
    }
    return points.map(point => {
      const value = metric === 'users' ? point.users ?? 0 : point.tokens ?? 0;
      const level = value === 0 ? 0 : levelsForValues.get(value) ?? 4;
      return { day: point.day, level };
    });
  }, [activityPoints, showTeam]);

  const monthAxis = useMemo(() => {
    const labels: Array<{ label: string; column: number }> = [];
    let lastMonth = '';
    heatmapCells.forEach((cell, index) => {
      const month = cell.day.slice(5, 7);
      const column = Math.floor(index / 7);
      if (month !== lastMonth) { lastMonth = month; labels.push({ label: `${Number(month)}月`, column }); }
    });
    return labels;
  }, [heatmapCells]);

  return (
    <div className="gw-page console-page usage-page">
      {isOrgAdmin && (
        <div className="usage-scope-tabs" role="tablist" aria-label="统计维度">
          <button type="button" role="tab" aria-selected={tab === 'team'} className={tab === 'team' ? 'active' : ''} onClick={() => setTab('team')}>团队用量</button>
          <button type="button" role="tab" aria-selected={tab === 'my'} className={tab === 'my' ? 'active' : ''} onClick={() => setTab('my')}>我的用量</button>
        </div>
      )}

      {showTeam && isOrgAdmin && (
        <>
          {team.error && <div className="gw-data-panel" style={{ padding: 16 }}><ErrorInline message={team.error} onRetry={team.reload} /></div>}

          {team.data?.item && (
            <>
              <section className="gw-panel">
                <div className="gw-panel-head">
                  <div><div className="gw-panel-title">活跃度</div></div>
                  <button className="gw-button" type="button" onClick={() => { void reportReload(team, myUsage, rankTeam); }}><Icon name="refresh" size={14} /> 刷新</button>
                </div>
                <div className="gw-mini-stats usage-stat-grid" style={{ padding: '4px 16px 14px' }}>
                  <div className="gw-mini-stat"><div><div className="gw-mini-value">{team.data.item.activity.total_active_users}</div><div className="gw-mini-label">累计活跃用户</div></div></div>
                  <div className="gw-mini-stat"><div><div className="gw-mini-value">{team.data.item.activity.daily_peak}</div><div className="gw-mini-label">日活跃用户峰值 ({team.data.item.activity.peak_day.slice(5) || '—'})</div></div></div>
                  <div className="gw-mini-stat"><div><div className="gw-mini-value">{team.data.item.activity.total_users}</div><div className="gw-mini-label">累计总用户</div></div></div>
                </div>
                <div className="usage-heatmap-scroll">
                  <div className="usage-heatmap" role="img" aria-label="近一年活跃度">
                    {heatmapCells.map(cell => <i key={cell.day} data-level={cell.level} title={`${cell.day} · ${cell.level} 级活跃`} />)}
                  </div>
                  <div className="usage-heatmap-axis">
                    {monthAxis.map(item => <span key={`${item.label}-${item.column}`} style={{ gridColumnStart: item.column + 1 }}>{item.label}</span>)}
                  </div>
                </div>
              </section>

              <section className="gw-panel">
                <div className="gw-panel-head">
                  <div><div className="gw-panel-title">使用详情</div></div>
                  <div className="usage-range-tabs" role="tablist" aria-label="使用详情统计范围">
                    {(Object.keys(rangeLabels) as UsageRange[]).map(key => (
                      <button key={key} type="button" className={range === key ? 'is-active' : ''} onClick={() => setRange(key)}>{rangeLabels[key]}</button>
                    ))}
                  </div>
                </div>
                <div style={{ padding: '6px 16px 0' }} className="gw-cell-sub">
                  {team.data.item.from.slice(0, 10)} - {team.data.item.to.slice(0, 10)}
                </div>
                <div className="gw-mini-stats" style={{ padding: '10px 16px 4px' }}>
                  <UsageMetricCard label="积分总数" value={fmtCreditsMicro(team.data.item.current.credits_total)} delta={deltaPercent(team.data.item.current.credits_total, team.data.item.previous.credits_total)} />
                  <UsageMetricCard label="日均积分" value={fmtCreditsMicro(team.data.item.current.credits_daily_avg)} delta={deltaPercent(team.data.item.current.credits_daily_avg, team.data.item.previous.credits_daily_avg)} />
                  <UsageMetricCard label="Cache 命中率" value={`${(team.data.item.current.cache_hit_rate * 100).toFixed(1)}%`} delta={deltaPercent(team.data.item.current.cache_hit_rate * 100, team.data.item.previous.cache_hit_rate * 100)} />
                  <UsageMetricCard label="低峰期用量占比" value={`${(team.data.item.current.low_peak_ratio * 100).toFixed(1)}%`} delta={deltaPercent(team.data.item.current.low_peak_ratio * 100, team.data.item.previous.low_peak_ratio * 100)} />
                </div>
                <div className="gw-toolbar usage-detail-toolbar" style={{ padding: '8px 16px' }}>
                  <span className="gw-toolbar-meta">消耗总量 {usageDimension === 'credits' ? fmtCreditsMicro(team.data.item.current.credits_total) : fmtTokens(team.data.item.current.tokens_total)}</span>
                  <div className="gw-toolbar-spacer" />
                  <div className="usage-range-tabs" role="group" aria-label="统计维度">
                    <button type="button" className={usageDimension === 'credits' ? 'is-active' : ''} onClick={() => setUsageDimension('credits')}>积分消耗</button>
                    <button type="button" className={usageDimension === 'tokens' ? 'is-active' : ''} onClick={() => setUsageDimension('tokens')}>Token消耗</button>
                  </div>
                </div>
                <div className="usage-model-list" style={{ padding: '0 16px 10px' }}>
                  {models.map(item => (
                    <label key={item.model} className="usage-model-option">
                      <input
                        type="checkbox"
                        checked={!hiddenModels.has(item.model)}
                        onChange={() => setHiddenModels(previous => {
                          const next = new Set(previous);
                          if (next.has(item.model)) next.delete(item.model); else next.add(item.model);
                          return next;
                        })}
                      />
                      <i style={{ background: modelColor(item.model) }} />
                      <span>{item.model}</span>
                      <strong>{usageDimension === 'credits' ? fmtCreditsMicro(item.total) : fmtTokens(item.total)}</strong>
                    </label>
                  ))}
                </div>
                <StackedBars stacks={stacks} max={stackMax} modelColor={modelColor} unit={usageDimension} />
              </section>

              <section className="gw-panel">
                <div className="gw-panel-head">
                  <div><div className="gw-panel-title">子账号排行榜 <span title="按积分消耗排序">ⓘ</span></div></div>
                  <div className="gw-toolbar" style={{ padding: 0 }}>
                  <div className="usage-range-tabs" role="tablist" aria-label="排行榜统计范围">
                      {(Object.keys(rangeLabels) as UsageRange[]).map(key => (
                        <button key={key} type="button" className={rankRange === key ? 'is-active' : ''} onClick={() => setRankRange(key)}>{rangeLabels[key]}</button>
                      ))}
                    </div>
                    <input className="gw-input" placeholder="搜索成员姓名" value={memberSearch} onChange={event => setMemberSearch(event.target.value)} style={{ width: 170 }} />
                    <button className="gw-button gw-button-accent" type="button" onClick={downloadCsv}><Icon name="download" size={14} /> 下载表格</button>
                  </div>
                </div>
                <div className="gw-table-wrap">
                  <table className="gw-table">
                    <thead><tr>
                      <th>排名</th><th>成员</th><th>限流状态</th><th>积分总消耗</th><th>Tokens 总消耗</th>
                      <th>Tokens 超额用量</th><th>MCP 超额用量</th><th>活跃时间</th><th>趋势</th><th>操作</th>
                    </tr></thead>
                    <tbody>
                      {rankMembers.map((member, index) => (
                        <tr key={member.user_id}>
                          <td>{index + 1}</td>
                          <td><div className="gw-cell-main"><span className={`gw-avatar${index % 2 === 1 ? ' blue' : ''}`}>{member.name.slice(0, 1)}</span><div><strong>{member.name}</strong><div className="gw-cell-sub">{member.email}</div></div></div></td>
                          <td><span className={`gw-status-badge${member.rate_limited ? ' is-warning' : ''}`}>{member.rate_limited ? '限流中' : '正常'}</span></td>
                          <td>
                            <div>{fmtCreditsMicro(member.credits * 1_000_000)}</div>
                            <div className="gw-track" role="progressbar" aria-label={`${member.name} 积分占比`} aria-valuenow={rankTop > 0 ? Math.round(member.credits / rankTop * 100) : 0} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${rankTop > 0 ? Math.round(member.credits / rankTop * 100) : 0}%` }} /></div>
                          </td>
                          <td>{fmtTokens(member.tokens)}</td>
                          <td>{member.tokens_overage.toLocaleString()}</td>
                          <td>{member.mcp_overage}次</td>
                          <td>{relativeTime(member.last_active)}</td>
                          <td><Delta value={member.trend_percent} /></td>
                          <td><button className="gw-link-button" type="button" onClick={() => notify({ tone: 'neutral', title: '成员用量详情', message: `${member.name} 近${rangeLabels[rankRange]}用量 ${fmtCreditsMicro(member.credits * 1_000_000)} 积分。` })}>详情</button></td>
                        </tr>
                      ))}
                      {rankMembers.length === 0 && <tr><td colSpan={10}><div style={{ padding: 18 }} className="plan-muted">近{rangeLabels[rankRange]}暂无团队用量数据。</div></td></tr>}
                    </tbody>
                  </table>
                </div>
                <div className="gw-table-foot"><span>显示 1-{rankMembers.length} 条</span><span className="gw-page-size-note">每页 10 条</span></div>
              </section>
            </>
          )}
        </>
      )}

      {!showTeam && (
        <>
          {myUsage.error && <div className="gw-data-panel" style={{ padding: 16 }}><ErrorInline message={myUsage.error} onRetry={myUsage.reload} /></div>}

          {myUsage.data?.item && (
            <>
              <div className="gw-quota-grid usage-quota-grid">
                <QuotaCard
                  title="5小时额度"
                  used={fiveHourWindow.total - fiveHourWindow.remaining}
                  total={fiveHourWindow.total}
                  resetAt={fiveHourWindow.resetAt}
                />
                <QuotaCard
                  title="周额度"
                  used={weeklyWindow.total - weeklyWindow.remaining}
                  total={weeklyWindow.total}
                  resetAt={weeklyWindow.resetAt}
                />
              </div>

              <section className="gw-panel">
                <div className="gw-panel-head">
                  <div><div className="gw-panel-title">活跃度</div></div>
                  <button className="gw-button" type="button" onClick={() => { void reportReload(team, myUsage, rankTeam); }}><Icon name="refresh" size={14} /> 刷新</button>
                </div>
                <div className="gw-mini-stats usage-activity-grid" style={{ padding: '4px 16px 14px' }}>
                  <div className="gw-mini-stat"><div><div className="gw-mini-value">{fmtTokens(myUsage.data.item.activity.total_tokens)}</div><div className="gw-mini-label">累计 Tokens</div></div></div>
                  <div className="gw-mini-stat"><div><div className="gw-mini-value">{fmtTokens(myUsage.data.item.activity.peak_tokens)}</div><div className="gw-mini-label">峰值 Tokens {myUsage.data.item.activity.peak_day || '—'}</div></div></div>
                  <div className="gw-mini-stat"><div><div className="gw-mini-value">{fmtDuration(myUsage.data.item.activity.total_duration_ms)}</div><div className="gw-mini-label">累计使用时长</div></div></div>
                  <div className="gw-mini-stat"><div><div className="gw-mini-value">{myUsage.data.item.activity.current_streak_days}天</div><div className="gw-mini-label">当前连续天数</div></div></div>
                  <div className="gw-mini-stat"><div><div className="gw-mini-value">{myUsage.data.item.activity.longest_streak_days}天</div><div className="gw-mini-label">最长连续天数</div></div></div>
                </div>
                <div className="usage-heatmap-scroll">
                  <div className="usage-heatmap" role="img" aria-label="近一年使用活跃度">
                    {heatmapCells.map(cell => <i key={cell.day} data-level={cell.level} title={`${cell.day} · ${cell.level} 级活跃`} />)}
                  </div>
                  <div className="usage-heatmap-axis">
                    {monthAxis.map(item => <span key={`${item.label}-${item.column}`} style={{ gridColumnStart: item.column + 1 }}>{item.label}</span>)}
                  </div>
                </div>
              </section>

              <section className="gw-panel">
                <div className="gw-panel-head">
                  <div><div className="gw-panel-title">使用详情</div></div>
                  <div className="usage-range-tabs" role="tablist" aria-label="使用详情统计范围">
                    {(Object.keys(rangeLabels) as UsageRange[]).map(key => (
                      <button key={key} type="button" className={range === key ? 'is-active' : ''} onClick={() => setRange(key)}>{rangeLabels[key]}</button>
                    ))}
                  </div>
                </div>
                <div style={{ padding: '6px 16px 0' }} className="gw-cell-sub">
                  {myUsage.data.item.from.slice(0, 10)} - {myUsage.data.item.to.slice(0, 10)}
                </div>
                <div className="gw-mini-stats" style={{ padding: '10px 16px 4px' }}>
                  <UsageMetricCard label="积分总数" value={fmtCreditsMicro(myUsage.data.item.current.credits_total)} delta={deltaPercent(myUsage.data.item.current.credits_total, myUsage.data.item.previous.credits_total)} />
                  <UsageMetricCard label="日均积分" value={fmtCreditsMicro(myUsage.data.item.current.credits_daily_avg)} delta={deltaPercent(myUsage.data.item.current.credits_daily_avg, myUsage.data.item.previous.credits_daily_avg)} />
                  <UsageMetricCard label="Cache 命中率" value={`${(myUsage.data.item.current.cache_hit_rate * 100).toFixed(1)}%`} delta={deltaPercent(myUsage.data.item.current.cache_hit_rate * 100, myUsage.data.item.previous.cache_hit_rate * 100)} />
                  <UsageMetricCard label="低峰期用量占比" value={`${(myUsage.data.item.current.low_peak_ratio * 100).toFixed(1)}%`} delta={deltaPercent(myUsage.data.item.current.low_peak_ratio * 100, myUsage.data.item.previous.low_peak_ratio * 100)} />
                </div>
                <div className="gw-toolbar usage-detail-toolbar" style={{ padding: '8px 16px' }}>
                  <span className="gw-toolbar-meta">消耗总量 {usageDimension === 'credits' ? fmtCreditsMicro(myUsage.data.item.current.credits_total) : fmtTokens(myUsage.data.item.current.tokens_total)}</span>
                  <div className="gw-toolbar-spacer" />
                  <div className="usage-range-tabs" role="group" aria-label="统计维度">
                    <button type="button" className={usageDimension === 'credits' ? 'is-active' : ''} onClick={() => setUsageDimension('credits')}>积分消耗</button>
                    <button type="button" className={usageDimension === 'tokens' ? 'is-active' : ''} onClick={() => setUsageDimension('tokens')}>Token消耗</button>
                  </div>
                </div>
                <div className="usage-model-list" style={{ padding: '0 16px 10px' }}>
                  {models.map(item => (
                    <label key={item.model} className="usage-model-option">
                      <input
                        type="checkbox"
                        checked={!hiddenModels.has(item.model)}
                        onChange={() => setHiddenModels(previous => {
                          const next = new Set(previous);
                          if (next.has(item.model)) next.delete(item.model); else next.add(item.model);
                          return next;
                        })}
                      />
                      <i style={{ background: modelColor(item.model) }} />
                      <span>{item.model}</span>
                      <strong>{usageDimension === 'credits' ? fmtCreditsMicro(item.total) : fmtTokens(item.total)}</strong>
                    </label>
                  ))}
                </div>
                <StackedBars stacks={stacks} max={stackMax} modelColor={modelColor} unit={usageDimension} />
              </section>
            </>
          )}
        </>
      )}
    </div>
  );
}

async function reportReload(team: { reload: () => Promise<void> }, myUsage: { reload: () => Promise<void> }, rankTeam: { reload: () => Promise<void> }) {
  await Promise.all([team.reload(), myUsage.reload(), rankTeam.reload()]);
}

function ErrorInline({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
      <span className="plan-muted">{message}</span>
      <button className="gw-link-button" type="button" onClick={onRetry}>重试</button>
    </div>
  );
}

function UsageMetricCard({ label, value, delta }: { label: string; value: string; delta: number | null }) {
  return (
    <div className="gw-mini-stat">
      <div>
        <div className="gw-mini-value">{value}</div>
        <div className="gw-mini-label">{label}</div>
        <div style={{ marginTop: 4 }}><Delta value={delta} /></div>
      </div>
    </div>
  );
}

function QuotaCard({ title, used, total, resetAt }: { title: string; used: number; total: number; resetAt: string | null }) {
  const percent = total > 0 ? Math.min(100, Math.max(0, Math.round(used / total * 100))) : 0;
  return (
    <div className={`gw-quota-card${percent >= 80 ? ' is-high' : ''}`}>
      <div className="gw-quota-top">{title} <span title="按当前周期额度计算">ⓘ</span></div>
      <div className="gw-quota-value usage-quota-value">
        <span>{percent}<small>% 已使用</small></span>
        <span className="usage-quota-amount">积分 {fmtCreditsMicro(used)} / {fmtCreditsMicro(total)}</span>
      </div>
      <div className="gw-quota-track" role="progressbar" aria-label={`${title}使用率`} aria-valuenow={percent} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${percent}%` }} /></div>
      <div className="gw-quota-meta"><span>重置时间：</span><span>{formatDateTime(resetAt)}</span></div>
    </div>
  );
}

function StackedBars({ stacks, max, modelColor, unit }: {
  stacks: Array<{ day: string; parts: Array<{ model: string; value: number }> }>;
  max: number;
  modelColor: (model: string) => string;
  unit: 'credits' | 'tokens';
}) {
  const height = 240;
  const width = 1100;
  const padLeft = 52;
  const plotBottom = height - 30;
  const barWidth = Math.max(8, Math.min(28, (width - padLeft - 20) / Math.max(stacks.length, 1) * 0.45));
  const gap = (width - padLeft - 20) / Math.max(stacks.length, 1);
  const fmt = (value: number) => unit === 'credits'
    ? `${(value / 1_000_000).toLocaleString(undefined, { maximumFractionDigits: 1 })}万`
    : fmtTokens(value);
  return (
    <div className="gw-table-wrap">
      <svg viewBox={`0 0 ${width} ${height}`} className="gw-chart" role="img" aria-label="按模型堆叠用量">
        {[0, 0.25, 0.5, 0.75, 1].map(ratio => (
          <g key={ratio}>
            <line className="gw-grid-line" x1={padLeft} y1={20 + (height - 50) * (1 - ratio)} x2={width - 16} y2={20 + (height - 50) * (1 - ratio)} />
            <text x={4} y={24 + (height - 50) * (1 - ratio)}>{fmt(max * ratio)}</text>
          </g>
        ))}
        {stacks.map((stack, index) => {
          const cx = padLeft + 10 + gap * index + gap / 2;
          let yOffset = plotBottom;
          return (
            <g key={stack.day}>
              {stack.parts.filter(part => part.value > 0).map(part => {
                const h = part.value / max * (plotBottom - 20);
                yOffset -= h;
                return <rect key={part.model} x={cx - barWidth / 2} y={yOffset} width={barWidth} height={h} rx={2} fill={modelColor(part.model)} />;
              })}
              <text x={cx} y={height - 8} textAnchor="middle" style={{ fontSize: 10 }}>{stack.day.slice(5)}</text>
            </g>
          );
        })}
      </svg>
    </div>
  );
}

function hash(value: string): number {
  let result = 0;
  for (let i = 0; i < value.length; i++) result = (result * 31 + value.charCodeAt(i)) | 0;
  return result;
}

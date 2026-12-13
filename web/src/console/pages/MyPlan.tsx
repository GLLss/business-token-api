import { useState } from 'react';
import { Icon, useOpsRequest, useToast, formatDateTime } from '../../ops/components';
import { request } from '../../lib/api';
import { formatMicroCredits, windowLabel } from '../ConsoleWorkspace';
import type { ConsolePlanOverview, UserApiKey } from '../types';
import ApiKeyCreateModal from '../components/ApiKeyCreateModal';

const tierLabels: Record<string, string> = { basic: '基础版', standard: '标准版', advanced: '高级版', flagship: '旗舰版' };

export default function MyPlanPage({ token, planType, label }: {
  token: string;
  planType: 'coding_plan' | 'token_plan';
  label: string;
}) {
  const notify = useToast();
  const overview = useOpsRequest<{ item: ConsolePlanOverview }>(`/api/console/plan?plan_type=${planType}`, token);
  const keys = useOpsRequest<{ items: UserApiKey[] }>('/api/api-keys', token);
  const [showCreate, setShowCreate] = useState(false);
  const item = overview.data?.item;
  const subscription = item?.subscription;
  const windows = item?.windows ?? [];
  const monthly = windows.find(window => window.period_type === 'monthly') ?? windows[windows.length - 1];

  const usedMicro = monthly ? monthly.total_micro - monthly.remaining_micro : 0;
  const percent = monthly && monthly.total_micro > 0 ? Math.min(100, Math.round((usedMicro / monthly.total_micro) * 100)) : 0;
  const isHigh = percent >= 80;

  const deleteKey = async (key: UserApiKey) => {
    try {
      await request(`/api/api-keys/${key.id}`, { method: 'DELETE' }, token);
      notify({ tone: 'success', title: 'API Key 已删除', message: `${key.name} 已失效。` });
      await keys.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '删除失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    }
  };

  return (
    <div className="gw-page console-page user-plan-page">
      <div className="gw-user-grid">
        <article className="gw-plan-hero">
          <div className="gw-plan-eyebrow">{label}</div>
          <h2 className="gw-plan-title">
            {subscription ? subscription.name : '暂无订阅'}
            {subscription && <span className="gw-status-badge">生效中</span>}
          </h2>
          <div className="gw-plan-meta">
            <div><div className="gw-plan-meta-label">有效期至</div><div className="gw-plan-meta-value">{subscription?.expires_at ? subscription.expires_at.slice(0, 10).replace(/-/g, '.') : '—'}</div></div>
            <div><div className="gw-plan-meta-label">我的席位</div><div className="gw-plan-meta-value">{item?.my_seat ? '已分配' : totalSeats(item) > 0 ? '未分配' : '—'}</div></div>
            <div><div className="gw-plan-meta-label">权益状态</div><div className="gw-plan-meta-value">{windows.length > 0 ? '正常' : subscription ? '待发放' : '—'}</div></div>
          </div>
          <p className="gw-policy-caption">当前套餐权益正常生效，团队成员可继续使用套餐额度。</p>
        </article>
        <aside className="gw-seat-card">
          <div className="gw-seat-head">
            <div><div className="gw-seat-label">本月 Credits</div><div className="gw-seat-value">{formatMicroCredits(usedMicro)}<small> / {formatMicroCredits(monthly?.total_micro ?? 0)}</small></div></div>
            <span className={`gw-status-badge${isHigh ? ' is-warning' : ''}`}>{isHigh ? '用量偏高' : '正常'}</span>
          </div>
          <div className={`gw-seat-track${isHigh ? ' is-high' : ''}`} role="progressbar" aria-label="本月 Credits 使用率" aria-valuenow={percent} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${percent}%` }} /></div>
          <div className="gw-quota-meta"><span>重置时间 {formatDateTime(monthly?.reset_at ?? null)}</span><span>{windows.length} 个周期窗口</span></div>
        </aside>
      </div>

      {windows.length > 0 && (
        <div className="gw-quota-grid">
          {windows.map(window => {
            const used = window.total_micro - window.remaining_micro;
            const windowPercent = window.total_micro > 0 ? Math.round((used / window.total_micro) * 100) : 0;
            return (
              <div key={window.period_type} className={`gw-quota-card${windowPercent >= 80 ? ' is-high' : ''}`}>
                <div className="gw-quota-top"><Icon name={window.period_type === 'five_hour' ? 'clock' : 'calendar'} size={13} /> {windowLabel(window.period_type)}</div>
                <div className="gw-quota-value">{formatMicroCredits(window.remaining_micro)}<small> / {formatMicroCredits(window.total_micro)} 剩余</small></div>
                <div className="gw-quota-track" role="progressbar" aria-label={`${windowLabel(window.period_type)} 使用率`} aria-valuenow={windowPercent} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${windowPercent}%` }} /></div>
                <div className="gw-quota-meta"><span>{windowPercent}% 已使用</span><span>重置 {formatDateTime(window.reset_at ?? null)}</span></div>
              </div>
            );
          })}
        </div>
      )}

      <div className="gw-data-panel">
        <div className="gw-panel-head">
          <div><div className="gw-panel-title">API Key</div><div className="gw-panel-subtitle">用于接入 {label} 与网关推理接口</div></div>
          <button className="gw-button gw-button-accent" type="button" onClick={() => setShowCreate(true)}><Icon name="plus" size={14} /> 新建 API Key</button>
        </div>
        <div className="gw-table-wrap">
          <table className="gw-table">
            <thead><tr><th>名称</th><th>类型</th><th>前缀</th><th>最近使用</th><th>状态</th><th>操作</th></tr></thead>
            <tbody>
              {(keys.data?.items ?? []).map(key => (
                <tr key={key.id}>
                  <td><strong>{key.name}</strong></td>
                  <td>{key.key_type === 'standard' ? '标准' : key.key_type === 'coding_plan' ? 'Coding Plan' : key.key_type === 'token_plan' ? 'Token Plan' : key.key_type}</td>
                  <td><span className="gw-code-tag">{key.key_prefix}…</span></td>
                  <td>{formatDateTime(key.last_used_at)}</td>
                  <td><span className={`gw-status-badge${key.status === 'active' ? '' : ' is-warning'}`}>{key.status === 'active' ? '正常' : key.status}</span></td>
                  <td><button className="gw-link-button" type="button" onClick={() => deleteKey(key)}>删除</button></td>
                </tr>
              ))}
              {(keys.data?.items ?? []).length === 0 && <tr><td colSpan={6}><div style={{ padding: 18 }} className="plan-muted">暂无 API Key。</div></td></tr>}
            </tbody>
          </table>
        </div>
        <div className="gw-table-foot"><span>显示 1-{keys.data?.items.length ?? 0} 条</span><span className="gw-page-size-note">每页 10 条</span></div>
      </div>

      <ApiKeyCreateModal
        open={showCreate}
        token={token}
        onClose={() => setShowCreate(false)}
        onCreated={() => keys.reload()}
      />
    </div>
  );
}

function totalSeats(item: ConsolePlanOverview | undefined): number {
  return item?.total_seats ?? 0;
}

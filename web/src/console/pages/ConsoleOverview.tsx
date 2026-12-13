import { useNavigate } from 'react-router-dom';
import { Icon, type IconName } from '../../ops/components';
import type { Session } from '../../auth/AuthContext';

const entries: Array<{ title: string; description: string; path: string; icon: IconName }> = [
  { title: 'API接入', description: '管理 API Key，查看调用量与最近趋势。', path: '/console/api-usage', icon: 'activity' },
  { title: 'Coding Plan', description: '管理套餐分配、我的套餐与团队用量。', path: '/console/coding-plans', icon: 'code' },
  { title: 'Token Plan', description: '管理 Token 套餐、我的套餐与用量统计。', path: '/console/token-plans', icon: 'link' },
  { title: '开发文档', description: '查看接入示例、核心接口与错误码说明。', path: '/console/docs', icon: 'audit' }
];

export default function ConsoleOverviewPage({ session }: { session: Session }) {
  const navigate = useNavigate();
  return (
    <div className="gw-page console-page console-overview-page">
      <section className="gw-data-panel console-overview-hero">
        <div>
          <div className="gw-panel-title">用户控制台</div>
          <div className="gw-panel-subtitle">
            你好，{session.user.display_name}。请选择要进入的工作模块。
          </div>
        </div>
        <span className="gw-status-badge">服务正常</span>
      </section>

      <div className="console-entry-grid">
        {entries.map(item => (
          <button key={item.path} type="button" className="console-entry-card" onClick={() => navigate(item.path)}>
            <span className="console-entry-icon"><Icon name={item.icon} size={18} /></span>
            <span className="console-entry-title">{item.title}</span>
            <span className="console-entry-description">{item.description}</span>
            <span className="console-entry-action">进入 <Icon name="chevronDown" size={13} /></span>
          </button>
        ))}
      </div>
    </div>
  );
}

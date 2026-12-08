import type { Menu } from './auth/AuthContext';

export interface NavItem extends Menu {
  group: string;
  glyph: string;
  description?: string;
}

type CustomerNavMeta = Omit<NavItem, keyof Menu> & { label: string };

const customerNavigation: Record<string, CustomerNavMeta> = {
  '/console/overview': { label: '概览', group: '概览', glyph: '概', description: '用量、额度与系统状态' },
  '/console/analysis': { label: '深度分析', group: '概览', glyph: '析', description: '按维度下钻调用数据' },
  '/console/plans': { label: '额度与套餐', group: '使用与成本', glyph: '额', description: '套餐权益与余额' },
  '/console/finance': { label: '财务总览', group: '使用与成本', glyph: '财', description: '账务与流水' },
  '/console/finance-center': { label: '财务中心', group: '使用与成本', glyph: '账', description: '账单、订单与充值' },
  '/console/request-logs': { label: '请求明细', group: '接入', glyph: '请', description: '请求记录与链路追踪' },
  '/console/api-keys': { label: 'API Key', group: '接入', glyph: '钥', description: 'API Key 与访问策略' },
  '/console/model-prices': { label: '模型与价格', group: '接入', glyph: '价', description: '模型价格与抵扣系数' },
  '/console/alerts': { label: '告警中心', group: '治理', glyph: '警', description: '规则与告警记录' },
  '/console/audit-logs': { label: '审计日志', group: '治理', glyph: '审', description: '操作证据与变更记录' },
  '/console/settings': { label: '组织设置', group: '治理', glyph: '设', description: '组织安全与成员角色' },
  '/console/system-health': { label: '系统健康度', group: '治理', glyph: '健', description: '调用质量与流式连接' }
};

const groupOrder = ['概览', '使用与成本', '接入', '治理', '其他'];

export function groupCustomerMenus(menus: Menu[]): Array<{ title: string; items: NavItem[] }> {
  const grouped = new Map<string, NavItem[]>();
  menus.forEach(menu => {
    const meta = customerNavigation[menu.path] ?? { label: menu.title, group: '其他', glyph: menu.title.slice(0, 1) };
    grouped.set(meta.group, [...(grouped.get(meta.group) ?? []), { ...menu, title: meta.label, ...meta }]);
  });
  return [...grouped.entries()]
    .sort(([left], [right]) => groupOrder.indexOf(left) - groupOrder.indexOf(right))
    .map(([title, items]) => ({ title, items }));
}

export function customerNavMeta(path: string): Omit<NavItem, keyof Menu> | undefined {
  return customerNavigation[path];
}

import { useEffect, useMemo, useState } from 'react';
import { request } from '../lib/api';
import {
  Button, ConfirmDialog, DataPanel, Drawer, EmptyState, ErrorState, Icon, LoadingRows, Modal, PageHeader, Panel,
  SearchInput, Select, StatusTag, Switch, TableShell, useOpsRequest, useToast
} from './components';
import type { ItemsResponse } from './types';

type Protocol = 'openai_compatible' | 'anthropic';
type CatalogTab = 'channels' | 'bindings' | 'pricing';

type CatalogPrice = {
  id: number;
  model_id: string;
  version_no: number;
  status: string;
  input_price_micro_yuan_per_million: number;
  output_price_micro_yuan_per_million: number;
  cache_read_price_micro_yuan_per_million: number;
  cache_write_price_micro_yuan_per_million: number;
  input_credit_coeff: number;
  cached_input_credit_coeff: number;
  output_credit_coeff: number;
  reason: string;
  effective_at: string;
  created_at: string;
  published_at?: string | null;
};

type CatalogBinding = {
  id: number;
  model_id: string;
  channel_id: number;
  channel_name: string;
  upstream_model_id: string;
  protocols: Protocol[];
  priority: number;
  weight: number;
  status: string;
};

type DisplayBinding = CatalogBinding & {
  model_display_name: string;
};

type CatalogModel = {
  id: number;
  model_id: string;
  display_name: string;
  protocols: Protocol[];
  status: string;
  binding_count: number;
  active_price?: CatalogPrice;
  bindings?: CatalogBinding[];
};

type CatalogChannel = {
  id: number;
  name: string;
  code: string;
  base_url: string;
  api_key_last4: string;
  status: string;
};

const protocolLabels: Record<Protocol, string> = {
  openai_compatible: 'OpenAI 兼容',
  anthropic: 'Anthropic'
};

const statusLabel = (value: string, active: string, disabled = '停用') => value === 'active' ? active : disabled;
const priceText = (value?: number) => formatPrice((value ?? 0) / 1_000_000);
const formatPrice = (value: number) => Number.isInteger(value) ? value.toString() : value.toFixed(4).replace(/0+$/, '').replace(/\.$/, '');

export default function OpsModelsPage({ token }: { token: string }) {
  const notify = useToast();
  const [activeTab, setActiveTab] = useState<CatalogTab>('channels');
  const [saving, setSaving] = useState(false);

  const [channelSearch, setChannelSearch] = useState('');
  const [channelStatus, setChannelStatus] = useState('');
  const [showChannelForm, setShowChannelForm] = useState(false);
  const [channelForm, setChannelForm] = useState({ name: '', code: '', base_url: '', api_key: '' });
  const [editingChannel, setEditingChannel] = useState<CatalogChannel | null>(null);
  const [channelEditForm, setChannelEditForm] = useState({ name: '', code: '', base_url: '', api_key: '' });

  const [bindingSearch, setBindingSearch] = useState('');
  const [bindingStatus, setBindingStatus] = useState('');
  const [showBindingForm, setShowBindingForm] = useState(false);
  const [bindingForm, setBindingForm] = useState({
    model_id: '', channel_id: '', upstream_model_id: '', protocols: ['openai_compatible'] as Protocol[],
    priority: 100, weight: 100, status: 'active'
  });
  const [editingBinding, setEditingBinding] = useState<DisplayBinding | null>(null);
  const [bindingEditForm, setBindingEditForm] = useState({
    upstream_model_id: '', protocols: ['openai_compatible'] as Protocol[], priority: 100, weight: 100, status: 'active'
  });

  const [pricingSearch, setPricingSearch] = useState('');
  const [pricingStatus, setPricingStatus] = useState('');
  const [showModelForm, setShowModelForm] = useState(false);
  const [modelForm, setModelForm] = useState({ model_id: '', display_name: '', protocols: ['openai_compatible'] as Protocol[] });
  const [editingModel, setEditingModel] = useState<CatalogModel | null>(null);
  const [priceForm, setPriceForm] = useState({ input: 0, output: 0, cache_read: 0, cache_write: 0, input_coeff: 0, cached_coeff: 0, output_coeff: 0 });
  const [channelModelsView, setChannelModelsView] = useState<CatalogChannel | null>(null);
  const [pendingBinding, setPendingBinding] = useState<DisplayBinding | null>(null);

  const toggleModelStatus = async (model: CatalogModel) => {
    const next = model.status === 'active' ? 'disabled' : 'active';
    setSaving(true);
    try {
      await request(`/api/admin/models/${model.id}`, { method: 'PATCH', body: JSON.stringify({ status: next }) }, token);
      notify({ tone: 'success', title: next === 'active' ? '模型已上线' : '模型已下线', message: `${model.model_id} 状态已更新` });
      await models.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '模型状态更新失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally { setSaving(false); }
  };

  const models = useOpsRequest<ItemsResponse<CatalogModel>>('/api/admin/models', token);
  const channels = useOpsRequest<ItemsResponse<CatalogChannel>>('/api/admin/channels', token);
  const prices = useOpsRequest<ItemsResponse<CatalogPrice>>(
    editingModel ? `/api/admin/models/${editingModel.id}/price-versions` : null, token);

  const visibleChannels = useMemo(() => filterRows(channels.data?.items ?? [], channelSearch, channelStatus,
    item => [item.name, item.code, item.base_url]), [channels.data, channelSearch, channelStatus]);

  const bindingRows = useMemo(() => (models.data?.items ?? []).flatMap(model =>
    (model.bindings ?? []).map(binding => ({
      ...binding,
      model_id: model.model_id,
      model_display_name: model.display_name
    }))
  ), [models.data]);

  const visibleBindings = useMemo(() => filterRows(bindingRows, bindingSearch, bindingStatus, item =>
    [item.model_id, item.model_display_name, item.channel_name, item.upstream_model_id]), [bindingRows, bindingSearch, bindingStatus]);

  const channelBindings = useMemo(() => {
    const grouped = new Map<number, DisplayBinding[]>();
    bindingRows.forEach(binding => {
      grouped.set(binding.channel_id, [...(grouped.get(binding.channel_id) ?? []), binding]);
    });
    return grouped;
  }, [bindingRows]);

  const channelModelCount = (channelID: number) => new Set((channelBindings.get(channelID) ?? []).map(item => item.model_id)).size;
  const viewedChannelBindings = channelModelsView ? channelBindings.get(channelModelsView.id) ?? [] : [];

  const visibleModels = useMemo(() => filterRows(models.data?.items ?? [], pricingSearch, pricingStatus, item =>
    [item.model_id, item.display_name]), [models.data, pricingSearch, pricingStatus]);

  useEffect(() => {
    if (!editingChannel) return;
    const fresh = channels.data?.items.find(item => item.id === editingChannel.id);
    if (fresh && fresh !== editingChannel) setEditingChannel(fresh);
  }, [channels.data, editingChannel]);

  useEffect(() => {
    if (!editingBinding) return;
    const fresh = bindingRows.find(item => item.id === editingBinding.id);
    if (fresh && fresh !== editingBinding) setEditingBinding(fresh);
  }, [bindingRows, editingBinding]);

  useEffect(() => {
    if (!editingModel) return;
    const fresh = models.data?.items.find(item => item.id === editingModel.id);
    if (fresh && fresh !== editingModel) setEditingModel(fresh);
  }, [models.data, editingModel]);

  const reloadAll = async () => { await Promise.all([models.reload(), channels.reload()]); };

  const createChannel = async () => {
    setSaving(true);
    try {
      await request('/api/admin/channels', { method: 'POST', body: JSON.stringify(channelForm) }, token);
      notify({ tone: 'success', title: '渠道已创建', message: '密钥已加密保存，不会回显' });
      setShowChannelForm(false);
      setChannelForm({ name: '', code: '', base_url: '', api_key: '' });
      await channels.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '创建渠道失败', message: cause instanceof Error ? cause.message : '请检查渠道信息' });
    } finally { setSaving(false); }
  };

  const updateChannel = async () => {
    if (!editingChannel) return;
    setSaving(true);
    try {
      const body: Record<string, string> = {
        name: channelEditForm.name,
        base_url: channelEditForm.base_url
      };
      if (channelEditForm.api_key) body.api_key = channelEditForm.api_key;
      await request(`/api/admin/channels/${editingChannel.id}`, { method: 'PATCH', body: JSON.stringify(body) }, token);
      notify({ tone: 'success', title: '渠道已更新', message: `${channelEditForm.name} 的连接信息已保存` });
      setEditingChannel(null);
      await channels.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '更新渠道失败', message: cause instanceof Error ? cause.message : '请检查渠道信息' });
    } finally { setSaving(false); }
  };

  const createModel = async () => {
    setSaving(true);
    try {
      await request('/api/admin/models', {
        method: 'POST',
        body: JSON.stringify({
          model_id: modelForm.model_id,
          display_name: modelForm.display_name,
          protocols: modelForm.protocols
        })
      }, token);
      notify({ tone: 'success', title: '模型已创建', message: '继续在模型渠道 Tab 中添加供给组合' });
      setShowModelForm(false);
      setModelForm({ model_id: '', display_name: '', protocols: ['openai_compatible'] });
      await models.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '创建模型失败', message: cause instanceof Error ? cause.message : '模型 ID 不能重复' });
    } finally { setSaving(false); }
  };

  const createBinding = async () => {
    setSaving(true);
    try {
      await request(`/api/admin/models/${bindingForm.model_id}/bindings`, {
        method: 'POST',
        body: JSON.stringify({
          channel_id: Number(bindingForm.channel_id),
          upstream_model_id: bindingForm.upstream_model_id,
          protocols: bindingForm.protocols,
          priority: bindingForm.priority,
          weight: bindingForm.weight,
          status: bindingForm.status
        })
      }, token);
      notify({ tone: 'success', title: '模型渠道组合已创建', message: `${bindingForm.upstream_model_id} 已映射到选中渠道` });
      setShowBindingForm(false);
      setBindingForm({ model_id: '', channel_id: '', upstream_model_id: '', protocols: ['openai_compatible'], priority: 100, weight: 100, status: 'active' });
      await models.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '创建组合失败', message: cause instanceof Error ? cause.message : '请检查模型、渠道和协议' });
    } finally { setSaving(false); }
  };

  const updateBinding = async (bindingId: number, body: Record<string, unknown>, successMessage?: { title: string; message: string }) => {
    setSaving(true);
    try {
      await request(`/api/admin/model-bindings/${bindingId}`, { method: 'PATCH', body: JSON.stringify(body) }, token);
      if (successMessage) notify({ tone: 'success', title: successMessage.title, message: successMessage.message });
      await models.reload();
      return true;
    } catch (cause) {
      notify({ tone: 'danger', title: '更新组合失败', message: cause instanceof Error ? cause.message : '请检查协议和参数' });
      return false;
    } finally { setSaving(false); }
  };

  const saveBinding = async () => {
    if (!editingBinding) return;
    const saved = await updateBinding(editingBinding.id, {
      upstream_model_id: bindingEditForm.upstream_model_id,
      protocols: bindingEditForm.protocols,
      priority: bindingEditForm.priority,
      weight: bindingEditForm.weight,
      status: bindingEditForm.status
    }, { title: '模型渠道组合已更新', message: `${editingBinding.model_id} 在 ${editingBinding.channel_name} 的配置已保存` });
    if (saved) setEditingBinding(null);
  };

  const toggleBinding = async () => {
    if (!pendingBinding) return;
    const nextStatus = pendingBinding.status === 'active' ? 'disabled' : 'active';
    const saved = await updateBinding(pendingBinding.id, { status: nextStatus }, {
      title: nextStatus === 'active' ? '组合已启用' : '组合已暂停',
      message: `${pendingBinding.model_id} 在 ${pendingBinding.channel_name} 上已${nextStatus === 'active' ? '启用' : '暂停'}`
    });
    if (saved) setPendingBinding(null);
  };

  const createPrice = async () => {
    if (!editingModel) return;
    setSaving(true);
    try {
      const version = await request<{ item: CatalogPrice }>(`/api/admin/models/${editingModel.id}/price-versions`, {
        method: 'POST',
        body: JSON.stringify({
          input_cny_per_million: priceForm.input,
          output_cny_per_million: priceForm.output,
          cache_read_cny_per_million: priceForm.cache_read,
          cache_write_cny_per_million: priceForm.cache_write,
          input_credit_coeff: priceForm.input_coeff,
          cached_input_credit_coeff: priceForm.cached_coeff,
          output_credit_coeff: priceForm.output_coeff,
          reason: '后台手工定价'
        })
      }, token);
      await request(`/api/admin/models/${editingModel.id}/price-versions/${version.item.id}/publish`, { method: 'POST' }, token);
      notify({ tone: 'success', title: '定价版本已发布', message: `${editingModel.model_id} 现在使用 v${version.item.version_no}` });
      setPriceForm({ input: 0, output: 0, cache_read: 0, cache_write: 0, input_coeff: 0, cached_coeff: 0, output_coeff: 0 });
      await Promise.all([models.reload(), prices.reload()]);
    } catch (cause) {
      notify({ tone: 'danger', title: '定价发布失败', message: cause instanceof Error ? cause.message : '价格不能为负数' });
    } finally { setSaving(false); }
  };

  const field = (label: string, value: string | number, onChange: (value: string) => void, type = 'text', required = true) => (
    <label className="ops-field">
      <span>{label}</span>
      <input type={type} value={value} required={required} onChange={event => onChange(event.target.value)} />
    </label>
  );

  const protocolPicker = (value: Protocol[], onChange: (values: Protocol[]) => void) => (
    <div className="ops-checkbox-row">
      {(Object.keys(protocolLabels) as Protocol[]).map(protocol => (
        <label key={protocol}>
          <input
            type="checkbox"
            checked={value.includes(protocol)}
            onChange={event => onChange(event.target.checked ? [...value, protocol] : value.filter(item => item !== protocol))}
          />
          {protocolLabels[protocol]}
        </label>
      ))}
    </div>
  );

  const tabDescription = activeTab === 'channels'
    ? '只维护上游渠道的名称、编码、API 地址和密钥。'
    : activeTab === 'bindings'
      ? '按渠道和模型的组合管理映射、协议、优先级、权重和启停。'
      : '按稳定模型 ID 聚合管理定价版本；同一模型的多渠道只显示一行。';
  const modelItems = models.data?.items ?? [];
  const channelItems = channels.data?.items ?? [];
  const activeChannelCount = channelItems.filter(item => item.status === 'active').length;
  const activeBindingCount = bindingRows.filter(item => item.status === 'active').length;
  const pricedModelCount = modelItems.filter(item => Boolean(item.active_price)).length;

  return (
    <div className="gw-page ops-page">
      <PageHeader
        title="模型管理"
        description={tabDescription}
        actions={<>
          <Button compact onClick={reloadAll}><Icon name="refresh" size={14} />刷新</Button>
          {activeTab === 'channels' && (
            <Button compact tone="primary" onClick={() => setShowChannelForm(true)}><Icon name="plus" size={14} />添加渠道</Button>
          )}
          {activeTab === 'bindings' && (
            <Button compact tone="primary" onClick={() => setShowBindingForm(true)} disabled={!channels.data?.items.length || !models.data?.items.length}>
              <Icon name="plus" size={14} />添加组合
            </Button>
          )}
          {activeTab === 'pricing' && (
            <Button compact tone="primary" onClick={() => setShowModelForm(value => !value)}><Icon name="plus" size={14} />添加模型</Button>
          )}
        </>} />

      <div className="ops-tabs" role="tablist" aria-label="渠道、模型渠道和模型定价">
        <button type="button" role="tab" aria-selected={activeTab === 'channels'} className={activeTab === 'channels' ? 'active' : ''} onClick={() => setActiveTab('channels')}>渠道管理</button>
        <button type="button" role="tab" aria-selected={activeTab === 'bindings'} className={activeTab === 'bindings' ? 'active' : ''} onClick={() => setActiveTab('bindings')}>模型渠道管理</button>
        <button type="button" role="tab" aria-selected={activeTab === 'pricing'} className={activeTab === 'pricing' ? 'active' : ''} onClick={() => setActiveTab('pricing')}>模型定价管理</button>
      </div>

      <Modal
        open={showChannelForm}
        title="添加渠道"
        description="渠道只保存上游连接信息，不承载模型路由参数。"
        width={680}
        onClose={() => setShowChannelForm(false)}
        footer={<>
          <Button compact onClick={() => setShowChannelForm(false)} disabled={saving}>取消</Button>
          <Button compact tone="primary" disabled={saving || !channelForm.name || !channelForm.code || !channelForm.base_url || channelForm.api_key.length < 8} onClick={createChannel}>创建渠道</Button>
        </>}
      >
        <div className="ops-form-grid">
          {field('渠道名称', channelForm.name, value => setChannelForm(value2 => ({ ...value2, name: value })))}
          {field('渠道编码', channelForm.code, value => setChannelForm(value2 => ({ ...value2, code: value })))}
          {field('API 地址', channelForm.base_url, value => setChannelForm(value2 => ({ ...value2, base_url: value })))}
          {field('API 密钥', channelForm.api_key, value => setChannelForm(value2 => ({ ...value2, api_key: value })), 'password')}
        </div>
        <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>密钥安全</strong><p>密钥加密保存，创建后页面只回显末四位。</p></div></div>
      </Modal>

      <Modal
        open={showBindingForm}
        title="添加模型渠道组合"
        description="优先级、权重和暂停状态都只作用于这一条组合。"
        width={720}
        onClose={() => setShowBindingForm(false)}
        footer={<>
          <Button compact onClick={() => setShowBindingForm(false)} disabled={saving}>取消</Button>
          <Button compact tone="primary" disabled={saving || !bindingForm.model_id || !bindingForm.channel_id || !bindingForm.upstream_model_id || !bindingForm.protocols.length} onClick={createBinding}>创建组合</Button>
        </>}
      >
        <div className="ops-form-grid">
          <label className="ops-field"><span>模型</span>
            <select value={bindingForm.model_id} onChange={event => setBindingForm(value => ({ ...value, model_id: event.target.value }))}>
              <option value="">选择模型</option>
              {(models.data?.items ?? []).map(item => <option key={item.id} value={item.id}>{item.model_id}</option>)}
            </select>
          </label>
          <label className="ops-field"><span>渠道</span>
            <select value={bindingForm.channel_id} onChange={event => setBindingForm(value => ({ ...value, channel_id: event.target.value }))}>
              <option value="">选择渠道</option>
              {(channels.data?.items ?? []).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
            </select>
          </label>
          {field('上游模型 ID', bindingForm.upstream_model_id, value => setBindingForm(value2 => ({ ...value2, upstream_model_id: value })))}
          {field('优先级（主备顺序，小值先调用）', bindingForm.priority, value => setBindingForm(value2 => ({ ...value2, priority: Number(value) })), 'number')}
          {field('权重（同优先级之间按比例分流）', bindingForm.weight, value => setBindingForm(value2 => ({ ...value2, weight: Number(value) })), 'number')}
        </div>
        {protocolPicker(bindingForm.protocols, values => setBindingForm(value2 => ({ ...value2, protocols: values })))}
      </Modal>

      {activeTab === 'pricing' && showModelForm && (
        <Panel title="添加模型" description="这是对外稳定模型 ID，定价和多渠道调用都聚合到这一条记录。">
          <div className="ops-form-grid">
            {field('模型 ID', modelForm.model_id, value => setModelForm(value2 => ({ ...value2, model_id: value })))}
            {field('展示名', modelForm.display_name, value => setModelForm(value2 => ({ ...value2, display_name: value })))}
          </div>
          {protocolPicker(modelForm.protocols, values => setModelForm(value2 => ({ ...value2, protocols: values })))}
          <div className="ops-form-actions">
            <Button compact tone="primary" disabled={saving || !modelForm.model_id || !modelForm.protocols.length} onClick={createModel}>创建模型</Button>
          </div>
        </Panel>
      )}

      {activeTab === 'channels' && (
        <>
          <div className="gw-channel-grid">
            {channelItems.map((item, index) => (
              <article className="gw-channel-card" key={item.id}>
                <div className="gw-channel-top">
                  <div className="gw-channel-logo">{item.name.slice(0, 1).toUpperCase()}</div>
                  <div>
                    <div className="gw-channel-name">{item.name}</div>
                    <div className="gw-channel-sub">{item.base_url}</div>
                  </div>
                </div>
                <div className="gw-channel-meta">
                  <span>密钥 <strong>•••• {item.api_key_last4}</strong></span>
                  <StatusTag status={item.status} label={statusLabel(item.status, '启用')} />
                </div>
              </article>
            ))}
          </div>
          <DataPanel>
            <div className="gw-toolbar">
            <SearchInput value={channelSearch} onChange={setChannelSearch} placeholder="搜索渠道 / API 地址" />
            <Select value={channelStatus} onChange={setChannelStatus} label="渠道状态">
              <option value="">全部状态</option><option value="active">启用</option><option value="disabled">停用</option>
            </Select>
            <div className="gw-toolbar-spacer" />
            <span className="gw-toolbar-meta">{visibleChannels.length} 个渠道 · {activeChannelCount} 个启用</span>
            </div>
          {channels.loading && !channels.data ? <LoadingRows columns={5} /> : channels.error ? <ErrorState message={channels.error} onRetry={channels.reload} /> : visibleChannels.length === 0 ? (
            <EmptyState title="暂无渠道" description="先创建上游连接，再配置模型渠道组合。" />
          ) : (
            <TableShell footer={<><span>显示 {visibleChannels.length} / {channelItems.length} 个渠道</span><span>密钥只写入不回显</span></>}>
              <table className="gw-table ops-table">
                <thead><tr><th>渠道</th><th>API 地址</th><th>密钥</th><th>绑定模型</th><th>状态</th><th>操作</th></tr></thead>
                <tbody>{visibleChannels.map(item => (
                  <tr key={item.id}>
                    <td><div className="gw-cell-main"><span className="gw-avatar">{item.name.slice(0, 1).toUpperCase()}</span><div><strong>{item.name}</strong><div className="gw-cell-sub">{item.code}</div></div></div></td>
                    <td><span className="gw-code-tag">{item.base_url}</span></td>
                    <td className="tabular">****{item.api_key_last4}</td>
                    <td>
                      {channelModelCount(item.id) > 0 ? (
                        <button type="button" className="gw-link-button tabular" onClick={() => setChannelModelsView(item)}>
                          {channelModelCount(item.id)} 个模型<Icon name="chevronRight" size={12} />
                        </button>
                      ) : <span className="muted">未绑定</span>}
                    </td>
                    <td><StatusTag status={item.status} label={statusLabel(item.status, '启用')} /></td>
                    <td>
                      <button type="button" className="gw-link-button" onClick={() => {
                        setEditingChannel(item);
                        setChannelEditForm({ name: item.name, code: item.code, base_url: item.base_url, api_key: '' });
                      }}>编辑</button>
                    </td>
                  </tr>
                ))}</tbody>
              </table>
            </TableShell>
          )}
          </DataPanel>
        </>
      )}

      {activeTab === 'bindings' && (
        <DataPanel>
          <div className="gw-toolbar">
            <SearchInput value={bindingSearch} onChange={setBindingSearch} placeholder="搜索模型 / 渠道 / 上游模型" />
            <Select value={bindingStatus} onChange={setBindingStatus} label="组合状态">
              <option value="">全部状态</option><option value="active">启用</option><option value="disabled">已暂停</option>
            </Select>
            <div className="gw-toolbar-spacer" />
            <span className="gw-toolbar-meta">{visibleBindings.length} 个模型映射 · {activeBindingCount} 个生效</span>
          </div>
          {models.loading && !models.data ? <LoadingRows columns={8} /> : models.error ? <ErrorState message={models.error} onRetry={models.reload} /> : visibleBindings.length === 0 ? (
            <EmptyState title="暂无模型渠道组合" description="先准备模型和渠道，再在这里平铺配置调用供给。" />
          ) : (
            <TableShell footer={<><span>显示 {visibleBindings.length} / {bindingRows.length} 个组合</span><span>同一模型可以有多条渠道供给</span></>}>
              <div className="ops-table-scroll"><table className="gw-table ops-table">
                <thead><tr>
                  <th>模型</th><th>渠道</th><th>上游模型</th><th>协议</th><th className="numeric">优先级（主备顺序）</th><th className="numeric">权重（同优先级分流）</th><th>状态</th><th className="action-col">操作</th>
                </tr></thead>
                <tbody>{visibleBindings.map(item => (
                  <tr key={item.id}>
                    <td><div className="gw-cell-main"><span className="gw-avatar">{item.model_id.slice(0, 1).toUpperCase()}</span><div><strong>{item.model_id}</strong><div className="gw-cell-sub">{item.model_display_name}</div></div></div></td>
                    <td>{item.channel_name}</td>
                    <td><span className="gw-code-tag">{item.upstream_model_id}</span></td>
                    <td><div className="ops-tag-row">{item.protocols.map(protocol => <small key={protocol}>{protocolLabels[protocol]}</small>)}</div></td>
                    <td className="numeric tabular">{item.priority}</td>
                    <td className="numeric tabular">{item.weight}</td>
                    <td>
                      <div className="ops-status-switch">
                        <StatusTag status={item.status} label={statusLabel(item.status, '启用', '已暂停')} />
                        <Switch checked={item.status === 'active'} label={`${item.model_id} 状态`} onChange={() => setPendingBinding(item)} />
                      </div>
                    </td>
                    <td>
                      <button type="button" className="gw-link-button" onClick={() => {
                        setEditingBinding(item);
                        setBindingEditForm({
                          upstream_model_id: item.upstream_model_id,
                          protocols: [...item.protocols],
                          priority: item.priority,
                          weight: item.weight,
                          status: item.status
                        });
                      }}>编辑</button>
                    </td>
                  </tr>
                ))}</tbody>
              </table></div>
            </TableShell>
          )}
        </DataPanel>
      )}

      {activeTab === 'pricing' && (
        <DataPanel>
          <div className="gw-toolbar">
            <SearchInput value={pricingSearch} onChange={setPricingSearch} placeholder="搜索模型 ID / 展示名" />
            <Select value={pricingStatus} onChange={setPricingStatus} label="模型状态">
              <option value="">全部状态</option><option value="active">在线</option><option value="disabled">已下线</option>
            </Select>
            <div className="gw-toolbar-spacer" />
            <span className="gw-toolbar-meta">{pricedModelCount} 个生效定价 · {modelItems.length} 个模型</span>
          </div>
          {models.loading && !models.data ? <LoadingRows columns={8} /> : models.error ? <ErrorState message={models.error} onRetry={models.reload} /> : visibleModels.length === 0 ? (
            <EmptyState title="暂无模型" description="先创建稳定模型 ID，再绑定渠道并配置价格。" />
          ) : (
            <TableShell footer={<span>显示 {visibleModels.length} 个聚合模型</span>}>
              <div className="ops-table-scroll"><table className="gw-table ops-table">
                <thead><tr>
                  <th>模型</th><th>协议</th><th className="numeric">渠道数</th><th>输入价格 元/百万tokens</th><th>输出价格 元/百万tokens</th><th>缓存读取 元/百万tokens</th><th>抵扣系数 输入/缓存/输出</th><th>价格版本</th><th>状态</th><th className="action-col">操作</th>
                </tr></thead>
                <tbody>{visibleModels.map(item => (
                  <tr key={item.id}>
                    <td><div className="gw-cell-main"><span className="gw-avatar">{item.model_id.slice(0, 1).toUpperCase()}</span><div><strong>{item.model_id}</strong><div className="gw-cell-sub">{item.display_name}</div></div></div></td>
                    <td><div className="ops-tag-row">{item.protocols.map(protocol => <small key={protocol}>{protocolLabels[protocol]}</small>)}</div></td>
                    <td className="numeric tabular">{item.binding_count}</td>
                    <td className="tabular">{item.active_price ? `¥${priceText(item.active_price.input_price_micro_yuan_per_million)}` : '未配置'}</td>
                    <td className="tabular">{item.active_price ? `¥${priceText(item.active_price.output_price_micro_yuan_per_million)}` : '—'}</td>
                    <td className="tabular">{item.active_price ? `¥${priceText(item.active_price.cache_read_price_micro_yuan_per_million)}` : '—'}</td>
                    <td className="tabular">{item.active_price ? `${item.active_price.input_credit_coeff} / ${item.active_price.cached_input_credit_coeff} / ${item.active_price.output_credit_coeff}` : '—'}</td>
                    <td className="tabular">{item.active_price ? `v${item.active_price.version_no}` : '—'}</td>
                    <td>
                      <div className="ops-status-switch">
                        <StatusTag status={item.status} label={item.status === 'active' ? '已上线' : '已下线'} />
                        <Switch checked={item.status === 'active'} label={`${item.model_id} 状态`} onChange={() => { void toggleModelStatus(item); }} />
                      </div>
                    </td>
                    <td>
                      <button type="button" className="gw-link-button" onClick={() => setEditingModel(item)}>编辑</button>
                    </td>
                  </tr>
                ))}</tbody>
              </table></div>
            </TableShell>
          )}
        </DataPanel>
      )}

      <Modal
        open={Boolean(channelModelsView)}
        title="渠道已绑定模型"
        description={channelModelsView ? `${channelModelsView.name} · ${channelModelsView.code} · ${channelModelCount(channelModelsView.id)} 个模型` : ''}
        width={760}
        onClose={() => setChannelModelsView(null)}
      >
        {viewedChannelBindings.length === 0 ? (
          <EmptyState title="该渠道暂未绑定模型" description="前往「模型渠道」页签为模型添加这条渠道的供给组合。" />
        ) : (
          <div className="ops-table-scroll">
            <table className="ops-table">
              <thead><tr><th>模型</th><th>上游模型</th><th>协议</th><th className="numeric">优先级 / 权重</th><th>状态</th></tr></thead>
              <tbody>{viewedChannelBindings.map(item => (
                <tr key={item.id}>
                  <td><div className="ops-stacked-cell"><strong>{item.model_id}</strong><span>{item.model_display_name}</span></div></td>
                  <td className="ops-code">{item.upstream_model_id}</td>
                  <td><div className="ops-tag-row">{item.protocols.map(protocol => <small key={protocol}>{protocolLabels[protocol]}</small>)}</div></td>
                  <td className="numeric tabular">{item.priority} / {item.weight}</td>
                  <td><StatusTag status={item.status} label={statusLabel(item.status, '启用', '已暂停')} /></td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </Modal>

      <ConfirmDialog
        open={Boolean(pendingBinding)}
        title={pendingBinding?.status === 'active' ? '暂停模型渠道组合' : '启用模型渠道组合'}
        description={`确认${pendingBinding?.status === 'active' ? '暂停' : '启用'} ${pendingBinding?.model_id} 在 ${pendingBinding?.channel_name} 上的调用？`}
        confirmLabel={pendingBinding?.status === 'active' ? '确认暂停' : '确认启用'}
        tone={pendingBinding?.status === 'active' ? 'danger' : 'primary'}
        busy={saving}
        onConfirm={toggleBinding}
        onClose={() => setPendingBinding(null)}
      />

      <Drawer open={Boolean(editingChannel)} className="ops-model-editor" title={`编辑 ${editingChannel?.name ?? ''}`} subtitle={editingChannel?.code} onClose={() => setEditingChannel(null)}>
        {editingChannel && (
          <div className="ops-detail-stack">
            <div className="ops-form-grid">
              {field('渠道名称', channelEditForm.name, value => setChannelEditForm(value2 => ({ ...value2, name: value })))}
              {field('渠道编码', channelEditForm.code, value => setChannelEditForm(value2 => ({ ...value2, code: value })), 'text', false)}
              {field('API 地址', channelEditForm.base_url, value => setChannelEditForm(value2 => ({ ...value2, base_url: value })))}
              {field('新密钥（留空不修改）', channelEditForm.api_key, value => setChannelEditForm(value2 => ({ ...value2, api_key: value })), 'password', false)}
            </div>
            <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>密钥安全</strong><p>新密钥加密保存；页面只显示 ****{editingChannel.api_key_last4}。</p></div></div>
            <div className="ops-form-actions"><Button compact tone="primary" disabled={saving} onClick={updateChannel}>保存渠道</Button></div>
          </div>
        )}
      </Drawer>

      <Drawer open={Boolean(editingBinding)} className="ops-model-editor" title="编辑模型渠道组合" subtitle={`${editingBinding?.model_id ?? ''} · ${editingBinding?.channel_name ?? ''}`} onClose={() => setEditingBinding(null)}>
        {editingBinding && (
          <div className="ops-detail-stack">
            <div className="ops-detail-hero"><StatusTag status={editingBinding.status} label={statusLabel(editingBinding.status, '启用', '已暂停')} /><strong>{editingBinding.model_id}</strong><span>{editingBinding.channel_name}</span></div>
            <div className="ops-form-grid">
              {field('上游模型 ID', bindingEditForm.upstream_model_id, value => setBindingEditForm(value2 => ({ ...value2, upstream_model_id: value })))}
              {field('优先级（主备顺序，小值先调用）', bindingEditForm.priority, value => setBindingEditForm(value2 => ({ ...value2, priority: Number(value) })), 'number')}
              {field('权重（同优先级之间按比例分流）', bindingEditForm.weight, value => setBindingEditForm(value2 => ({ ...value2, weight: Number(value) })), 'number')}
            </div>
            {protocolPicker(bindingEditForm.protocols, values => setBindingEditForm(value2 => ({ ...value2, protocols: values })))}
            <label className="ops-field"><span>状态</span>
              <select value={bindingEditForm.status} onChange={event => setBindingEditForm(value2 => ({ ...value2, status: event.target.value }))}>
                <option value="active">启用</option><option value="disabled">暂停</option>
              </select>
            </label>
            <div className="ops-callout"><Icon name="activity" size={15} /><div><strong>路由供给</strong><p>暂停这条组合不会影响同一模型在其他渠道上的调用。</p></div></div>
            <div className="ops-form-actions"><Button compact tone="primary" disabled={saving} onClick={saveBinding}>保存组合</Button></div>
          </div>
        )}
      </Drawer>

      <Drawer open={Boolean(editingModel)} className="ops-model-editor" title={`定价 ${editingModel?.model_id ?? ''}`} subtitle={editingModel?.display_name} onClose={() => setEditingModel(null)}>
        {editingModel && (
          <div className="ops-detail-stack">
            <div className="ops-detail-hero"><StatusTag status={editingModel.status} label={statusLabel(editingModel.status, '在线', '已下线')} /><strong>{editingModel.model_id}</strong><span>{editingModel.display_name} · {editingModel.binding_count} 个渠道组合</span></div>
            <div className="ops-tag-row">{editingModel.protocols.map(protocol => <small key={protocol}>{protocolLabels[protocol]}</small>)}</div>

            <h4>新建价格版本</h4>
            <div className="ops-form-grid">
              {field('输入价格 元/百万tokens', priceForm.input, value => setPriceForm(value2 => ({ ...value2, input: Number(value) })), 'number')}
              {field('输出价格 元/百万tokens', priceForm.output, value => setPriceForm(value2 => ({ ...value2, output: Number(value) })), 'number')}
              {field('缓存读取 元/百万tokens', priceForm.cache_read, value => setPriceForm(value2 => ({ ...value2, cache_read: Number(value) })), 'number')}
              {field('缓存写入 元/百万tokens', priceForm.cache_write, value => setPriceForm(value2 => ({ ...value2, cache_write: Number(value) })), 'number')}
              {field('Input 抵扣系数 /万tokens', priceForm.input_coeff, value => setPriceForm(value2 => ({ ...value2, input_coeff: Number(value) })), 'number')}
              {field('Cached Input 抵扣系数 /万tokens', priceForm.cached_coeff, value => setPriceForm(value2 => ({ ...value2, cached_coeff: Number(value) })), 'number')}
              {field('Output 抵扣系数 /万tokens', priceForm.output_coeff, value => setPriceForm(value2 => ({ ...value2, output_coeff: Number(value) })), 'number')}
            </div>
            <div className="ops-form-actions"><Button compact tone="primary" disabled={saving} onClick={createPrice}>创建并发布</Button></div>

            <h4>价格版本</h4>
            {prices.loading ? <LoadingRows columns={5} /> : prices.error ? <ErrorState message={prices.error} onRetry={prices.reload} /> : (
              <div className="ops-table-scroll compact">
                <table className="ops-table ops-editor-table">
                  <thead><tr><th>版本</th><th>输入 / 输出</th><th>缓存命中 / 写入</th><th>状态</th></tr></thead>
                  <tbody>{(prices.data?.items ?? []).map(item => (
                    <tr key={item.id}>
                      <td className="tabular">v{item.version_no}</td>
                      <td className="tabular">¥{priceText(item.input_price_micro_yuan_per_million)} / ¥{priceText(item.output_price_micro_yuan_per_million)}</td>
                      <td className="tabular">{item.input_credit_coeff} / {item.cached_input_credit_coeff} / {item.output_credit_coeff}</td>
                      <td><StatusTag status={item.status} label={statusLabel(item.status, '生效', item.status === 'draft' ? '草稿' : '已归档')} /></td>
                    </tr>
                  ))}</tbody>
                </table>
              </div>
            )}
            <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>不可变价格版本</strong><p>发布时旧版本自动归档。请求会冻结价格版本和倍率快照，用于解释历史账单。</p></div></div>
          </div>
        )}
      </Drawer>
    </div>
  );
}

function filterRows<T>(items: T[], query: string, status: string, fields: (item: T) => (string | number)[]) {
  const normalized = query.toLowerCase().trim();
  return items.filter(item => {
    const matchesQuery = !normalized || fields(item).some(value => value.toString().toLowerCase().includes(normalized));
    return (!status || (item as { status?: string }).status === status) && matchesQuery;
  });
}

import { useEffect, useState } from 'react';
import { Modal, useToast } from '../../ops/components';
import { request } from '../../lib/api';
import type { UserApiKey } from '../types';

type CreateResponse = { item: UserApiKey; secret: string };

export default function ApiKeyCreateModal({ open, token, defaultName, onClose, onCreated }: {
  open: boolean;
  token: string;
  defaultName?: string;
  onClose: () => void;
  onCreated: () => void | Promise<void>;
}) {
  const notify = useToast();
  const [name, setName] = useState('');
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState('');
  const [created, setCreated] = useState<CreateResponse | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (open) {
      setName('');
      setCreating(false);
      setError('');
      setCreated(null);
      setCopied(false);
    }
  }, [open]);

  const close = () => {
    if (creating) return;
    onClose();
  };

  const submit = async () => {
    const trimmed = name.trim();
    if (!trimmed) {
      setError('请输入 API Key 名称');
      return;
    }
    setCreating(true);
    setError('');
    try {
      const result = await request<CreateResponse>('/api/api-keys', {
        method: 'POST',
        body: JSON.stringify({ name: trimmed })
      }, token);
      setCreated(result);
      await onCreated();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '创建失败，请稍后重试');
    } finally {
      setCreating(false);
    }
  };

  const copySecret = async () => {
    if (!created) return;
    try {
      await navigator.clipboard.writeText(created.secret);
      setCopied(true);
      notify({ tone: 'success', title: '密钥已复制', message: '请粘贴到安全的配置存储中。' });
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      notify({ tone: 'danger', title: '复制失败', message: '请手动选中密钥后复制。' });
    }
  };

  return (
    <Modal
      open={open}
      title={created ? 'API Key 已创建' : '新建 API Key'}
      description={created ? '密钥仅本次展示，请立即复制并妥善保存。' : '请输入便于识别的 API Key 名称。'}
      onClose={close}
      width={520}
      footer={created ? (
        <button className="gw-button gw-button-accent" type="button" onClick={close}>我已保存密钥</button>
      ) : (
        <>
          <button className="gw-button" type="button" onClick={close} disabled={creating}>取消</button>
          <button className="gw-button gw-button-accent" type="button" onClick={submit} disabled={creating || !name.trim()}>创建</button>
        </>
      )}
    >
      {created ? (
        <div className="api-key-secret">
          <code>{created.secret}</code>
          <div className="api-key-secret-actions">
            <button className="gw-button gw-button-primary" type="button" onClick={copySecret}>
              {copied ? '已复制' : '复制密钥'}
            </button>
          </div>
        </div>
      ) : (
        <label className="gw-field">
          <span>名称</span>
          <input
            className="gw-input"
            value={name}
            onChange={event => setName(event.target.value)}
            placeholder="例如：coding-agent"
            autoFocus
          />
          {error && <p className="gw-form-error">{error}</p>}
        </label>
      )}
    </Modal>
  );
}

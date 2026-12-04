const styles: Record<string, string> = {
  pass: 'green',
  warn: 'orange',
  fail: 'red'
};

export default function StatusPill({ status, label }: { status: 'pass' | 'warn' | 'fail'; label: string }) {
  return <span className={`status-pill ${styles[status]}`}>{label}</span>;
}

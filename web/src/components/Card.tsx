import type { ReactNode } from 'react';

export default function Card({ title, children, className = '' }: { title?: string; children: ReactNode; className?: string }) {
  return (
    <section className={`card ${className}`.trim()}>
      {title && <h3>{title}</h3>}
      <div>{children}</div>
    </section>
  );
}

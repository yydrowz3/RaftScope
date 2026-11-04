import type { ReactNode } from "react";

export function Panel({
  id,
  title,
  eyebrow,
  aside,
  children,
  className = "",
}: {
  id?: string;
  title: string;
  eyebrow: string;
  aside?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section id={id} className={`panel ${className}`} aria-label={title}>
      <div className="panel-heading">
        <div>
          <span className="eyebrow">{eyebrow}</span>
          <h2>{title}</h2>
        </div>
        {aside}
      </div>
      {children}
    </section>
  );
}

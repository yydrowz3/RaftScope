import type { ReactNode } from "react";
import { Card, CardHeader, CardContent } from "@/components/ui/card";
import { cn } from "@/lib/utils";
export function Panel({
  id,
  title,
  eyebrow,
  aside,
  children,
  className,
}: {
  id?: string;
  title: string;
  eyebrow: string;
  aside?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <Card
      id={id}
      role="region"
      aria-label={title}
      className={cn("min-w-0 scroll-mt-20 shadow-sm", className)}
    >
      <CardHeader className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <span className="font-mono text-[10px] tracking-widest text-muted-foreground">
            {eyebrow}
          </span>
          <h2 className="mt-1 text-base font-semibold tracking-tight">{title}</h2>
        </div>
        {aside}
      </CardHeader>
      <CardContent className="min-w-0 [&_h3]:text-sm [&_h3]:font-medium">{children}</CardContent>
    </Card>
  );
}

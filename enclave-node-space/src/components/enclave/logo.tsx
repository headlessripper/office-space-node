import { cn } from "@/lib/utils";

// The Enclave concentric-arc mark, drawn inline so it inherits currentColor and
// stays crisp at any size. Orange dot is the fixed brand accent.
export function EnclaveMark({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 100 100"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={cn("h-8 w-8", className)}
      role="img"
      aria-label="Enclave"
    >
      <path
        d="M66 12 A40 40 0 1 0 66 88"
        stroke="currentColor"
        strokeWidth={7}
        fill="none"
        strokeLinecap="round"
      />
      <path
        d="M60 26 A26 26 0 1 0 60 74"
        stroke="currentColor"
        strokeWidth={4}
        fill="none"
        strokeLinecap="round"
        opacity={0.4}
      />
      <circle cx={26} cy={50} r={8} fill="#ff6b1a" />
    </svg>
  );
}

export function EnclaveWordmark({
  className,
  markClassName,
}: {
  className?: string;
  markClassName?: string;
}) {
  return (
    <div className={cn("flex items-center gap-2.5", className)}>
      <EnclaveMark className={cn("h-8 w-8 text-foreground", markClassName)} />
      <div className="leading-none">
        <div className="text-[15px] font-extrabold tracking-tight">
          Enclave
        </div>
        <div className="text-[10px] font-medium uppercase tracking-[0.28em] text-muted-foreground">
          Node Space
        </div>
      </div>
    </div>
  );
}

import { motion } from "framer-motion";
import { ArrowRight, ShieldCheck, Sparkles, Zap } from "lucide-react";
import Hero from "@/components/ui/animated-shader-hero";
import { EnclaveWordmark } from "@/components/enclave/logo";

export default function Landing({ onEnter }: { onEnter: () => void }) {
  return (
    <div className="relative">
      {/* Fixed brand + entry chrome over the hero */}
      <motion.div
        initial={{ opacity: 0, y: -12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.6 }}
        className="absolute left-0 right-0 top-0 z-20 flex items-center justify-between px-6 py-5 md:px-10"
      >
        <EnclaveWordmark markClassName="text-white" className="text-white" />
        <button
          onClick={onEnter}
          className="group flex items-center gap-2 rounded-full border border-white/20 bg-white/5 px-4 py-2 text-sm font-medium text-white backdrop-blur-md transition-colors hover:bg-white/10"
        >
          Open console
          <ArrowRight className="h-4 w-4 transition-transform group-hover:translate-x-0.5" />
        </button>
      </motion.div>

      <Hero
        trustBadge={{
          text: "The control surface for your Office Space Node",
          icons: [<Sparkles key="s" className="h-3.5 w-3.5" />],
        }}
        headline={{ line1: "Your relay,", line2: "fully in your hands" }}
        subtitle="Enclave Node Space turns the headless Office Space Node into a live, visual command center - monitor devices, manage connections, tune configuration, and watch your relay breathe. Self-hosted. Private. Yours."
        buttons={{
          primary: { text: "Enter the console", onClick: onEnter },
          secondary: {
            text: "See the lifecycle",
            onClick: onEnter,
          },
        }}
      />

      {/* Feature strip pinned to the bottom of the hero */}
      <motion.div
        initial={{ opacity: 0, y: 20 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ delay: 1, duration: 0.6 }}
        className="pointer-events-none absolute bottom-8 left-0 right-0 z-20 mx-auto flex max-w-4xl flex-wrap items-center justify-center gap-3 px-6"
      >
        {[
          { icon: ShieldCheck, label: "Traffic stays in your infrastructure" },
          { icon: Zap, label: "Live device + connection control" },
          { icon: Sparkles, label: "Primary & branch modes" },
        ].map((f) => (
          <div
            key={f.label}
            className="flex items-center gap-2 rounded-full border border-white/15 bg-black/30 px-4 py-2 text-xs text-orange-100/90 backdrop-blur-md"
          >
            <f.icon className="h-3.5 w-3.5 text-orange-300" />
            {f.label}
          </div>
        ))}
      </motion.div>
    </div>
  );
}

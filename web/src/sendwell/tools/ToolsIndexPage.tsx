// Landing page listing the public deliverability tools.
import { ToolsLayout, TOOLS } from "./ToolsLayout";

export default function ToolsIndexPage() {
    return (
        <ToolsLayout
            title="Free email deliverability tools"
            intro="Check the things that decide whether your email reaches the inbox. No sign-up needed."
        >
            {() => (
                <ul className="grid gap-3 sm:grid-cols-2">
                    {TOOLS.map((t) => (
                        <li key={t.path}>
                            <a href={t.path} className="block h-full rounded-lg border border-slate-200 bg-white p-4 hover:border-slate-300">
                                <p className="text-[14px] font-medium text-slate-900">{t.label}</p>
                                <p className="text-[12.5px] text-slate-600 mt-1">{t.blurb}</p>
                            </a>
                        </li>
                    ))}
                </ul>
            )}
        </ToolsLayout>
    );
}

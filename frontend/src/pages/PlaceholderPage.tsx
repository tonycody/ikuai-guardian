interface PlaceholderPageProps {
  title: string
  description: string
  endpoints: string[]
}

export function PlaceholderPage({ title, description, endpoints }: PlaceholderPageProps) {
  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">{title}</h1>
        <p className="text-sm text-slate-500 mt-1">{description}</p>
      </div>
      <div className="bg-white rounded-xl border border-dashed border-slate-300 p-6">
        <p className="text-sm font-medium text-slate-700 mb-2">模块骨架已就绪，计划对接的爱快 4.0 接口：</p>
        <ul className="list-disc list-inside text-xs text-slate-500 space-y-1 font-mono">
          {endpoints.map((ep) => (
            <li key={ep}>{ep}</li>
          ))}
        </ul>
      </div>
    </div>
  )
}

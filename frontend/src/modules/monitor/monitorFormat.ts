/** 监控页数字、容量和速率格式化。 */

export function historyOf(view: any) {
  return Array.isArray(view?.history) ? view.history : [];
}

export function pct(value: any) {
  return `${Number(value || 0).toFixed(1)}%`;
}

/** 把字节数收成可读容量。 */
export function formatBytes(value: any) {
  const n = Number(value || 0);
  if (!Number.isFinite(n) || n <= 0) {
    return "0 B";
  }
  const units = ["B", "KB", "MB", "GB", "TB"];
  let size = n;
  let idx = 0;
  while (size >= 1024 && idx < units.length - 1) {
    size /= 1024;
    idx += 1;
  }
  return `${size.toFixed(size >= 10 || idx === 0 ? 0 : 1)} ${units[idx]}`;
}

export function formatRate(value: any) {
  return `${formatBytes(value)}/s`;
}

export function fieldSeries(history: any[], field: string) {
  return (Array.isArray(history) ? history : []).map((item) => Number(item?.[field] || 0));
}

/** 把累计字节序列收成每秒速率，供网络和磁盘 IO 波动图使用。 */
export function rateSeries(history: any[], field: string) {
  // 1. 少于两个点无法算速率
  // 2. 按相邻样本时间差换算每秒增量
  // 3. 计数回绕或时间异常时记 0
  const list = Array.isArray(history) ? history : [];
  const out: number[] = [];
  for (let i = 1; i < list.length; i += 1) {
    const prev = list[i - 1] || {};
    const cur = list[i] || {};
    const dt = (Date.parse(String(cur.collected_at || "")) - Date.parse(String(prev.collected_at || ""))) / 1000;
    const delta = Number(cur?.[field] || 0) - Number(prev?.[field] || 0);
    if (!Number.isFinite(dt) || dt <= 0 || !Number.isFinite(delta) || delta < 0) {
      out.push(0);
      continue;
    }
    out.push(delta / dt);
  }
  return out;
}

export function lastValue(series: number[]) {
  return series.length ? series[series.length - 1] : 0;
}

/** 负载数值，旧样本没有 load1 时用 CPU 占用换算。 */
export function sampleLoad(row: any) {
  const load = Number(row?.load1 || 0);
  if (load > 0) {
    return load.toFixed(2);
  }
  return (Number(row?.cpu_percent || 0) / 100).toFixed(2);
}

/** 网络收发字节，供容器和进程表格展示。 */
export function netPair(recv: any, sent: any) {
  return `${formatBytes(recv)} / ${formatBytes(sent)}`;
}

export function diskPercent(view: any) {
  const disks = Array.isArray(view?.snapshot?.disks) ? view.snapshot.disks : [];
  const root = disks.find((item: any) => item?.mount === "/");
  if (root) {
    return Number(root.used_percent || 0);
  }
  return disks.reduce((max: number, item: any) => Math.max(max, Number(item?.used_percent || 0)), 0);
}

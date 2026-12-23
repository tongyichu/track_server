import { useLayoutEffect, useRef, useState } from "react";

const count = value => value == null ? "—" : value.toLocaleString("zh-CN");
const percent = fraction => fraction == null ? "—" : (fraction * 100).toLocaleString("zh-CN", { maximumFractionDigits: 1 }) + "%";
const ratio = (value, total) => total ? Math.min(1, Math.max(0, value / total)) : 0;
const cityUnits = { supply: "条", collectors: "人", navigations: "次" };
export const cityMetrics = { supply: "路线存量", navigations: "导航次数", collectors: "新增收藏人数" };

function Empty({ children }) {
  return <p className="wb-empty">{children}</p>;
}

function Bar({ fraction }) {
  return <span className="wb-bar" aria-hidden="true"><i style={{ width: (fraction * 100) + "%" }} /></span>;
}

function Stack({ parts }) {
  return <div className="wb-stack" aria-hidden="true">{parts.map(([name, value, color]) =>
    value > 0 && <i key={name} style={{ flexGrow: value, backgroundColor: color }} />
  )}</div>;
}

function Cities({ data }) {
  const { rows, sort, peak, pagination } = data;
  if (!rows.length) return <Empty>暂无可统计的城市</Empty>;
  return <div className="wb-rank" key={sort + pagination.page + data.period}>
    {rows.map((item, i) => {
      const delta = item.navigations - item.previous_navigations;
      const info = "存量 " + count(item.supply) + " 条 · 本期新增 " + count(item.added) + " 条 · 新增收藏 " +
        count(item.collectors) + " 人 · 导航 " + count(item.navigations) + " 次（较上期 " +
        (delta > 0 ? "+" : "") + count(delta) + " 次）";
      return <details key={item.code} className="wb-city">
        <summary title={item.name + " · " + info}>
          <span className="wb-place">{(pagination.page - 1) * pagination.page_size + i + 1}</span>
          <span className="wb-name">{item.name}</span>
          <Bar fraction={ratio(item[sort], peak)} />
          <span className="wb-value">{count(item[sort])} {cityUnits[sort]}</span>
        </summary>
        <div className="wb-detail">{item.name} · {info}</div>
      </details>;
    })}
  </div>;
}

function Cohorts({ data }) {
  const metrics = [["first_track", "7 天内首轨"], ["day_one_login", "次日回访"], ["day_seven_login", "第 7 日回访"]];
  if (!data.rows.some(row => row.registered)) return <Empty>近 6 周暂无新增注册</Empty>;
  return <div className="wb-heat">
    <span>注册周</span><span>人数</span>
    {metrics.map(([key, label]) => <span key={key}>{label}</span>)}
    {data.rows.map(row => <div className="wb-heat-row" key={row.week}>
      <span title={row.week}>{row.week.slice(5)}</span><strong>{count(row.registered)}</strong>
      {metrics.map(([key, label]) => {
        const fraction = row.registered && row[key] != null ? row[key] / row.registered : null;
        const text = !row.registered ? "—" : fraction == null ? "待观察" : percent(fraction);
        const detail = row.week + " 起 · " + label + " " + text + (fraction == null ? "" : "（" + row[key] + "/" + row.registered + " 人）");
        return <span key={key} title={detail} aria-label={detail} className="wb-heat-cell"
          style={fraction == null ? undefined : { backgroundColor: "rgba(32,107,196," + (0.05 + 0.38 * fraction) + ")" }}>{text}</span>;
      })}
    </div>)}
  </div>;
}

function Versions({ data }) {
  const latest = data.latest_version;
  const rows = latest && !data.rows.some(row => row.latest) ? [latest, ...data.rows] : data.rows;
  const active = rows.filter(row => row.devices > 0);
  const remaining = data.active_devices - active.reduce((sum, row) => sum + row.devices, 0);
  if (remaining > 0) {
    active.push({ version: "其他版本", devices: remaining, share: remaining / data.active_devices });
  }
  return <>
    <div className="wb-caption">
      {data.active_devices != null && <span>活跃设备 <strong>{count(data.active_devices)}</strong> 台</span>}
      {latest && <span>最新版 {latest.version}{latest.share != null && " · " + percent(latest.share)}</span>}
    </div>
    {active.length ? active.map(row => <div className="wb-version" key={row.version}>
      <span className="wb-name" title={row.version}>{row.version}</span>
      <Bar fraction={row.share} />
      <strong>{percent(row.share)}</strong><span>{count(row.devices)} 台</span>
    </div>) : <Empty>{data.active_devices == null ? "暂无设备统计" : "近 7 天暂无活跃设备"}</Empty>}
    {!!rows.length && <details className="wb-more"><summary>版本明细</summary>
      {rows.map(row => <div className="wb-version-detail" key={row.version}>
        <strong>{row.version}</strong><span>发布记录 {row.release_recorded_at ? window.AdminTime.date(row.release_recorded_at) : "—"}</span>
        {row.devices != null && <span>{count(row.devices)} 台{row.share != null && " · " + percent(row.share)}</span>}
        {row.feedback != null && <span>反馈 {count(row.feedback)}</span>}
      </div>)}
    </details>}
  </>;
}

function Companions({ data }) {
  if (!data.rows.length) return <Empty>本期暂无已结束的房间</Empty>;
  return data.rows.map(row => {
    const parts = [["已生成", row.ready, "#16805c"], ["待同步", row.pending, "#d69023"],
      ["无有效点", row.empty, "#aab5c2"], ["不可用", row.unavailable, "#bf4a40"]];
    return <div className="wb-companion" key={row.type}>
      <div className="wb-caption"><strong>{row.name}</strong>
        <span>{count(row.rooms)} 个房间 · {count(row.members)} 人次</span>
        <strong>生成率 {row.members ? percent(row.ready / row.members) : "—"}</strong></div>
      <Stack parts={parts} /><Legend parts={parts} />
    </div>;
  });
}

function Legend({ parts, total }) {
  return <div className="wb-legend">{parts.map(([name, value, color]) =>
    <span key={name}><i style={{ backgroundColor: color }} />{name} {count(value)}{total ? " · " + percent(value / total) : ""}</span>
  )}</div>;
}

function Visibility({ data }) {
  const palette = { "公开": "#206bc4", "私密": "#95a6bb", "已删除": "#b4533a" };
  const parts = data.filter(row => row.count > 0).map(row => [row.label || row.key, row.count, palette[row.label] || "#64748b"]);
  if (parts.length === 1) {
    const [name, value, color] = parts[0];
    return <div className="wb-single"><i style={{ backgroundColor: color }} />{name}<strong>{count(value)} 条</strong></div>;
  }
  const total = parts.reduce((sum, part) => sum + part[1], 0);
  return total ? <><Stack parts={parts} /><Legend parts={parts} total={total} /></> : <Empty>暂无状态数据</Empty>;
}

const views = { cities: Cities, cohorts: Cohorts, versions: Versions, companions: Companions, visibility: Visibility };

// The dashboard loader owns cancellation, permissions and stale-data handling.
export function Visual({ name }) {
  const host = useRef(null);
  const [data, setData] = useState(null);
  useLayoutEffect(() => {
    const element = host.current;
    const update = event => setData(event.detail);
    element.addEventListener("workbench:data", update);
    return () => element.removeEventListener("workbench:data", update);
  }, []);
  const View = views[name];
  return <div ref={host} data-visual={name}>{data ? <View data={data} /> : <Empty>正在读取…</Empty>}</div>;
}

import { useLayoutEffect } from "react";
import { createRoot } from "react-dom/client";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Visual, cityMetrics } from "./workbench-visuals";
import "./workbench.css";

const growth = [
  { id: "activeUsers", label: "登录用户", read: "users" },
  { id: "newUsers", label: "新增用户", read: "users" },
  { id: "uploadedTracks", label: "新增云端轨迹", read: "tracks" },
  { id: "uploadUsers", label: "上传用户", read: "tracks" },
  { id: "submissions", label: "新增投稿", read: "track_submissions" },
];

const quality = [
  { id: "avgDistance", label: "本期平均距离" },
  { id: "avgDuration", label: "本期平均时长" },
  { id: "staleRunning", label: "运行超过 24 小时", tone: "warning" },
  { id: "zeroDistance", label: "零距离轨迹", tone: "warning" },
  { id: "failedMapJobs", label: "索引失败", read: "route_groups", tone: "danger" },
  { id: "pendingMapJobs", label: "待建索引", read: "route_groups" },
  { id: "activeRouteGroups", label: "有效路线组", read: "route_groups" },
];

const engagement = [
  { id: "engagementCollections", label: "收藏" },
  { id: "engagementNavigations", label: "导航" },
  { id: "engagementLikes", label: "点赞" },
  { id: "engagementComments", label: "评论" },
];

function Section({ id, title, read, hidden, action, children }) {
  const headingId = id ? id + "Heading" : undefined;
  return (
    <section id={id} aria-labelledby={headingId} className="workbench-section" data-admin-read={read} hidden={hidden}>
      <div className="workbench-section-heading">
        <h2 id={headingId}>{title}</h2>
        {action}
      </div>
      {children}
    </section>
  );
}

function Panel({ title, detail, read, children }) {
  return (
    <Card data-admin-read={read} className="workbench-panel min-w-0 gap-0 rounded-xl border-border py-0 shadow-none">
      <CardHeader className="workbench-panel-head flex items-center justify-between gap-2 px-4 py-3">
        <CardTitle><h3>{title}</h3></CardTitle>
        {detail}
      </CardHeader>
      <CardContent className="min-w-0 px-4 pb-3 pt-1">{children}</CardContent>
    </Card>
  );
}

function Metric({ id, label, read, href, tone, comparison }) {
  const content = (
    <>
      <span>{label}</span>
      <strong id={id}>—</strong>
      {comparison && <small id={id + "Delta"} />}
    </>
  );
  if (href) {
    return <a className="workbench-metric workbench-metric-link" data-admin-read={read} href={href}>{content}</a>;
  }
  return <div className="workbench-metric" data-admin-read={read} data-tone={tone}>{content}</div>;
}

function Metrics({ items, className = "", comparison = false }) {
  return (
    <div className={"workbench-metrics " + className}>
      {items.map((item) => <Metric key={item.id} {...item} comparison={comparison} />)}
    </div>
  );
}

function Chart({ id, label, size = "medium" }) {
  return <div id={id} className={"dashboard-chart chart-" + size} role="img" aria-label={label} />;
}

function Ring({ id, label, size }) {
  return (
    <div className="dashboard-ring">
      <Chart id={id} label={label} size={size} />
      <div id={id + "Legend"} className="admin-user-legend" />
    </div>
  );
}

function Fact({ id, label }) {
  return <div className="workbench-fact"><span>{label}</span><strong id={id}>—</strong></div>;
}

function Header() {
  return (
    <div className="workbench-header">
      <div>
        <div className="workbench-title">
          <h1>运营工作台</h1>
          <span id="analyticsHealth" data-admin-read="analytics" aria-live="polite" hidden>
            <Badge asChild variant="outline" className="workbench-health rounded-full border-border px-2.5 py-1">
              <a href="/admin/analytics.html" id="analyticsHealthLink" data-state="pending" title="仅检查埋点归档链路">
                <span className="health-dot" aria-hidden="true" />
                <span id="analyticsHealthLabel">埋点 · 检查中</span>
              </a>
            </Badge>
          </span>
        </div>
        <div className="workbench-time"><span id="rangeHint" /><span id="updatedAt" /></div>
      </div>
      <div className="workbench-actions">
        <div className="workbench-periods" role="group" aria-label="统计周期">
          {[["day", "日"], ["week", "周"], ["month", "月"]].map(([period, label]) => (
            <Button key={period} type="button" variant="ghost" size="sm" data-period={period}
              aria-pressed={false} className="h-8 min-w-10 rounded-md">{label}</Button>
          ))}
        </div>
        <Button type="button" variant="outline" size="sm" id="refreshDashboard" className="h-9 rounded-md">刷新数据</Button>
      </div>
    </div>
  );
}

function Report({ id, title, read, note, columns, link, period = false }) {
  return (
    <Section id={id + "Section"} title={title} read={read}
      action={link && <a className="workbench-link" href={link[0]}>{link[1]}</a>}>
      <Card data-workbench-table={id} data-workbench-period={period ? "" : undefined}
        className="workbench-panel min-w-0 gap-0 rounded-xl border-border py-0 shadow-none">
        <CardContent className="min-w-0 px-4 py-3">
          <p className="workbench-table-note">{note} <span data-table-status aria-live="polite" /></p>
          {id === "cities" && <div className="workbench-periods wb-sort" role="group" aria-label="城市排行指标">
            {Object.entries(cityMetrics).map(([key, label]) => <Button key={key} type="button" size="sm" variant="ghost"
              data-city-sort={key} aria-pressed={key === "supply"}>{label}</Button>)}
          </div>}
          {columns ? <Table className="workbench-table">
            <TableHeader><TableRow>{columns.map((label) => <TableHead key={label} scope="col">{label}</TableHead>)}</TableRow></TableHeader>
            <TableBody><TableRow><td colSpan={columns.length}>正在读取数据…</td></TableRow></TableBody>
          </Table> : <Visual name={id} />}
          {id === "cities" && (
            <nav className="dashboard-city-pagination" aria-label="城市路线供需分页" data-city-pagination hidden>
              <span data-city-page-status aria-live="polite" />
              <div className="dashboard-city-page-actions" data-city-page-actions hidden>
                <Button type="button" variant="outline" size="sm" data-city-page-step="-1" disabled>上一页</Button>
                <Button type="button" variant="outline" size="sm" data-city-page-step="1" disabled>下一页</Button>
              </div>
            </nav>
          )}
        </CardContent>
      </Card>
    </Section>
  );
}

function Workbench() {
  useLayoutEffect(() => {
    window.AdminAccess.apply();
    root.dispatchEvent(new Event("admin:dashboard-ready"));
  }, []);

  return (
    <>
      <Header />
      <section id="dashboardTodoSummary" className="dashboard-queue" aria-labelledby="dashboardTodoHeading" hidden>
        <h2 id="dashboardTodoHeading">待办</h2>
        <div className="dashboard-queue-links" data-todo-links />
        <span className="dashboard-queue-status" data-todo-status role="status" />
      </section>
      <p id="dashboardStatus" className="workbench-time" role="status" hidden />
      <Alert variant="destructive" id="dashboardError" className="hidden workbench-alert block" />
      <Section id="dashboardGrowth" title="本期增长" hidden>
        <Metrics items={growth} comparison />
      </Section>
      <Alert variant="destructive" id="dashboardChartError" className="hidden workbench-alert block" />
      <Section title="增长与转化" read="users tracks">
        <div className="workbench-grid workbench-grid-main">
          <Panel title="用户与轨迹趋势" read="users tracks" detail={<span id="trendRangeHint" className="workbench-time" />}>
            <Chart id="trendChart" size="large" label="用户和轨迹趋势图" />
          </Panel>
          <Panel title="新增用户转化" detail={<span className="workbench-time">占本期注册人数</span>} read="users tracks track_submissions">
            <Chart id="funnelChart" size="large" label="本周期注册用户的上传、投稿及审核转化" />
          </Panel>
        </div>
      </Section>
      <div className="workbench-grid workbench-grid-main" data-admin-read="tracks">
        <Report id="cities" title="城市路线供需" read="tracks" period
          note="存量仅含已完成且有原始文件的公开路线" />
        <Section title="本期轨迹构成" read="tracks">
          <Panel title="运动类型">
            <Ring id="trackTypeChart" label="运动类型" />
            <div className="wb-visibility"><h3>公开状态</h3><Visual name="visibility" /></div>
          </Panel>
        </Section>
      </div>
      <div className="workbench-grid workbench-grid-main">
        <Report id="cohorts" title="新用户留存与首条轨迹" read="users tracks"
          note="近 6 个注册周 · 首轨按完成的云端轨迹统计，回访以成功登录为准" />
        <Report id="versions" title="安卓版本分布" read="releases" link={["/admin/index.html", "查看发布管理"]}
          note="近 7 天 · 按设备最近上报版本统计" />
      </div>
      <div className="workbench-grid workbench-grid-equal" data-admin-read="tracks">
        <Section title="内容互动" read="tracks">
          <Panel title="本期互动">
            <Metrics items={engagement} className="workbench-engagement" comparison />
            <span id="engagementRangeHint" className="workbench-time" />
            <Chart id="engagementChart" size="large" label="每日内容互动趋势" />
          </Panel>
        </Section>
        <Section title="本期路线使用排行" read="tracks">
          <Panel title="热门路线" detail={<span className="workbench-time">按导航上报次数排序</span>}>
            <Table className="workbench-table wb-top">
              <TableHeader><TableRow>{["轨迹", "导航", "收藏", "点赞", "评论"].map(label => <TableHead key={label} scope="col">{label}</TableHead>)}</TableRow></TableHeader>
              <TableBody id="topTracks" />
            </Table>
          </Panel>
        </Section>
      </div>
      <div className="workbench-grid workbench-grid-side" data-admin-read="companions">
        <Section title="同行概览" read="companions"
          action={<a className="workbench-link" href="/admin/companions.html">查看会话</a>}>
          <Panel title="当前活跃">
            <div className="workbench-companion-primary"><strong id="companionActive">—</strong><span>个同行会话</span></div>
            <Fact id="companionCreated" label="本期新增" />
            <Fact id="companionEnded" label="本期结束" />
            <Fact id="companionAutoEnded" label="自动结束" />
            <Fact id="companionParticipants" label="新增房间平均参与人数" />
          </Panel>
        </Section>
        <Report id="companions" title="与友同行完成情况" read="companions tracks" period
          note="按本期结束的房间统计，生成率按成员人次计算" />
      </div>
      <Section title="内容质量与地图索引" read="tracks"
        action={<a className="workbench-link" href="/admin/tracks.html">管理轨迹</a>}>
        <Metrics items={quality} className="workbench-quality" />
      </Section>
      <Section id="dashboardEfficiency" title="本期运营效率" hidden>
        <div className="workbench-grid workbench-grid-equal">
          <Panel title="投稿审核" read="track_submissions">
            <Fact id="approvalRate" label="审核通过率" />
            <div id="approvalBar" className="wb-bar" hidden aria-hidden="true"><i /></div>
            <Fact id="avgReviewHours" label="平均审核耗时" />
            <details id="reviewBreakdown" className="workbench-disclosure" hidden>
              <summary>审核结果分布</summary>
              <Ring id="reviewChart" size="small" label="审核结果分布" />
            </details>
          </Panel>
          <Panel title="意见反馈" read="feedbacks">
            <Fact id="feedbackResolvedPeriod" label="已解决反馈" />
            <Fact id="avgResolutionHours" label="平均解决耗时" />
            <details id="feedbackBreakdown" className="workbench-disclosure" hidden>
              <summary>当前状态与本期反馈平台</summary>
              <div className="workbench-grid workbench-grid-equal">
                <Ring id="feedbackStatusChart" size="small" label="当前反馈状态分布" />
                <Chart id="feedbackVersionChart" size="small" label="本期反馈平台分布" />
              </div>
            </details>
          </Panel>
        </div>
      </Section>
      <Report id="backlog" title="待办与积压"
        note="当前未结事项 · 超过 24 小时计为积压，索引与文件清理从可执行时间起算"
        columns={["事项", "未结数", "积压数", "最早提交距今", "处理入口"]} />
    </>
  );
}

const root = document.getElementById("dashboard-workbench");
createRoot(root).render(<Workbench />);

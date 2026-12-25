"""Generate a self-contained, interactive HTML dashboard from docs/prd/requirements.csv."""
from __future__ import annotations

import argparse
import csv
import json
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parents[2]
DEFAULT_INPUT = REPO_ROOT / "docs" / "prd" / "requirements.csv"
DEFAULT_OUTPUT = REPO_ROOT / "docs" / "prd" / "requirements.html"

FIELD_NAMES = [
    "id",
    "title",
    "type",
    "area",
    "priority",
    "status",
    "progress",
    "source",
    "problem",
    "proposal",
    "acceptance_criteria",
    "dependencies",
    "owner",
    "target_version",
    "implementation_refs",
    "test_refs",
    "detail_doc",
    "updated_at",
    "notes",
]

HTML_TEMPLATE = """<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>Curated 需求台账</title>
<style>
  :root {
    --bg: #f6f7f9;
    --surface: #ffffff;
    --surface-2: #f1f3f6;
    --surface-hover: #f7f9fc;
    --border: #e3e7ee;
    --border-strong: #cdd4e0;
    --text: #161922;
    --text-muted: #5a6375;
    --text-subtle: #858fa3;
    --accent: #2563eb;
    --accent-soft: rgba(37, 99, 235, 0.10);
    --shadow-sm: 0 1px 2px rgba(16, 24, 40, 0.04);
    --shadow-lg: -12px 0 36px rgba(15, 23, 42, 0.14);

    --st-verified: #15803d;
    --st-verified-bg: #dcfce7;
    --st-implemented: #0369a1;
    --st-implemented-bg: #e0f2fe;
    --st-in_progress: #b45309;
    --st-in_progress-bg: #fef3c7;
    --st-planned: #6d28d9;
    --st-planned-bg: #ede9fe;
    --st-specified: #4338ca;
    --st-specified-bg: #e0e7ff;
    --st-idea: #475569;
    --st-idea-bg: #e2e8f0;
    --st-blocked: #b91c1c;
    --st-blocked-bg: #fee2e2;
    --st-released: #047857;
    --st-released-bg: #d1fae5;
    --st-deferred: #64748b;
    --st-deferred-bg: #f1f5f9;
    --st-superseded: #71717a;
    --st-superseded-bg: #f4f4f5;

    --p0: #b91c1c;
    --p0-bg: #fee2e2;
    --p1: #c2410c;
    --p1-bg: #ffedd5;
    --p2: #1d4ed8;
    --p2-bg: #dbeafe;
    --p3: #475569;
    --p3-bg: #e2e8f0;
  }

  [data-theme="dark"] {
    --bg: #0f1116;
    --surface: #161922;
    --surface-2: #1d212d;
    --surface-hover: #212635;
    --border: #262c3b;
    --border-strong: #374056;
    --text: #eef1f7;
    --text-muted: #a2acc2;
    --text-subtle: #6f7a91;
    --accent: #60a5fa;
    --accent-soft: rgba(96, 165, 250, 0.14);
    --shadow-sm: 0 1px 2px rgba(0, 0, 0, 0.28);
    --shadow-lg: -12px 0 40px rgba(0, 0, 0, 0.55);

    --st-verified: #4ade80;
    --st-verified-bg: rgba(34, 197, 94, 0.16);
    --st-implemented: #38bdf8;
    --st-implemented-bg: rgba(14, 165, 233, 0.16);
    --st-in_progress: #fbbf24;
    --st-in_progress-bg: rgba(245, 158, 11, 0.18);
    --st-planned: #a78bfa;
    --st-planned-bg: rgba(139, 92, 246, 0.18);
    --st-specified: #818cf8;
    --st-specified-bg: rgba(99, 102, 241, 0.18);
    --st-idea: #cbd5e1;
    --st-idea-bg: rgba(148, 163, 184, 0.16);
    --st-blocked: #f87171;
    --st-blocked-bg: rgba(239, 68, 68, 0.18);
    --st-released: #34d399;
    --st-released-bg: rgba(16, 185, 129, 0.16);
    --st-deferred: #94a3b8;
    --st-deferred-bg: rgba(100, 116, 139, 0.16);
    --st-superseded: #a1a1aa;
    --st-superseded-bg: rgba(113, 113, 122, 0.18);

    --p0: #fca5a5;
    --p0-bg: rgba(239, 68, 68, 0.20);
    --p1: #fdba74;
    --p1-bg: rgba(249, 115, 22, 0.18);
    --p2: #93c5fd;
    --p2-bg: rgba(59, 130, 246, 0.18);
    --p3: #cbd5e1;
    --p3-bg: rgba(148, 163, 184, 0.16);
  }

  * { box-sizing: border-box; }
  html, body {
    margin: 0;
    padding: 0;
    background: var(--bg);
    color: var(--text);
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
    font-size: 14px;
    line-height: 1.5;
    -webkit-font-smoothing: antialiased;
  }
  button, input, select { font: inherit; color: inherit; }
  .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-variant-numeric: tabular-nums; }
  .tabular { font-variant-numeric: tabular-nums; }

  .container {
    max-width: 1440px;
    margin: 0 auto;
    padding: 20px 24px 48px;
  }

  /* Header */
  .header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 16px;
    margin-bottom: 18px;
  }
  .header-left h1 {
    margin: 0;
    font-size: 20px;
    font-weight: 700;
    letter-spacing: -0.02em;
  }
  .header-meta {
    margin-top: 4px;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    font-size: 12px;
    color: var(--text-muted);
  }
  .meta-pill {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--surface);
    border: 1px solid var(--border);
  }
  .header-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .segmented {
    display: inline-flex;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 2px;
    box-shadow: var(--shadow-sm);
  }
  .segmented button {
    border: 0;
    background: transparent;
    padding: 5px 12px;
    border-radius: 6px;
    font-size: 13px;
    font-weight: 500;
    color: var(--text-muted);
    cursor: pointer;
  }
  .segmented button.active {
    background: var(--accent-soft);
    color: var(--accent);
  }
  .icon-btn {
    height: 33px;
    padding: 0 11px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--surface);
    box-shadow: var(--shadow-sm);
    font-size: 13px;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .icon-btn:hover { border-color: var(--border-strong); background: var(--surface-hover); }

  /* KPI Grid */
  .kpi-grid {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 10px;
    margin-bottom: 12px;
  }
  @media (max-width: 1080px) { .kpi-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
  @media (max-width: 560px) { .kpi-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  .kpi-card {
    text-align: left;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 12px 14px;
    box-shadow: var(--shadow-sm);
    cursor: pointer;
    transition: border-color 0.12s, background-color 0.12s, transform 0.12s;
  }
  .kpi-card:hover { border-color: var(--border-strong); background: var(--surface-hover); }
  .kpi-card.active { border-color: var(--accent); box-shadow: 0 0 0 2px var(--accent-soft); }
  .kpi-label { font-size: 12px; color: var(--text-muted); display: flex; align-items: center; gap: 6px; }
  .kpi-dot { width: 7px; height: 7px; border-radius: 999px; display: inline-block; }
  .kpi-value { margin-top: 4px; font-size: 24px; font-weight: 700; letter-spacing: -0.02em; }
  .kpi-sub { margin-top: 2px; font-size: 11px; color: var(--text-subtle); }

  /* Stacked status bar */
  .dist-bar {
    height: 8px;
    border-radius: 999px;
    overflow: hidden;
    display: flex;
    gap: 2px;
    margin-bottom: 16px;
    background: var(--surface-2);
  }
  .dist-seg { height: 100%; transition: width 0.2s ease; }

  /* Toolbar */
  .toolbar {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 12px;
    padding: 12px 14px;
    margin-bottom: 14px;
    box-shadow: var(--shadow-sm);
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .toolbar-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .search-wrap {
    position: relative;
    flex: 1 1 260px;
    min-width: 220px;
  }
  .search-wrap input {
    width: 100%;
    height: 34px;
    padding: 0 38px 0 11px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--surface-2);
    outline: none;
    font-size: 13px;
  }
  .search-wrap input:focus { border-color: var(--accent); background: var(--surface); }
  .search-kbd {
    position: absolute;
    right: 8px;
    top: 50%;
    transform: translateY(-50%);
    font-size: 11px;
    padding: 1px 6px;
    border-radius: 4px;
    border: 1px solid var(--border-strong);
    color: var(--text-subtle);
    pointer-events: none;
  }
  select.filter-select {
    height: 34px;
    padding: 0 26px 0 10px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--surface-2);
    font-size: 13px;
    cursor: pointer;
    outline: none;
  }
  select.filter-select:focus { border-color: var(--accent); }
  .pills {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .pill-btn {
    border: 1px solid var(--border);
    background: transparent;
    color: var(--text-muted);
    border-radius: 999px;
    padding: 3px 10px;
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .pill-btn:hover { border-color: var(--border-strong); color: var(--text); }
  .pill-btn.active {
    background: var(--accent-soft);
    border-color: var(--accent);
    color: var(--accent);
  }
  .pill-count { opacity: 0.72; font-size: 11px; }
  .toolbar-spacer { flex: 1 1 auto; }
  .result-info { font-size: 12px; color: var(--text-muted); white-space: nowrap; }
  .reset-btn {
    border: 0;
    background: transparent;
    color: var(--accent);
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
    padding: 2px 6px;
    border-radius: 6px;
  }
  .reset-btn:hover { background: var(--accent-soft); }
  .reset-btn[hidden] { display: none; }

  /* Badges */
  .badge {
    display: inline-flex;
    align-items: center;
    padding: 2px 8px;
    border-radius: 999px;
    font-size: 11.5px;
    font-weight: 600;
    white-space: nowrap;
  }
  .badge-neutral {
    background: var(--surface-2);
    color: var(--text-muted);
    border: 1px solid var(--border);
    font-weight: 500;
  }
  .st-verified { color: var(--st-verified); background: var(--st-verified-bg); }
  .st-implemented { color: var(--st-implemented); background: var(--st-implemented-bg); }
  .st-in_progress { color: var(--st-in_progress); background: var(--st-in_progress-bg); }
  .st-planned { color: var(--st-planned); background: var(--st-planned-bg); }
  .st-specified { color: var(--st-specified); background: var(--st-specified-bg); }
  .st-triaged { color: var(--st-planned); background: var(--st-planned-bg); }
  .st-idea { color: var(--st-idea); background: var(--st-idea-bg); }
  .st-blocked { color: var(--st-blocked); background: var(--st-blocked-bg); }
  .st-released { color: var(--st-released); background: var(--st-released-bg); }
  .st-deferred { color: var(--st-deferred); background: var(--st-deferred-bg); }
  .st-rejected { color: var(--st-blocked); background: var(--st-blocked-bg); }
  .st-superseded { color: var(--st-superseded); background: var(--st-superseded-bg); }
  .pri-P0 { color: var(--p0); background: var(--p0-bg); }
  .pri-P1 { color: var(--p1); background: var(--p1-bg); }
  .pri-P2 { color: var(--p2); background: var(--p2-bg); }
  .pri-P3 { color: var(--p3); background: var(--p3-bg); }

  /* Table view */
  .table-wrap {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 12px;
    overflow: hidden;
    box-shadow: var(--shadow-sm);
  }
  .table-scroll { overflow-x: auto; }
  table {
    width: 100%;
    border-collapse: collapse;
    min-width: 820px;
  }
  thead th {
    text-align: left;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--text-muted);
    background: var(--surface-2);
    border-bottom: 1px solid var(--border);
    padding: 9px 12px;
    white-space: nowrap;
  }
  tbody tr {
    border-bottom: 1px solid var(--border);
    cursor: pointer;
    transition: background-color 0.08s;
  }
  tbody tr:last-child { border-bottom: 0; }
  tbody tr:hover { background: var(--surface-hover); }
  tbody tr.selected { background: var(--accent-soft); }
  tbody td {
    padding: 10px 12px;
    vertical-align: middle;
  }
  .cell-title {
    font-weight: 600;
    color: var(--text);
    line-height: 1.35;
  }
  .cell-sub {
    margin-top: 4px;
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
    align-items: center;
  }
  .prog-cell {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 108px;
  }
  .prog-track {
    flex: 1;
    height: 6px;
    border-radius: 999px;
    background: var(--surface-2);
    overflow: hidden;
  }
  .prog-fill { height: 100%; border-radius: 999px; }
  .prog-num { font-size: 12px; color: var(--text-muted); width: 34px; text-align: right; }
  .muted { color: var(--text-muted); font-size: 12.5px; }
  .empty-state {
    padding: 48px 24px;
    text-align: center;
    color: var(--text-muted);
  }

  /* Kanban view */
  .kanban {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(290px, 1fr);
    gap: 12px;
    overflow-x: auto;
    padding-bottom: 10px;
    align-items: start;
  }
  .kanban-col {
    background: var(--surface-2);
    border: 1px solid var(--border);
    border-radius: 12px;
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-height: 76vh;
  }
  .kanban-col-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 2px 4px 6px;
    font-size: 13px;
    font-weight: 600;
  }
  .kanban-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
    overflow-y: auto;
    padding-right: 2px;
  }
  .k-card {
    text-align: left;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 10px 12px;
    box-shadow: var(--shadow-sm);
    cursor: pointer;
    display: flex;
    flex-direction: column;
    gap: 7px;
  }
  .k-card:hover { border-color: var(--border-strong); background: var(--surface-hover); }
  .k-card-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }
  .k-card-title { font-weight: 600; font-size: 13px; line-height: 1.38; color: var(--text); }
  .k-card-foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    font-size: 11.5px;
    color: var(--text-muted);
  }

  /* Drawer */
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgba(10, 14, 24, 0.42);
    z-index: 40;
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.16s ease;
  }
  .backdrop.open { opacity: 1; pointer-events: auto; }
  .drawer {
    position: fixed;
    top: 0;
    right: 0;
    bottom: 0;
    width: min(640px, 100vw);
    background: var(--surface);
    border-left: 1px solid var(--border);
    box-shadow: var(--shadow-lg);
    z-index: 50;
    display: flex;
    flex-direction: column;
    transform: translateX(100%);
    transition: transform 0.2s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .drawer.open { transform: translateX(0); }
  .drawer-head {
    padding: 16px 20px;
    border-bottom: 1px solid var(--border);
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }
  .drawer-id-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-bottom: 6px;
  }
  .drawer-title { margin: 0; font-size: 17px; font-weight: 700; line-height: 1.35; }
  .drawer-nav { display: flex; align-items: center; gap: 4px; flex-shrink: 0; }
  .drawer-body {
    flex: 1;
    overflow-y: auto;
    padding: 18px 20px 28px;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }
  .kv-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px 14px;
    padding: 12px 14px;
    border-radius: 10px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    font-size: 12.5px;
  }
  .kv-label { color: var(--text-subtle); font-size: 11px; margin-bottom: 2px; }
  .kv-val { color: var(--text); font-weight: 500; word-break: break-word; }
  .section h3 {
    margin: 0 0 8px;
    font-size: 12px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--text-muted);
  }
  .section-box {
    margin: 0;
    padding: 11px 13px;
    border-radius: 9px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    white-space: pre-wrap;
    word-break: break-word;
    line-height: 1.55;
    font-size: 13.5px;
  }
  .ac-list {
    margin: 0;
    padding-left: 18px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13px;
  }
  .chip-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    padding: 3px 8px;
    border-radius: 6px;
    border: 1px solid var(--border);
    background: var(--surface-2);
    font-size: 12px;
    word-break: break-all;
  }
  .chip-link {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
    cursor: pointer;
  }
  .chip-link:hover { filter: brightness(0.95); }
</style>
</head>
<body>
<div class="container">
  <header class="header">
    <div class="header-left">
      <h1>Curated 需求台账</h1>
      <div class="header-meta">
        <span class="meta-pill mono">docs/prd/requirements.csv</span>
        <span class="meta-pill tabular" id="meta-count"></span>
        <span class="meta-pill tabular" id="meta-updated"></span>
      </div>
    </div>
    <div class="header-actions">
      <div class="segmented" role="tablist" aria-label="视图切换">
        <button type="button" id="view-table" class="active">表格</button>
        <button type="button" id="view-kanban">看板</button>
      </div>
      <button type="button" class="icon-btn" id="theme-toggle" title="切换主题">🌓 主题</button>
    </div>
  </header>

  <section class="kpi-grid" id="kpi-grid"></section>
  <div class="dist-bar" id="dist-bar" aria-label="状态分布"></div>

  <section class="toolbar">
    <div class="toolbar-row">
      <div class="search-wrap">
        <input id="search-input" type="search" placeholder="搜索 ID、标题、问题、方案、领域、实现路径…" autocomplete="off" />
        <span class="search-kbd mono">/</span>
      </div>
      <select class="filter-select" id="area-select" aria-label="领域筛选">
        <option value="">全部领域</option>
      </select>
      <select class="filter-select" id="type-select" aria-label="类型筛选">
        <option value="">全部类型</option>
      </select>
      <select class="filter-select" id="sort-select" aria-label="排序">
        <option value="id-desc">最新 ID 优先</option>
        <option value="id-asc">ID 升序</option>
        <option value="priority">优先级 P0→P3</option>
        <option value="progress-desc">进度高→低</option>
        <option value="progress-asc">进度低→高</option>
        <option value="updated-desc">最近更新</option>
      </select>
      <span class="toolbar-spacer"></span>
      <span class="result-info tabular" id="result-info"></span>
      <button type="button" class="reset-btn" id="reset-btn" hidden>重置筛选</button>
    </div>
    <div class="toolbar-row">
      <div class="pills" id="status-pills" aria-label="状态筛选"></div>
      <span class="toolbar-spacer"></span>
      <div class="pills" id="priority-pills" aria-label="优先级筛选"></div>
    </div>
  </section>

  <main id="view-root"></main>
</div>

<div class="backdrop" id="backdrop"></div>
<aside class="drawer" id="drawer" role="dialog" aria-modal="true" aria-labelledby="drawer-title">
  <div class="drawer-head">
    <div style="min-width:0">
      <div class="drawer-id-row" id="drawer-badges"></div>
      <h2 class="drawer-title" id="drawer-title"></h2>
    </div>
    <div class="drawer-nav">
      <button type="button" class="icon-btn" id="prev-btn" title="上一条 (←)">↑</button>
      <button type="button" class="icon-btn" id="next-btn" title="下一条 (→)">↓</button>
      <button type="button" class="icon-btn" id="close-btn" title="关闭 (Esc)">✕</button>
    </div>
  </div>
  <div class="drawer-body" id="drawer-body"></div>
</aside>

<script id="requirements-data" type="application/json">__REQUIREMENTS_JSON__</script>
<script>
(() => {
  const DATA = JSON.parse(document.getElementById("requirements-data").textContent || "[]");
  const BY_ID = new Map(DATA.map((r) => [r.id, r]));

  const STATUS_META = {
    in_progress: { label: "进行中", color: "var(--st-in_progress)" },
    implemented: { label: "已实现", color: "var(--st-implemented)" },
    verified: { label: "已验收", color: "var(--st-verified)" },
    released: { label: "已发布", color: "var(--st-released)" },
    planned: { label: "已规划", color: "var(--st-planned)" },
    specified: { label: "已细化", color: "var(--st-specified)" },
    triaged: { label: "已分诊", color: "var(--st-planned)" },
    idea: { label: "想法", color: "var(--st-idea)" },
    blocked: { label: "阻塞", color: "var(--st-blocked)" },
    deferred: { label: "暂缓", color: "var(--st-deferred)" },
    rejected: { label: "已拒绝", color: "var(--st-blocked)" },
    superseded: { label: "已替代", color: "var(--st-superseded)" },
  };
  const STATUS_ORDER = [
    "in_progress",
    "implemented",
    "planned",
    "specified",
    "triaged",
    "idea",
    "blocked",
    "verified",
    "released",
    "deferred",
    "superseded",
    "rejected",
  ];
  const PRIORITY_ORDER = ["P0", "P1", "P2", "P3"];
  const PRIORITY_RANK = { P0: 0, P1: 1, P2: 2, P3: 3 };

  const state = {
    view: "table",
    q: "",
    status: "",
    statusGroup: "",
    priority: "",
    area: "",
    type: "",
    sort: "id-desc",
    selectedId: null,
  };

  const els = {
    metaCount: document.getElementById("meta-count"),
    metaUpdated: document.getElementById("meta-updated"),
    kpiGrid: document.getElementById("kpi-grid"),
    distBar: document.getElementById("dist-bar"),
    search: document.getElementById("search-input"),
    areaSelect: document.getElementById("area-select"),
    typeSelect: document.getElementById("type-select"),
    sortSelect: document.getElementById("sort-select"),
    statusPills: document.getElementById("status-pills"),
    priorityPills: document.getElementById("priority-pills"),
    resultInfo: document.getElementById("result-info"),
    resetBtn: document.getElementById("reset-btn"),
    viewRoot: document.getElementById("view-root"),
    viewTable: document.getElementById("view-table"),
    viewKanban: document.getElementById("view-kanban"),
    themeToggle: document.getElementById("theme-toggle"),
    backdrop: document.getElementById("backdrop"),
    drawer: document.getElementById("drawer"),
    drawerBadges: document.getElementById("drawer-badges"),
    drawerTitle: document.getElementById("drawer-title"),
    drawerBody: document.getElementById("drawer-body"),
    prevBtn: document.getElementById("prev-btn"),
    nextBtn: document.getElementById("next-btn"),
    closeBtn: document.getElementById("close-btn"),
  };

  function escapeHtml(value) {
    return String(value ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  const TYPE_META = {
    feature: "功能",
    bug: "缺陷",
    ux: "体验",
    refactor: "重构",
    docs: "文档",
    ops: "工程运维",
  };
  const SOURCE_META = {
    "user-request": "用户需求",
    "project-audit": "项目审计",
    "user-idea": "用户想法",
  };
  const OWNER_META = {
    maintainer: "维护者",
  };
  const AREA_META = {
    "ai-agent": "AI 代理",
    architecture: "系统架构",
    "auth-security": "认证安全",
    "book-libraries": "漫画与写真库",
    "comic-library": "漫画库",
    "continuous-integration": "持续集成",
    "data-integrity": "数据完整性",
    "data-longevity": "数据长存",
    "dependency-security": "依赖安全",
    "desktop-playback": "桌面端播放",
    "frontend-auth": "前端认证",
    "frontend-performance": "前端性能",
    "frontend-runtime": "前端运行时",
    "installer": "安装程序",
    "library-browse": "资料库浏览",
    "media-import": "媒体导入",
    "message-center": "消息中心",
    "metadata": "元数据",
    "metadata-repair": "元数据修复",
    "metadata-scrape": "元数据刮削",
    "mobile-library": "移动端资料库",
    "mobile-playback": "移动端播放",
    "mobile-ui": "移动端界面",
    "movie-import": "影片导入",
    "movie-library": "影片库",
    "movie-playback": "影片播放",
    "network-security": "网络安全",
    "personalization": "个性化",
    "photo-library": "写真库",
    "product-process": "产品流程",
    "release": "发布打包",
    "release-security": "发布安全",
    "settings-library": "设置与资料库",
    "task-center": "任务中心",
    "wishlist": "愿望单",
  };
  function statusLabel(status) {
    return STATUS_META[status]?.label || status || "未知";
  }

  function typeLabel(type) {
    return TYPE_META[type] || type || "—";
  }

  function areaLabel(area) {
    return AREA_META[area] || area || "—";
  }

  function sourceLabel(source) {
    return SOURCE_META[source] || source || "—";
  }

  function ownerLabel(owner) {
    return OWNER_META[owner] || owner || "—";
  }

  function statusColor(status) {
    return STATUS_META[status]?.color || "var(--text-muted)";
  }

  function idNumber(id) {
    const m = /(\\d+)/.exec(id || "");
    return m ? Number(m[1]) : 0;
  }

  function splitSemicolon(value) {
    return String(value || "")
      .split(";")
      .map((s) => s.trim())
      .filter(Boolean);
  }

  function applyTheme(theme) {
    document.documentElement.setAttribute("data-theme", theme);
    localStorage.setItem("curated-prd-theme", theme);
    els.themeToggle.textContent = theme === "dark" ? "☀️ 浅色" : "🌙 深色";
  }

  const savedTheme = localStorage.getItem("curated-prd-theme");
  const initialTheme = savedTheme || (window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
  applyTheme(initialTheme);

  const countsByStatus = {};
  const countsByPriority = {};
  const areas = new Set();
  const types = new Set();
  let maxUpdated = "";
  let totalProgress = 0;

  for (const row of DATA) {
    countsByStatus[row.status] = (countsByStatus[row.status] || 0) + 1;
    countsByPriority[row.priority] = (countsByPriority[row.priority] || 0) + 1;
    if (row.area) areas.add(row.area);
    if (row.type) types.add(row.type);
    if (row.updated_at && row.updated_at > maxUpdated) maxUpdated = row.updated_at;
    totalProgress += Number(row.progress) || 0;
  }

  const avgProgress = DATA.length ? Math.round(totalProgress / DATA.length) : 0;
  els.metaCount.textContent = `共 ${DATA.length} 条`;
  els.metaUpdated.textContent = maxUpdated ? `最近更新 ${maxUpdated}` : "无日期";

  for (const area of [...areas].sort((a, b) => areaLabel(a).localeCompare(areaLabel(b), "zh-CN"))) {
    const opt = document.createElement("option");
    opt.value = area;
    opt.textContent = areaLabel(area);
    els.areaSelect.appendChild(opt);
  }
  for (const type of [...types].sort((a, b) => typeLabel(a).localeCompare(typeLabel(b), "zh-CN"))) {
    const opt = document.createElement("option");
    opt.value = type;
    opt.textContent = typeLabel(type);
    els.typeSelect.appendChild(opt);
  }

  function renderKPIs() {
    const backlogCount = (countsByStatus.planned || 0) + (countsByStatus.specified || 0) + (countsByStatus.triaged || 0) + (countsByStatus.idea || 0);
    const cards = [
      { key: "all", label: "全部需求", value: DATA.length, sub: `P0: ${countsByPriority.P0 || 0} · P1: ${countsByPriority.P1 || 0}`, dot: "var(--accent)", active: !state.status && !state.statusGroup },
      { key: "verified", label: "已验收", value: (countsByStatus.verified || 0) + (countsByStatus.released || 0), sub: "含已发布", dot: "var(--st-verified)", active: state.status === "verified" },
      { key: "implemented", label: "已实现", value: countsByStatus.implemented || 0, sub: "待验收 / 真机测试", dot: "var(--st-implemented)", active: state.status === "implemented" },
      { key: "in_progress", label: "进行中", value: countsByStatus.in_progress || 0, sub: "当前推进中", dot: "var(--st-in_progress)", active: state.status === "in_progress" },
      { key: "backlog", label: "待开工 / 想法", value: backlogCount, sub: `已规划 ${countsByStatus.planned || 0} · 想法 ${countsByStatus.idea || 0}`, dot: "var(--st-planned)", active: state.statusGroup === "backlog" },
      { key: "avg", label: "平均进度", value: `${avgProgress}%`, sub: `已验收占比 ${DATA.length ? Math.round(((countsByStatus.verified || 0) / DATA.length) * 100) : 0}%`, dot: "var(--text-subtle)", active: false },
    ];
    els.kpiGrid.innerHTML = cards
      .map(
        (c) => `
        <button type="button" class="kpi-card ${c.active ? "active" : ""}" data-kpi="${escapeHtml(c.key)}">
          <div class="kpi-label"><span class="kpi-dot" style="background:${c.dot}"></span>${escapeHtml(c.label)}</div>
          <div class="kpi-value tabular">${escapeHtml(c.value)}</div>
          <div class="kpi-sub">${escapeHtml(c.sub)}</div>
        </button>`,
      )
      .join("");

    els.kpiGrid.querySelectorAll("[data-kpi]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const key = btn.getAttribute("data-kpi");
        if (key === "avg") return;
        const prevGroup = state.statusGroup;
        state.statusGroup = "";
        if (key === "all") {
          state.status = "";
        } else if (key === "backlog") {
          state.status = "";
          state.statusGroup = prevGroup === "backlog" ? "" : "backlog";
        } else {
          state.status = state.status === key ? "" : key;
        }
        render();
      });
    });

    const ordered = STATUS_ORDER.filter((s) => countsByStatus[s]);
    els.distBar.innerHTML = ordered
      .map((s) => {
        const pct = (countsByStatus[s] / Math.max(DATA.length, 1)) * 100;
        return `<div class="dist-seg" style="width:${pct.toFixed(2)}%;background:${statusColor(s)}" title="${escapeHtml(statusLabel(s))} (${s}): ${countsByStatus[s]}"></div>`;
      })
      .join("");
  }

  function renderFilterPills() {
    const presentStatuses = STATUS_ORDER.filter((s) => countsByStatus[s]);
    els.statusPills.innerHTML = [
      `<button type="button" class="pill-btn ${!state.status && !state.statusGroup ? "active" : ""}" data-status="">全部 <span class="pill-count">${DATA.length}</span></button>`,
      ...presentStatuses.map(
        (s) =>
          `<button type="button" class="pill-btn ${state.status === s ? "active" : ""}" data-status="${escapeHtml(s)}">${escapeHtml(statusLabel(s))} <span class="pill-count">${countsByStatus[s]}</span></button>`,
      ),
    ].join("");
    els.statusPills.querySelectorAll("[data-status]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.statusGroup = "";
        state.status = btn.getAttribute("data-status") || "";
        render();
      });
    });

    const presentPriorities = PRIORITY_ORDER.filter((p) => countsByPriority[p]);
    els.priorityPills.innerHTML = [
      `<button type="button" class="pill-btn ${!state.priority ? "active" : ""}" data-priority="">全部级别</button>`,
      ...presentPriorities.map(
        (p) =>
          `<button type="button" class="pill-btn ${state.priority === p ? "active" : ""}" data-priority="${escapeHtml(p)}">${escapeHtml(p)} <span class="pill-count">${countsByPriority[p]}</span></button>`,
      ),
    ].join("");
    els.priorityPills.querySelectorAll("[data-priority]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const next = btn.getAttribute("data-priority") || "";
        state.priority = state.priority === next ? "" : next;
        render();
      });
    });
  }

  function getFiltered() {
    const q = state.q.trim().toLowerCase();
    const list = DATA.filter((r) => {
      if (state.status && r.status !== state.status) return false;
      if (state.statusGroup === "backlog" && !["planned", "specified", "triaged", "idea"].includes(r.status)) return false;
      if (state.priority && r.priority !== state.priority) return false;
      if (state.area && r.area !== state.area) return false;
      if (state.type && r.type !== state.type) return false;
      if (q) {
        const hay = [
          r.id,
          r.title,
          r.area,
          areaLabel(r.area),
          r.type,
          typeLabel(r.type),
          r.status,
          statusLabel(r.status),
          r.priority,
          r.problem,
          r.proposal,
          r.notes,
          r.target_version,
          r.implementation_refs,
          r.detail_doc,
        ]
          .join("\\n")
          .toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });

    list.sort((a, b) => {
      switch (state.sort) {
        case "id-asc":
          return idNumber(a.id) - idNumber(b.id);
        case "priority":
          return (PRIORITY_RANK[a.priority] ?? 9) - (PRIORITY_RANK[b.priority] ?? 9) || idNumber(b.id) - idNumber(a.id);
        case "progress-desc":
          return b.progress - a.progress || idNumber(b.id) - idNumber(a.id);
        case "progress-asc":
          return a.progress - b.progress || idNumber(b.id) - idNumber(a.id);
        case "updated-desc":
          return String(b.updated_at || "").localeCompare(String(a.updated_at || "")) || idNumber(b.id) - idNumber(a.id);
        case "id-desc":
        default:
          return idNumber(b.id) - idNumber(a.id);
      }
    });
    return list;
  }

  function renderTable(rows) {
    if (!rows.length) {
      els.viewRoot.innerHTML = `<div class="table-wrap empty-state">没有匹配筛选条件的需求</div>`;
      return;
    }
    const body = rows
      .map(
        (r) => `
        <tr data-req-id="${escapeHtml(r.id)}" class="${state.selectedId === r.id ? "selected" : ""}">
          <td class="mono" style="white-space:nowrap;font-weight:600">${escapeHtml(r.id)}</td>
          <td>
            <div class="cell-title">${escapeHtml(r.title)}</div>
            <div class="cell-sub">
              ${r.area ? `<span class="badge badge-neutral">${escapeHtml(areaLabel(r.area))}</span>` : ""}
              ${r.type ? `<span class="badge badge-neutral">${escapeHtml(typeLabel(r.type))}</span>` : ""}
              ${r.detail_doc ? `<span class="muted mono">${escapeHtml(r.detail_doc.split("/").pop())}</span>` : ""}
            </div>
          </td>
          <td><span class="badge pri-${escapeHtml(r.priority)}">${escapeHtml(r.priority)}</span></td>
          <td><span class="badge st-${escapeHtml(r.status)}">${escapeHtml(statusLabel(r.status))}</span></td>
          <td>
            <div class="prog-cell">
              <div class="prog-track"><div class="prog-fill" style="width:${r.progress}%;background:${statusColor(r.status)}"></div></div>
              <span class="prog-num tabular">${r.progress}%</span>
            </div>
          </td>
          <td class="muted">${escapeHtml(r.target_version || "—")}</td>
          <td class="muted mono" style="white-space:nowrap">${escapeHtml(r.updated_at || "—")}</td>
        </tr>`,
      )
      .join("");
    els.viewRoot.innerHTML = `
      <div class="table-wrap">
        <div class="table-scroll">
          <table>
            <thead>
              <tr>
                <th>ID</th>
                <th>标题 / 领域</th>
                <th>级别</th>
                <th>状态</th>
                <th>进度</th>
                <th>目标版本</th>
                <th>更新日期</th>
              </tr>
            </thead>
            <tbody>${body}</tbody>
          </table>
        </div>
      </div>`;
    els.viewRoot.querySelectorAll("[data-req-id]").forEach((rowEl) => {
      rowEl.addEventListener("click", () => openDrawer(rowEl.getAttribute("data-req-id")));
    });
  }

  function renderKanban(rows) {
    if (!rows.length) {
      els.viewRoot.innerHTML = `<div class="table-wrap empty-state">没有匹配筛选条件的需求</div>`;
      return;
    }
    const grouped = new Map();
    for (const s of STATUS_ORDER) grouped.set(s, []);
    for (const r of rows) {
      if (!grouped.has(r.status)) grouped.set(r.status, []);
      grouped.get(r.status).push(r);
    }
    const cols = [...grouped.entries()].filter(([, items]) => items.length > 0);
    els.viewRoot.innerHTML = `<div class="kanban">${cols
      .map(
        ([status, items]) => `
        <div class="kanban-col">
          <div class="kanban-col-head">
            <span class="badge st-${escapeHtml(status)}">${escapeHtml(statusLabel(status))}</span>
            <span class="muted tabular">${items.length}</span>
          </div>
          <div class="kanban-list">
            ${items
              .map(
                (r) => `
              <button type="button" class="k-card" data-req-id="${escapeHtml(r.id)}">
                <div class="k-card-top">
                  <span class="mono" style="font-size:12px;font-weight:600;color:var(--text-muted)">${escapeHtml(r.id)}</span>
                  <span class="badge pri-${escapeHtml(r.priority)}">${escapeHtml(r.priority)}</span>
                </div>
                <div class="k-card-title">${escapeHtml(r.title)}</div>
                <div class="prog-track"><div class="prog-fill" style="width:${r.progress}%;background:${statusColor(r.status)}"></div></div>
                <div class="k-card-foot">
                  <span>${escapeHtml(areaLabel(r.area))}</span>
                  <span class="tabular">${r.progress}%</span>
                </div>
              </button>`,
              )
              .join("")}
          </div>
        </div>`,
      )
      .join("")}</div>`;
    els.viewRoot.querySelectorAll("[data-req-id]").forEach((card) => {
      card.addEventListener("click", () => openDrawer(card.getAttribute("data-req-id")));
    });
  }

  let currentFiltered = [];

  function openDrawer(id) {
    const req = BY_ID.get(id);
    if (!req) return;
    state.selectedId = id;
    els.drawerBadges.innerHTML = `
      <span class="badge badge-neutral mono">${escapeHtml(req.id)}</span>
      <span class="badge st-${escapeHtml(req.status)}">${escapeHtml(statusLabel(req.status))}</span>
      <span class="badge pri-${escapeHtml(req.priority)}">${escapeHtml(req.priority)}</span>
      ${req.type ? `<span class="badge badge-neutral">${escapeHtml(typeLabel(req.type))}</span>` : ""}
      ${req.area ? `<span class="badge badge-neutral">${escapeHtml(areaLabel(req.area))}</span>` : ""}
    `;
    els.drawerTitle.textContent = req.title;

    const acItems = splitSemicolon(req.acceptance_criteria);
    const depItems = splitSemicolon(req.dependencies);
    const implItems = splitSemicolon(req.implementation_refs);
    const testItems = splitSemicolon(req.test_refs);

    const sections = [];
    sections.push(`
      <div class="kv-grid">
        <div><div class="kv-label">进度</div><div class="kv-val tabular">${req.progress}%</div></div>
        <div><div class="kv-label">目标版本</div><div class="kv-val">${escapeHtml(req.target_version || "—")}</div></div>
        <div><div class="kv-label">来源</div><div class="kv-val">${escapeHtml(sourceLabel(req.source))}</div></div>
        <div><div class="kv-label">更新日期</div><div class="kv-val mono">${escapeHtml(req.updated_at || "—")}</div></div>
        <div><div class="kv-label">负责人</div><div class="kv-val">${escapeHtml(ownerLabel(req.owner))}</div></div>
        <div><div class="kv-label">详情文档</div><div class="kv-val mono">${escapeHtml(req.detail_doc || "—")}</div></div>
      </div>`);
    if (req.problem) {
      sections.push(`<div class="section"><h3>背景问题</h3><p class="section-box">${escapeHtml(req.problem)}</p></div>`);
    }
    if (req.proposal) {
      sections.push(`<div class="section"><h3>方案摘要</h3><p class="section-box">${escapeHtml(req.proposal)}</p></div>`);
    }
    if (acItems.length) {
      sections.push(`<div class="section"><h3>验收标准 (${acItems.length})</h3><ul class="ac-list">${acItems.map((i) => `<li>${escapeHtml(i)}</li>`).join("")}</ul></div>`);
    }
    if (depItems.length) {
      sections.push(
        `<div class="section"><h3>依赖项</h3><div class="chip-list">${depItems
          .map((d) =>
            BY_ID.has(d)
              ? `<button type="button" class="chip chip-link mono" data-jump-id="${escapeHtml(d)}">${escapeHtml(d)}</button>`
              : `<span class="chip mono">${escapeHtml(d)}</span>`,
          )
          .join("")}</div></div>`,
      );
    }
    if (implItems.length) {
      sections.push(`<div class="section"><h3>实现引用 (${implItems.length})</h3><div class="chip-list">${implItems.map((i) => `<span class="chip mono">${escapeHtml(i)}</span>`).join("")}</div></div>`);
    }
    if (testItems.length) {
      sections.push(`<div class="section"><h3>测试验证</h3><div class="chip-list">${testItems.map((i) => `<span class="chip mono">${escapeHtml(i)}</span>`).join("")}</div></div>`);
    }
    if (req.notes) {
      sections.push(`<div class="section"><h3>备注</h3><p class="section-box">${escapeHtml(req.notes)}</p></div>`);
    }

    els.drawerBody.innerHTML = sections.join("");
    els.drawerBody.querySelectorAll("[data-jump-id]").forEach((btn) => {
      btn.addEventListener("click", () => openDrawer(btn.getAttribute("data-jump-id")));
    });

    const idx = currentFiltered.findIndex((r) => r.id === id);
    els.prevBtn.disabled = idx <= 0;
    els.nextBtn.disabled = idx < 0 || idx >= currentFiltered.length - 1;

    els.backdrop.classList.add("open");
    els.drawer.classList.add("open");
    els.drawerBody.scrollTop = 0;
    renderSelectionHighlight();
  }

  function closeDrawer() {
    state.selectedId = null;
    els.backdrop.classList.remove("open");
    els.drawer.classList.remove("open");
    renderSelectionHighlight();
  }

  function renderSelectionHighlight() {
    els.viewRoot.querySelectorAll("tbody tr[data-req-id]").forEach((tr) => {
      tr.classList.toggle("selected", tr.getAttribute("data-req-id") === state.selectedId);
    });
  }

  function navigateDrawer(delta) {
    if (!state.selectedId) return;
    const idx = currentFiltered.findIndex((r) => r.id === state.selectedId);
    const next = currentFiltered[idx + delta];
    if (next) openDrawer(next.id);
  }

  function render() {
    renderKPIs();
    renderFilterPills();
    currentFiltered = getFiltered();
    els.resultInfo.textContent = `显示 ${currentFiltered.length} / ${DATA.length} 条`;
    const dirty = Boolean(state.q || state.status || state.statusGroup || state.priority || state.area || state.type);
    els.resetBtn.hidden = !dirty;
    els.viewTable.classList.toggle("active", state.view === "table");
    els.viewKanban.classList.toggle("active", state.view === "kanban");
    if (state.view === "table") renderTable(currentFiltered);
    else renderKanban(currentFiltered);
  }

  els.search.addEventListener("input", (e) => {
    state.q = e.target.value;
    render();
  });
  els.areaSelect.addEventListener("change", (e) => {
    state.area = e.target.value;
    render();
  });
  els.typeSelect.addEventListener("change", (e) => {
    state.type = e.target.value;
    render();
  });
  els.sortSelect.addEventListener("change", (e) => {
    state.sort = e.target.value;
    render();
  });
  els.resetBtn.addEventListener("click", () => {
    state.q = "";
    state.status = "";
    state.statusGroup = "";
    state.priority = "";
    state.area = "";
    state.type = "";
    els.search.value = "";
    els.areaSelect.value = "";
    els.typeSelect.value = "";
    render();
  });
  els.viewTable.addEventListener("click", () => { state.view = "table"; render(); });
  els.viewKanban.addEventListener("click", () => { state.view = "kanban"; render(); });
  els.themeToggle.addEventListener("click", () => {
    const cur = document.documentElement.getAttribute("data-theme") === "dark" ? "dark" : "light";
    applyTheme(cur === "dark" ? "light" : "dark");
  });
  els.backdrop.addEventListener("click", closeDrawer);
  els.closeBtn.addEventListener("click", closeDrawer);
  els.prevBtn.addEventListener("click", () => navigateDrawer(-1));
  els.nextBtn.addEventListener("click", () => navigateDrawer(1));

  document.addEventListener("keydown", (e) => {
    if (e.key === "/" && document.activeElement !== els.search && !e.metaKey && !e.ctrlKey && !e.altKey) {
      e.preventDefault();
      els.search.focus();
      return;
    }
    if (!state.selectedId) return;
    if (e.key === "Escape") closeDrawer();
    else if (e.key === "ArrowLeft" || e.key === "ArrowUp") {
      if (document.activeElement?.tagName !== "INPUT") navigateDrawer(-1);
    } else if (e.key === "ArrowRight" || e.key === "ArrowDown") {
      if (document.activeElement?.tagName !== "INPUT") navigateDrawer(1);
    }
  });

  render();
})();
</script>
</body>
</html>
"""


def parse_progress(raw: str | None) -> int:
    text = (raw or "").strip()
    if not text:
        return 0
    try:
        value = int(float(text))
    except ValueError:
        return 0
    return max(0, min(100, value))


def load_requirements(csv_path: Path) -> list[dict[str, object]]:
    with csv_path.open("r", encoding="utf-8-sig", newline="") as handle:
        reader = csv.DictReader(handle)
        missing = [name for name in FIELD_NAMES if name not in (reader.fieldnames or [])]
        if missing:
            raise ValueError(f"Missing CSV columns: {', '.join(missing)}")
        rows: list[dict[str, object]] = []
        for raw in reader:
            row: dict[str, object] = {}
            for name in FIELD_NAMES:
                row[name] = parse_progress(raw.get(name)) if name == "progress" else (raw.get(name) or "").strip()
            rows.append(row)
    return rows


def render_html(csv_path: Path) -> str:
    rows = load_requirements(csv_path)
    payload = json.dumps(rows, ensure_ascii=False, separators=(",", ":")).replace("</", "<\\/")
    return HTML_TEMPLATE.replace("__REQUIREMENTS_JSON__", payload)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Render docs/prd/requirements.csv as a self-contained HTML dashboard.")
    parser.add_argument("--input", type=Path, default=DEFAULT_INPUT, help="Path to requirements.csv")
    parser.add_argument("--output", type=Path, default=DEFAULT_OUTPUT, help="Path to output HTML file")
    parser.add_argument("--check", action="store_true", help="Exit 1 if output HTML is missing or out of sync")
    args = parser.parse_args(argv)

    rendered = render_html(args.input)
    if args.check:
        if not args.output.exists():
            print(f"OUT OF DATE: {args.output} does not exist")
            return 1
        existing = args.output.read_text(encoding="utf-8")
        if existing != rendered:
            print(f"OUT OF DATE: {args.output} differs from {args.input}")
            return 1
        print(f"OK: {args.output} is up to date")
        return 0

    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(rendered, encoding="utf-8")
    print(f"WROTE: {args.output}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

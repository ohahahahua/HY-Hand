package mock

// DeepResearchMock 提供 Deep Research API 的模拟数据

// ============================================
// 1. 启动研究任务 - 请求
// ============================================
const StartResearchRequest = `{
  "input": "研究2025年中国新能源汽车市场竞争格局",
  "agent": "deep-research-pro-preview-12-2025",
  "background": true,
  "stream": true,
  "agent_config": {
    "type": "deep-research",
    "thinking_summaries": "auto"
  }
}`

// ============================================
// 2. 启动研究任务 - 响应
// ============================================
const StartResearchResponse = `{
  "id": "interaction_abc123xyz789",
  "status": "in_progress",
  "created_at": "2025-02-05T10:30:00Z"
}`

// ============================================
// 3. 轮询状态 - 进行中（含思考过程）
// ============================================
const PollingInProgressResponse = `{
  "id": "interaction_abc123xyz789",
  "status": "in_progress",
  "created_at": "2025-02-05T10:30:00Z",
  "updated_at": "2025-02-05T10:32:15Z",
  "progress": {
    "current_step": "searching",
    "steps_completed": 3,
    "total_steps_estimate": 8,
    "percentage": 37
  },
  "thinking_summaries": [
    {
      "timestamp": "2025-02-05T10:30:05Z",
      "content": "开始分析研究主题：2025年中国新能源汽车市场。确定需要调研的关键维度：市场规模、主要玩家、技术趋势、政策环境。"
    },
    {
      "timestamp": "2025-02-05T10:30:45Z",
      "content": "正在搜索最新的市场数据。发现2025年1月中国新能源汽车销量达到120万辆，同比增长35%。"
    },
    {
      "timestamp": "2025-02-05T10:31:30Z",
      "content": "识别主要竞争者：比亚迪、特斯拉中国、蔚来、小鹏、理想、华为问界。正在深入调研各家市场份额和产品策略。"
    },
    {
      "timestamp": "2025-02-05T10:32:10Z",
      "content": "发现重要政策信息：2025年新能源汽车补贴政策调整，购置税减免延续至2027年。正在分析政策对市场的影响。"
    }
  ]
}`

// ============================================
// 4. 轮询状态 - 完成（含完整报告）
// ============================================
const PollingCompletedResponse = `{
  "id": "interaction_abc123xyz789",
  "status": "completed",
  "created_at": "2025-02-05T10:30:00Z",
  "completed_at": "2025-02-05T10:38:42Z",
  "duration_seconds": 522,
  "outputs": [
    {
      "type": "text",
      "text": "# 2025年中国新能源汽车市场竞争格局研究报告\n\n## 执行摘要\n\n2025年中国新能源汽车市场延续高速增长态势，1月销量达到120万辆，同比增长35%。市场竞争格局呈现\"一超多强\"态势，比亚迪以32%市场份额稳居榜首，特斯拉中国、蔚来、小鹏、理想、华为问界等形成第二梯队。\n\n## 1. 市场规模与增长\n\n### 1.1 整体市场表现\n\n- **2025年1月销量**：120万辆，同比+35%\n- **渗透率**：新能源汽车占乘用车销量的45%\n- **全年预测**：预计2025年全年销量将达到1500万辆\n\n### 1.2 细分市场分析\n\n| 细分市场 | 销量(万辆) | 同比增长 | 市场份额 |\n|---------|-----------|---------|----------|\n| 纯电动(BEV) | 78 | +28% | 65% |\n| 插电混动(PHEV) | 35 | +52% | 29% |\n| 增程式(EREV) | 7 | +85% | 6% |\n\n## 2. 竞争格局分析\n\n### 2.1 市场份额排名（2025年1月）\n\n| 排名 | 品牌 | 销量(万辆) | 市场份额 | 同比变化 |\n|-----|------|-----------|---------|----------|\n| 1 | 比亚迪 | 38.4 | 32.0% | +2.5pp |\n| 2 | 特斯拉中国 | 12.0 | 10.0% | -1.2pp |\n| 3 | 华为问界 | 9.6 | 8.0% | +3.8pp |\n| 4 | 理想汽车 | 7.2 | 6.0% | +0.5pp |\n| 5 | 蔚来汽车 | 6.0 | 5.0% | -0.3pp |\n| 6 | 小鹏汽车 | 4.8 | 4.0% | +0.8pp |\n| 其他 | - | 42.0 | 35.0% | - |\n\n### 2.2 竞争态势分析\n\n**比亚迪**：凭借垂直整合优势和全价位产品矩阵，继续扩大领先优势。刀片电池和DM-i超级混动技术构成核心竞争力。\n\n**华为问界**：增长最为迅猛，问界M9成为爆款。华为智能座舱和智能驾驶技术吸引大量消费者。\n\n**特斯拉中国**：面临本土品牌激烈竞争，市场份额小幅下滑，但仍保持高端纯电市场领导地位。\n\n**蔚小理**：差异化竞争策略明显。蔚来主打换电和高端服务，理想聚焦增程式家庭用车，小鹏强调智能驾驶技术。\n\n## 3. 技术趋势\n\n### 3.1 电池技术\n\n- **固态电池**：多家企业计划2025年量产半固态电池\n- **800V高压平台**：成为中高端车型标配\n- **钠离子电池**：开始在A00级车型商用\n\n### 3.2 智能驾驶\n\n- **城市NOA**：头部品牌加速城市智能驾驶落地\n- **端到端大模型**：成为智驾技术新方向\n- **激光雷达**：中高端车型标配率超过60%\n\n## 4. 政策环境\n\n### 4.1 支持政策\n\n- 新能源汽车购置税减免延续至2027年\n- 充电基础设施建设补贴持续\n- 多地出台以旧换新补贴政策\n\n### 4.2 监管趋势\n\n- 数据安全法规趋严\n- 智能驾驶准入管理规范出台\n- 动力电池回收利用政策完善\n\n## 5. 未来展望\n\n### 5.1 市场预测\n\n- 2025年全年销量预计达到1500万辆\n- 渗透率有望突破50%\n- 出口市场将继续快速增长\n\n### 5.2 竞争预判\n\n- 价格战将持续，但从\"内卷\"转向\"价值竞争\"\n- 智能化成为差异化竞争关键\n- 行业整合加速，部分二三线品牌面临生存压力\n\n---\n\n*报告生成时间：2025年2月5日*\n*数据来源：中国汽车工业协会、乘联会、企业公告、行业研究报告*"
    }
  ],
  "citations": [
    {
      "index": 1,
      "url": "https://www.caam.org.cn/news/2025/02/01/sales-report",
      "title": "2025年1月汽车工业产销情况 - 中国汽车工业协会",
      "snippet": "2025年1月，新能源汽车产销分别完成125万辆和120万辆..."
    },
    {
      "index": 2,
      "url": "https://www.cpca.org.cn/data/2025/01/monthly",
      "title": "2025年1月乘用车市场分析 - 乘联会",
      "snippet": "1月新能源乘用车零售销量达到120万辆，渗透率达到45%..."
    },
    {
      "index": 3,
      "url": "https://www.byd.com/news/2025/02/sales",
      "title": "比亚迪2025年1月销量公告",
      "snippet": "比亚迪1月新能源汽车销量38.4万辆，同比增长62%..."
    },
    {
      "index": 4,
      "url": "https://www.gov.cn/policy/2024/12/new-energy-vehicle",
      "title": "关于延续新能源汽车购置税减免政策的公告",
      "snippet": "为支持新能源汽车产业发展，购置税减免政策延续至2027年12月31日..."
    }
  ],
  "usage": {
    "input_tokens": 285420,
    "output_tokens": 62150,
    "cached_input_tokens": 178920,
    "search_queries": 86,
    "urls_read": 124
  }
}`

// ============================================
// 5. 轮询状态 - 失败
// ============================================
const PollingFailedResponse = `{
  "id": "interaction_abc123xyz789",
  "status": "failed",
  "created_at": "2025-02-05T10:30:00Z",
  "failed_at": "2025-02-05T10:35:22Z",
  "error": {
    "code": "RESEARCH_TIMEOUT",
    "message": "Research task exceeded maximum allowed duration",
    "details": "The research task took longer than the 60-minute limit"
  }
}`

// ============================================
// 6. 流式事件示例
// ============================================
const StreamEvents = `
event: interaction.start
data: {"event_type":"interaction.start","event_id":"evt_001","interaction":{"id":"interaction_abc123xyz789","status":"in_progress"}}

event: content.delta
data: {"event_type":"content.delta","event_id":"evt_002","delta":{"type":"thought_summary","content":{"text":"开始分析研究主题：2025年中国新能源汽车市场..."}}}

event: content.delta
data: {"event_type":"content.delta","event_id":"evt_003","delta":{"type":"thought_summary","content":{"text":"正在搜索最新的市场数据..."}}}

event: content.delta
data: {"event_type":"content.delta","event_id":"evt_010","delta":{"type":"text","text":"# 2025年中国新能源汽车市场竞争格局研究报告\n\n"}}

event: content.delta
data: {"event_type":"content.delta","event_id":"evt_011","delta":{"type":"text","text":"## 执行摘要\n\n2025年中国新能源汽车市场延续高速增长态势..."}}

event: interaction.complete
data: {"event_type":"interaction.complete","event_id":"evt_final","interaction":{"id":"interaction_abc123xyz789","status":"completed"}}
`

# Amazon 女士阔腿牛仔裤竞品 MCP

本地运行四个只读工具。按 [演示 SOP](SOP.md) 采集一次，将 `snapshot_id` 传给对比工具，再检索[选码规则](fit_rules.json)。评论分析可选。

| 工具 | 示例入参 |
|---|---|
| `collect_asin_snapshot` | `{"marketplace":"US","asins":["B0BPHK2S3H","B0HV4BJ9Z4","B0H5VHTN2Z"]}` |
| `compare_listings` | `{"snapshot_id":"上一步的 ID"}` |
| `lookup_fit_rules` | `{"topic":"腰臀围"}` 或 `{"topic":"全部"}` |
| `analyze_reviews` | `{"snapshot_id":"上一步的 ID"}` |

每次采集联网读取 Amazon 美国站公开商品页，并校验页面实际选中的 ASIN。取得的字段包括变体、尺码表、裤内长、面料、洗护、商品卖点、聚合评分和页面可见报价。价格保留页面币种和原样，不能用于直接跨地区比较。工具不会访问评论正文页。

公开页面访问失败时，内置三款可回退到 [公开商品资料快照](listings.json)。结果用 `listing_status` 区分 `live`、`snapshot_fallback` 和 `unavailable`，并记录 `collection_error`。其他 ASIN 也会尝试联网，采不到则标记不可用。

评论来自可选的本地 CSV。将有权使用的脱敏评论保存为 `reviews.csv`，列名为 `asin,rating,text,source_url`。挂载 CSV 所在目录至容器 `/data`，版本支持按 ASIN 去重、筛选 1–3 星、按预设词组统计提及并附上原文。缺少评论会返回 `no_evidence`。请先按你的选品范围和时间窗口筛选 CSV。每款保留前 50 条符合条件的唯一记录。

## 本地 Docker

在仓库根目录运行以下命令。已有同名容器时可以直接启动或查询状态。Docker 网络应与 HY-Hand API 一致。

```powershell
$demo = (Resolve-Path 'docs/demo/amazon-jeans').Path
docker build -t hy-amazon-jeans-mcp:local $demo
docker run -d --name hy-amazon-jeans-mcp --network hy-hand_hy-hand-dev -p 127.0.0.1:8097:8099 --read-only --cap-drop ALL --security-opt no-new-privileges hy-amazon-jeans-mcp:local
python -X utf8 (Join-Path $demo 'smoke_test.py')
```

如需导入评论，首次创建容器时增加 `--mount "type=bind,source=C:\path\to\review-data,target=/data,readonly"`。每次采集会读取当前 CSV。快照最多在容器内存保留 64 个，容器重启后重新采集即可。

Docker 内地址为 `http://hy-amazon-jeans-mcp:8099/mcp`，同机客户端使用 `http://127.0.0.1:8097/mcp`。当前 HY-Hand 已注册「Amazon 牛仔裤竞品与选码规则」。主用例绑定采集、对比和规则检索三个工具。

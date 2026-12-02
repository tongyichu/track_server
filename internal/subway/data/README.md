# 城市地铁线网

北京数据来自 © OpenStreetMap contributors，基于 [ODbL](https://www.openstreetmap.org/copyright) 发布，快照日期记录在 JSON。文件按地区目录节点旧键命名，运营路径按 OSM relation 保留站序和折线，逐方向保存。生成器省略无可用连续折线或无有效站点的路段。源数据有缺站或缺线时，应用只匹配能够验证的区间。

用 Overpass 在目标城市包围框内选取 `route=subway` 及 `route=light_rail` 的 relations，递归取 ways、nodes，导出 JSON。下载后从仓库根目录执行下列命令。北京的包围框为 39.40、115.38 至 41.08、117.52，network 为北京地铁。

```sh
python3 internal/subway/data/generate.py /tmp/beijing-subway-osm.json internal/subway/data/cn_110000.json cn:110000 北京地铁
```

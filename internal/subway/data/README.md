# 城市地铁线网

初始地图数据来自 © OpenStreetMap contributors，基于 [ODbL](https://www.openstreetmap.org/copyright) 发布，快照时间记录于各文件。文件按地区节点旧键命名，运营路径按 OSM relation 保留站序和折线，逐方向保存。源数据有缺站或缺线时，应用只匹配可以确认走向的区间。

快照按运营路径存于 44 个目录节点，覆盖 41 个内地城市、香港、澳门轻轨，以及台北、新北、桃园、台中、高雄 5 个捷运系统。台湾沿用既有 `cn:710000`，路径中的 `network` 用来区分各系统，同名线路不跨系统合并。线路和站点以各文件所标记的 OSM 快照为准，不把运营线路总数等同于已导入线路数。

服务端只在城市管理操作员手动更新时请求 [Overpass](https://wiki.openstreetmap.org/wiki/Overpass_API)，固定查询已配置城市的运营地铁关系和成员。新线网在校验后写入部署持久卷的 `subway-networks` 子目录，供后台和客户端共用。

初始化快照时可使用同一套转换逻辑。先按城市网络名通过 Overpass 查询运营关系，递归取 ways、nodes，导出 JSON。例如杭州：

```text
[out:json][timeout:65];
relation["route"="subway"]["network"="杭州地铁"];
(._;>;);
out body;
```

```sh
go run ./cmd/subway-network cn:330100 /tmp/hangzhou-subway-osm.json > internal/subway/data/cn_330100.json
```

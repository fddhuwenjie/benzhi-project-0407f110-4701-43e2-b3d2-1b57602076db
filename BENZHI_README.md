# BENZHI_README

## 项目说明
- 项目：benzhi-project-0407f110-4701-43e2-b3d2-1b57602076db
- 项目用途：已完整实现壁画微生物侵染治理见证台：Go 服务提供原生浏览器工作台和同源 JSON 接口，以状态门禁、角色职责隔离、案件级串行提交、跨重启幂等、原子快照、追加摘要审计链及确定性证据归档贯通治理全流程。
- Go 工具链：`golang:1.22`
- 前端工具链：原生 HTML、CSS 和 JavaScript，由 Go 服务直接提供

## 项目描述
- 项目名称：壁画微生物侵染治理见证台
- 项目介绍：面向洞穴壁画保护团队的单案件治理工作台，以明确门禁串联侵染基线、处置实施、复发监测、独立验收和证据封存，形成可复核的治理结论。
- 项目概述：面向洞穴壁画保护团队的单案件治理工作台，以明确门禁串联侵染基线、处置实施、复发监测、独立验收和证据封存，形成可复核的治理结论。
- 核心工作流：保护工程师登记一个侵染案件并冻结病害基线，完成风险分区和治理方案审批后逐区记录处置；发现环境或效果偏差时案件暂停，纠正并复测合格后继续；全部区域完成多个观察窗口的复发监测，由未参与实施的专家独立验收，最终签发治理证书并封存可验证证据包。
- 对外接口：由 Go 服务提供原生 HTML、CSS 和 JavaScript 单页工作台及同源 JSON 接口，页面包含案件总览、状态门禁表单、壁画分区清单、处置批次、偏差纠正、观察窗口、独立验收和封存校验视图，不引入 Node 构建链。

## 标准构建、运行和测试命令
进入容器后执行：
cd '/app' && GOTOOLCHAIN=local go build ./...

cd /app && GOTOOLCHAIN=local go run ./cmd/server -selfcheck -addr=127.0.0.1:19081

cd '/app' && GOTOOLCHAIN=local go test ./...

## Docker 构建和进入容器
chmod +x build_benzhi_docker.sh

./build_benzhi_docker.sh benzhi-project-0407f110-4701-43e2-b3d2-1b57602076db-amd64 linux/amd64

./build_benzhi_docker.sh benzhi-project-0407f110-4701-43e2-b3d2-1b57602076db-arm64 linux/arm64

docker run -it benzhi-project-0407f110-4701-43e2-b3d2-1b57602076db-amd64:latest

## 题目验证命令
1. 预期退出码 0：`go test ./...`
2. 预期退出码 0：`go run ./cmd/server -selfcheck -addr=127.0.0.1:19081`

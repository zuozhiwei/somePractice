# 发布骨架

将构建好的后端可执行 JAR 放到 deploy/app.jar，将前端产物放到 deploy/dist，将自己项目完整的 MySQL 初始化 SQL 复制为 deploy/mysql-init.sql。

在 deploy 目录复制 env.example 为本机 .env，设置练习库密码。先运行 `docker compose config --quiet`，再运行 `docker compose up -d --build`。运行 `docker compose ps`，待测试库与后端就绪后访问 `http://127.0.0.1:8088`。学校指定入口时由教师按分配的端口和域名映射。

第 38 项验证重建时使用 `docker compose down` 并保留任务卷。第 39 项在学校分配的另一个空库恢复。第 40 项使用自己的增量 SQL 升级已有库。

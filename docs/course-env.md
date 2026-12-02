# Web 全栈开发基础环境卡

课程标识为 `web-fullstack-basics-2026-12`。进入「学习」后沿同一条课程路线完成五个项目。任务页左侧提供图文与视频教程、课程骨架，右侧提供提交要求、作品上传和判题结果。沿用前一任务的作品时，保留已有文件和数据约定。

## 按项目打开

| 任务 | 目录和命令 | 预期 |
| --- | --- | --- |
| T01–05 | 解压介绍网站骨架。编辑 `index.html` 后双击打开。T03 新建 `works.html`，T04 新建 `css/style.css`。 | 浏览器内显示两页介绍，链接和图片使用包内相对路径。 |
| T06–11 | 打开任务清单骨架的 `frontend`。有 Python 时运行 `python -m http.server 8000 --bind 127.0.0.1`，然后访问 `http://127.0.0.1:8000`。 | 始终使用同一地址验证 localStorage。需要停止时按 Ctrl+C。 |
| T12 | 使用 Java 17。进入 Java 骨架，运行 `mvn compile` 后执行 `java -cp target/classes course.Main`。 | 控制台打印两行 UTF-8 文字，进程正常退出。 |
| T13–19 | 在 `backend` 运行 `mvn -DskipTests package`。将生成的 `target/ROOT.war` 放到课程 Tomcat 10.1 的 webapps，启动后打开 `http://localhost:8080`。 | Servlet 使用 Jakarta Servlet 6。前端可放 `src/main/webapp` 并请求相对的 `/api/...`。 |
| T20–24 | 在 `backend` 运行 `mvn -DskipTests package`，用 `java -jar target/task-board-1.0.jar` 启动。 | 由 Spring Boot 3.5.7 提供页面和接口。依次使用 SQLite、MySQL。 |
| T25–33 | 在 `frontend` 执行 `npm ci`、`npm run dev`。T26 起保留运行中的后端。 | Node 22.21.1、Vue 3.5.24、Vite 6.4.1。`/api` 由本机开发代理转给 8080。 |
| T34–40 | 用 `npm run build` 和 `mvn package` 生成发布物。按部署骨架复制 JAR、dist 和完整 SQL，再在学校提供的项目下启动。 | 专属 Compose 项目可访问。真实发布、重建、备份和恢复由教师核验。 |

使用 Maven 3.9.11。课程服务器使用 MySQL 8.4.13。使用教师提供的 Maven Wrapper 时，Windows 使用 `.\mvnw.cmd`，Linux 使用 `./mvnw`。Tomcat 编译后的 WAR 不需要第二层目录，ROOT.war 关联站点根地址。

## 应用读取测试配置

- SQLite 使用 `COURSE_SQLITE_PATH` 或 `COURSE_JDBC_URL`。早期 JDBC 骨架读取 `COURSE_JDBC_URL`。不要在应用中写死本机盘符。
- MySQL 使用 `COURSE_JDBC_URL`、`COURSE_DB_USER`、`COURSE_DB_PASSWORD`。采用 Spring DataSource 的作品也可读取验收环境注入的 `SPRING_DATASOURCE_URL`、`SPRING_DATASOURCE_USERNAME`、`SPRING_DATASOURCE_PASSWORD`。验收程序预填测试记录，应用启动时不重复初始化测试库。
- T24 若希望自动运行迁移，包内放 `database/migrate.sh`，使用验收环境传入的 SQLite 文件和 MySQL 测试库。脚本应把原记录的 ID、标题、完成状态迁到已建立的空任务表后退出。其他迁移方式可写明步骤，交教师运行。MySQL 客户端和 sqlite3 在验收镜像中可用。
- T29 起在应用配置启用 `course.accounts.enabled=true`，T32 起再启用 `course.tasks.require-login=true`。Spring 骨架提供 BCrypt、Session 和 CSRF。页面每次登录或退出后刷新 `GET /api/auth/csrf`。账号表单用「账号」或「用户名」与「密码」标签，显示帐号的注册页提供 `/register`，错误区使用 `data-testid="message"`。
- 任务正文规定 `data-testid="task-row"`、`data-task-id` 与实际控件的标签。完成状态可读，空列表显示「暂无任务」。`GET /api/tasks` 使用 `{"data":[]}` 结构。SQLite 和 MySQL 课程实例使用虚构用户和数据。

## 独立验收主机

启用自动判题需部署独立 Linux amd64 运行器。课程主站存放提交、任务节点、进度和教师意见，运行器经主站授权领取作品和回传结果。运行器使用启用 CPU、内存和进程限制的 rootless Docker，每次在独立容器里运行一个源码 ZIP。T01 也支持直接提交 `index.html`。镜像预热了课程 Maven 和 npm 依赖，运行作品时关闭网络，提交的 URL 仅供教师查看。Playwright 镜像和 Python 包固定在 1.56.0，Servlet 容器固定在 Tomcat 10.1.48。 [Rootless Docker](https://docs.docker.com/engine/security/rootless/) · [Playwright 镜像](https://playwright.dev/python/docs/docker)

在专用验收主机的非 root 用户下运行以下命令。主站与验收器使用相同的随机字符串（至少 32 字符），通过受保护的服务环境注入 `SKILLTREE_GRADER_TOKEN`。

~~~sh
docker build --platform linux/amd64 -f grader/Dockerfile -t skilltree-course-grader:2026-12 .
export SKILLTREE_GRADER_ORIGIN=https://s.somecoder.cn
python3 grader/worker.py
~~~

主站上传路由最大 81 MiB。课程原件按尝试编号保存在 SQLite 同目录的 `course-work`，可用 `SKILLTREE_WORK_DIR` 指定同一受保护磁盘上的其他路径。恢复课程交付时需同时保留数据库备份及对应的作品目录。独立容器只挂载当前作品。验收器不接触主站数据库、主站附件密钥、学生服务器或固定仓库地址。

- T01–05 的浏览器自测是提交前的预检，帮助发现页面布局、可见文字和包内资源问题。正式结果由运行器对提交作品复验。
- T01–33 提交后进入判题队列。运行器根据任务使用浏览器、HTTP 或测试数据库检查三个节点。所有节点通过后，系统自动记录通过状态和经验。功能测试失败后可按节点反馈修改作品并重新提交。
- T34–40 由教师按照任务页公开的三个验收节点确认。主站未配置自动判题，或运行器报告依赖、启动等环境阻塞且没有功能测试失败时，学生也可提交教师审核。等待运行器超时的版本可重试或交教师核验。

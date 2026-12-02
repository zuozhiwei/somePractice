"""Trusted helpers. Only this process writes the final result."""
import contextlib
import os
import re
import shutil
import signal
import sqlite3
import stat
import subprocess
import time
import urllib.error
import urllib.request
import zipfile
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path, PurePosixPath
from threading import Thread

WORK = Path("/work")
CHECKER = WORK / "checker"
STUDENT = 22000
MYSQL = 22001
API = "http://127.0.0.1:8080"
FRONT = "http://127.0.0.1:5173"
TITLE_A = "完成练习A"
TITLE_B = "整理笔记B"


class SetupError(Exception):
    """A missing or non-runnable deliverable."""


class EnvironmentBlocked(Exception):
    """Course tools or infrastructure failed."""


def verify(ok, explain):
    if not ok:
        raise AssertionError(explain)


def required(path):
    if not path.is_file():
        raise SetupError("源码包缺少 " + path.name)
    return path


def as_user(uid):
    def drop():
        os.setgroups([])
        os.setgid(uid)
        os.setuid(uid)
        os.umask(0o022)
    return drop


def user_env(cwd, extra=None):
    return {
        "PATH": "/usr/local/bin:/usr/bin:/bin:/opt/mysql/bin",
        "HOME": str(cwd), "LANG": "C.UTF-8", "LC_ALL": "C.UTF-8", "TZ": "UTC",
        "JAVA_TOOL_OPTIONS": "-Dfile.encoding=UTF-8 -XX:ActiveProcessorCount=2 -Xmx256m",
        "npm_config_cache": "/opt/cache/npm",
        **(extra or {})
    }


def unpack(archive, html=False):
    CHECKER.mkdir(mode=0o700,exist_ok=True)
    root = WORK / "source"
    root.mkdir(mode=0o750)
    os.chown(root, STUDENT, STUDENT)
    if html:
        data = archive.read_bytes()
        if not data or len(data) > 16 * 1024 * 1024:
            raise SetupError("首页文件为空或过大")
        (root / "index.html").write_bytes(data)
        return root
    copied = 0
    seen = set()
    try:
        with zipfile.ZipFile(archive) as z:
            for item in z.infolist():
                name = item.filename.rstrip("/")
                path = PurePosixPath(name)
                kind = stat.S_IFMT(item.external_attr >> 16)
                if not name or str(path) != name or path.is_absolute() or ".." in path.parts or (
                    any(c in name for c in (":", "\\", "\0")) or name.lower() in seen or
                    any(part.lower() in ("node_modules", ".git") for part in path.parts) or
                    kind not in (0, stat.S_IFREG, stat.S_IFDIR) or item.flag_bits & 1
                ):
                    raise SetupError("ZIP 含有不受支持的路径、链接或加密文件")
                seen.add(name.lower())
                if len(seen) > 2000:
                    raise SetupError("ZIP 文件数超过 2000")
                if name.startswith("__MACOSX/") or path.name == ".DS_Store":
                    continue
                target = root.joinpath(*path.parts)
                if item.is_dir():
                    target.mkdir(parents=True, exist_ok=True)
                    continue
                target.parent.mkdir(parents=True, exist_ok=True)
                with z.open(item) as source, target.open("xb") as dest:
                    while chunk := source.read(65536):
                        copied += len(chunk)
                        if copied > 256 * 1024 * 1024:
                            raise SetupError("ZIP 解压结果超过大小限制")
                        dest.write(chunk)
                target.chmod(0o644)
    except (OSError, zipfile.BadZipFile, RuntimeError) as error:
        raise SetupError("无法解压提交的 ZIP") from error
    for parent, dirs, files in os.walk(root):
        for name in dirs + files:
            os.chown(Path(parent) / name, STUDENT, STUDENT)
    children = list(root.iterdir())
    return children[0] if len(children) == 1 and children[0].is_dir() and children[0].name not in (
        "frontend", "backend", "database", "src"
    ) else root


def run_student(args, cwd, description, env=None, timeout=80):
    # Only fixed commands are passed here. Student launchers, plugins and sources stay
    # on the low-privilege side of the isolated process boundary.
    output = CHECKER / "command.log"
    try:
        with output.open("w+b") as stream:
            proc = subprocess.Popen(args, cwd=cwd, env=user_env(cwd, env), stdin=subprocess.DEVNULL,
                                    stdout=stream, stderr=stream, preexec_fn=as_user(STUDENT),
                                    start_new_session=True)
            try:
                code = proc.wait(timeout=timeout)
            except subprocess.TimeoutExpired as error:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait()
                raise SetupError(description + "超时，请检查是否在等待输入或未退出") from error
            stream.seek(0)
            log = stream.read(120 * 1024)
    except FileNotFoundError as error:
        raise EnvironmentBlocked("验收环境缺少构建工具") from error
    if code != 0:
        if any(mark in log for mark in (b"offline mode", b"ENOTCACHED", b"not cached", b"cache mode is 'only-if-cached'")):
            raise EnvironmentBlocked("课程依赖缓存缺失，请使用发布的起始包或联系教师")
        raise SetupError(description + "失败，请用课程环境卡的命令在本地复现并查看报错")
    return log


def wait_http(address, process=None):
    # A 4xx is sufficient to show that an HTTP service started. Rules check the required endpoints.
    for _ in range(100):
        if process is not None and process.poll() is not None:
            raise SetupError("应用已经退出，请检查启动日志")
        try:
            with urllib.request.urlopen(address, timeout=.35):
                return
        except urllib.error.HTTPError:
            return
        except OSError:
            time.sleep(.15)
    raise SetupError("应用未在课程固定端口启动，请按环境卡检查地址与启动方式")


@contextlib.contextmanager
def static_root(path):
    required(path / "index.html")

    class Handler(SimpleHTTPRequestHandler):
        def __init__(self, *args):
            super().__init__(*args, directory=str(path), **{})

        def log_message(self, *_):
            pass

    with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
        thread = Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            yield "http://127.0.0.1:" + str(server.server_port)
        finally:
            server.shutdown()
            thread.join()


class Runtime:
    def __init__(self, root, number):
        self.root = root
        self.number = number
        self.backend = root / "backend"
        self.frontend = root / "frontend"
        self.sqlite_path = WORK / "sqlite" / "course.db"
        self.env = {"SERVER_PORT":"8080", "SERVER_ADDRESS":"127.0.0.1", "COURSE_SQLITE_PATH":str(self.sqlite_path)}
        self.env["COURSE_JDBC_URL"] = "jdbc:sqlite:" + str(self.sqlite_path)
        self.env["SPRING_DATASOURCE_URL"] = self.env["COURSE_JDBC_URL"]
        self.env["SPRING_SQL_INIT_MODE"] = "never"
        self.env["SPRING_JPA_HIBERNATE_DDL_AUTO"] = "none"
        self.process = None
        self.vue_proc = None
        self.command = None
        self.mysql = None
        self.mysql_conn = None
        self.front = API
        self.boot_started = False

    def seed_sqlite(self, seeded=True):
        self.sqlite_path.parent.mkdir(mode=0o750)
        os.chown(self.sqlite_path.parent,STUDENT,STUDENT)
        with contextlib.closing(sqlite3.connect(self.sqlite_path)) as db, db:
            db.executescript("CREATE TABLE tasks(id INTEGER PRIMARY KEY,title TEXT NOT NULL,completed INTEGER NOT NULL DEFAULT 0);")
            if seeded:
                db.executemany("INSERT INTO tasks VALUES(?,?,?)", ((114,TITLE_A,0),(237,TITLE_B,1)))
        os.chown(self.sqlite_path, STUDENT, STUDENT)


    def seed_mysql(self):
        import pymysql
        data = WORK / "mysql"
        data.mkdir(mode=0o750)
        os.chown(data, MYSQL, MYSQL)
        args = ["/opt/mysql/bin/mysqld","--no-defaults","--datadir="+str(data)]
        env = user_env(WORK)
        try:
            init = subprocess.run(args+["--initialize-insecure"],env=env,preexec_fn=as_user(MYSQL),
                                  stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=40)
            if init.returncode:
                raise EnvironmentBlocked("MySQL 测试运行时无法初始化")
            self.mysql = subprocess.Popen(args+["--socket=/work/mysql/mysql.sock","--port=3306",
                                "--bind-address=127.0.0.1","--mysqlx=0","--skip-log-bin",
                                "--innodb-buffer-pool-size=64M","--max-connections=16"],
                                env=env,preexec_fn=as_user(MYSQL),stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        except (OSError, subprocess.TimeoutExpired) as error:
            raise EnvironmentBlocked("MySQL 测试运行时不可用") from error
        for _ in range(100):
            try:
                self.mysql_conn = pymysql.connect(user="root", unix_socket="/work/mysql/mysql.sock",
                                                  autocommit=True, charset="utf8mb4", connect_timeout=1)
                break
            except pymysql.Error:
                time.sleep(.13)
        else:
            raise EnvironmentBlocked("MySQL 测试库未就绪")
        with self.mysql_conn.cursor() as cursor:
            cursor.execute("CREATE DATABASE course_check CHARACTER SET utf8mb4")
            cursor.execute("CREATE USER 'course'@'127.0.0.1' IDENTIFIED BY 'CourseOnly123!'")
            cursor.execute("GRANT SELECT,INSERT,UPDATE,DELETE,CREATE,ALTER,INDEX ON course_check.* TO 'course'@'127.0.0.1'")
        self.mysql_conn.select_db("course_check")
        url = "jdbc:mysql://127.0.0.1:3306/course_check?allowPublicKeyRetrieval=true&sslMode=DISABLED&connectionTimeZone=UTC"
        self.env.update({"COURSE_JDBC_URL":url,"COURSE_DB_USER":"course","COURSE_DB_PASSWORD":"CourseOnly123!",
                         "SPRING_DATASOURCE_URL":url,"SPRING_DATASOURCE_USERNAME":"course","SPRING_DATASOURCE_PASSWORD":"CourseOnly123!"})

    def exec_db(self, query, params=()):
        if self.mysql_conn:
            with self.mysql_conn.cursor() as cursor:
                cursor.execute(query.replace("?", "%s"), params)
                if cursor.description is not None:
                    return cursor.fetchall()
                return cursor.rowcount
        with contextlib.closing(sqlite3.connect(self.sqlite_path,timeout=2)) as db, db:
            cursor = db.execute(query, params)
            return cursor.fetchall() if cursor.description is not None else cursor.rowcount

    def rows(self):
        return {int(id): (title, bool(completed)) for id,title,completed in
                self.exec_db("SELECT id,title,completed FROM tasks")}

    def reset(self, rows):
        self.exec_db("DELETE FROM tasks")
        for id,title,status in rows:
            self.exec_db("INSERT INTO tasks (id,title,completed) VALUES (?,?,?)",(id,title,int(status)))

    def table(self):
        self.exec_db("CREATE TABLE tasks(id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,title VARCHAR(100) NOT NULL,completed TINYINT NOT NULL DEFAULT 0)")
        if self.number >= 33:
            self.exec_db("ALTER TABLE tasks ADD COLUMN user_id BIGINT NOT NULL")
        if self.number >= 29:
            self.exec_db("CREATE TABLE users(id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,username VARCHAR(16) NOT NULL UNIQUE,password_hash VARCHAR(255) NOT NULL)")
        if self.number<29:
            self.reset([(114,TITLE_A,False),(237,TITLE_B,True)])

    def build_java(self):
        required(self.backend / "pom.xml")
        repository = self.backend / ".course-maven-cache"
        if repository.exists():
            raise SetupError("压缩包请移除 .course-maven-cache")
        shutil.copytree("/opt/cache/maven", repository)
        for current, dirs, files in os.walk(repository):
            os.chown(current, STUDENT, STUDENT)
            for name in files:
                os.chown(Path(current) / name, STUDENT, STUDENT)
        run_student(["mvn","-B","-o","-q","-Dmaven.repo.local="+str(repository),"-DskipTests","package"],
                    self.backend,"Java 工程构建",self.env)
        target = self.backend / "target"
        if self.number <= 19:
            matches = list(target.glob("*.war"))
            if len(matches) != 1:
                raise SetupError("Servlet 工程需要生成一个 WAR 文件")
            base = WORK / "tomcat"
            shutil.copytree("/opt/tomcat/conf",base / "conf")
            (base / "webapps").mkdir()
            shutil.copyfile(matches[0],base / "webapps" / "ROOT.war")
            for current, dirs, files in os.walk(base):
                os.chown(current, STUDENT, STUDENT)
                for name in files:
                    os.chown(Path(current) / name, STUDENT, STUDENT)
            self.env.update({"CATALINA_HOME":"/opt/tomcat","CATALINA_BASE":str(base)})
            self.command=["/bin/sh","/opt/tomcat/bin/catalina.sh","run"]
        else:
            matches=[p for p in target.glob("*.jar") if not p.name.endswith(("-sources.jar","-javadoc.jar"))]
            if len(matches) != 1:
                raise SetupError("Spring Boot 工程需要生成一个可运行 JAR")
            self.command=["java","-jar",str(matches[0])]

    def start_java(self):
        output = CHECKER / "app.log"
        with output.open("wb") as stream:
            self.process = subprocess.Popen(self.command, cwd=self.backend, env=user_env(self.backend,self.env),
                                            stdout=stream,stderr=stream,stdin=subprocess.DEVNULL,
                                            preexec_fn=as_user(STUDENT),start_new_session=True)
        wait_http(API,self.process)
        self.boot_started = b"Started " in output.open("rb").read(1048576)

    def start_vue(self):
        required(self.frontend / "package-lock.json")
        required(self.frontend / "src" / "App.vue")
        npm_cache = self.frontend / ".course-npm-cache"
        if npm_cache.exists():
            raise SetupError("压缩包请移除 .course-npm-cache")
        shutil.copytree("/opt/cache/npm",npm_cache)
        for current, dirs, files in os.walk(npm_cache):
            os.chown(current, STUDENT, STUDENT)
            for name in files:
                os.chown(Path(current) / name, STUDENT, STUDENT)
        env = {"npm_config_cache":str(npm_cache),"VITE_API_TARGET":API}
        run_student(["npm","ci","--offline","--ignore-scripts","--no-audit","--no-fund"],self.frontend,"Vue 依赖安装",env)
        with (CHECKER / "vite.log").open("wb") as log:
            self.vue_proc = subprocess.Popen(["npm","run","dev","--","--host","127.0.0.1","--port","5173","--strictPort"],
                     cwd=self.frontend,env=user_env(self.frontend,env),stdout=log,stderr=log,stdin=subprocess.DEVNULL,
                     preexec_fn=as_user(STUDENT),start_new_session=True)
        wait_http(FRONT,self.vue_proc)
        self.front=FRONT

    def stop(self,process):
        if process is not None and process.poll() is None:
            os.killpg(process.pid,signal.SIGTERM)
            try:
                process.wait(timeout=4)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid,signal.SIGKILL)
                process.wait()

    def restart(self):
        self.stop(self.process)
        self.start_java()

    def close(self):
        self.stop(self.vue_proc)
        self.stop(self.process)
        if self.mysql_conn:
            self.mysql_conn.close()
        if self.mysql:
            self.mysql.terminate()
            try:
                self.mysql.wait(5)
            except subprocess.TimeoutExpired:
                self.mysql.kill()
                self.mysql.wait()
